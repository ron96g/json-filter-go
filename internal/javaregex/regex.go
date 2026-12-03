// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Package javaregex implements java.util.regex.Pattern semantics (syntax and matching) on top of regexp2.
//
// A Java pattern is parsed with Java's grammar and translated into a regexp2 (.NET dialect) pattern whose semantics are
// fully explicit: character classes are computed as code point sets (including Java's ASCII-only case folding,
// intersections and POSIX/java.lang.Character classes), and '.', '^', '$', '\b', '\Z', '\R' and possessive
// quantifiers are rewritten into equivalent constructs. regexp2 is a backtracking engine like Java's, so back
// references and look-around behave the same.
package javaregex

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dlclark/regexp2"
)

// Flags are the java.util.regex.Pattern flag bits.
type Flags int

// Pattern flags with the values of java.util.regex.Pattern.
const (
	UnixLines             Flags = 0x01
	CaseInsensitive       Flags = 0x02
	Comments              Flags = 0x04
	Multiline             Flags = 0x08
	Literal               Flags = 0x10
	DotAll                Flags = 0x20
	UnicodeCase           Flags = 0x40
	CanonEq               Flags = 0x80
	UnicodeCharacterClass Flags = 0x100
)

// Regexp is a compiled Java regular expression.
type Regexp struct {
	pattern string
	full    *regexp2.Regexp
	find    *regexp2.Regexp
}

// SyntaxError mirrors java.util.regex.PatternSyntaxException.
type SyntaxError struct {
	Description string
	Pattern     string
	Index       int
}

// Error returns the text of PatternSyntaxException.getMessage().
func (e *SyntaxError) Error() string {
	var b strings.Builder
	b.WriteString(e.Description)
	if e.Index >= 0 {
		b.WriteString(" near index " + strconv.Itoa(e.Index))
	}
	b.WriteString("\n" + e.Pattern)
	if e.Index >= 0 && e.Index < len([]rune(e.Pattern)) {
		b.WriteString("\n" + strings.Repeat(" ", e.Index) + "^")
	}
	return b.String()
}

// Compile compiles a Java regular expression like Pattern.compile(pattern, flags).
func Compile(pattern string, flags Flags) (*Regexp, error) {
	p := &parser{src: []rune(pattern), pattern: pattern, flags: flags, names: map[string]int{}}
	var body string
	if flags&Literal != 0 {
		var b strings.Builder
		for _, r := range p.src {
			b.WriteString(p.literal(r))
		}
		body = b.String()
	} else {
		var err error
		if body, err = p.alternation(); err != nil {
			return nil, err
		}
		if !p.eof() {
			return nil, p.errorAt("Unmatched closing ')'", p.pos-1)
		}
	}
	full, err := regexp2.Compile(`\A(?:`+body+`)\z`, regexp2.None)
	if err != nil {
		return nil, &SyntaxError{Description: "unsupported pattern: " + err.Error(), Pattern: pattern, Index: -1}
	}
	find := regexp2.MustCompile(body, regexp2.None)
	return &Regexp{pattern: pattern, full: full, find: find}, nil
}

// String returns the source pattern.
func (r *Regexp) String() string { return r.pattern }

// Matches reports whether the entire input matches (Matcher.matches()).
func (r *Regexp) Matches(s string) bool {
	ok, _ := r.full.MatchString(s)
	return ok
}

// Find reports whether some substring of the input matches (Matcher.find()).
func (r *Regexp) Find(s string) bool {
	ok, _ := r.find.MatchString(s)
	return ok
}

// ------------------------------------------------------------------------------------------------ parser

type parser struct {
	src     []rune
	pattern string
	pos     int
	flags   Flags
	groups  int
	names   map[string]int
}

func (p *parser) has(f Flags) bool { return p.flags&f != 0 }

func (p *parser) errorAt(desc string, index int) error {
	return &SyntaxError{Description: desc, Pattern: p.pattern, Index: index}
}

func (p *parser) eof() bool { return p.pos >= len(p.src) }

func (p *parser) peekRaw() rune {
	if p.eof() {
		return -1
	}
	return p.src[p.pos]
}

// peek returns the next significant rune (skipping whitespace and comments in COMMENTS mode), or -1.
func (p *parser) peek() rune {
	if p.has(Comments) {
		for !p.eof() {
			c := p.src[p.pos]
			if c == ' ' || (c >= '\t' && c <= '\r') {
				p.pos++
				continue
			}
			if c == '#' {
				for !p.eof() && !lineTerms.contains(p.src[p.pos]) {
					p.pos++
				}
				continue
			}
			break
		}
	}
	return p.peekRaw()
}

func (p *parser) next() rune {
	c := p.src[p.pos]
	p.pos++
	return c
}

func (p *parser) alternation() (string, error) {
	var alts []string
	for {
		seq, err := p.sequence()
		if err != nil {
			return "", err
		}
		alts = append(alts, seq)
		if p.peek() != '|' {
			return strings.Join(alts, "|"), nil
		}
		p.pos++
	}
}

func (p *parser) sequence() (string, error) {
	var atoms []string
	for {
		if c := p.peek(); c == -1 || c == '|' || c == ')' {
			return strings.Join(atoms, ""), nil
		}
		atom, ok, err := p.atom()
		if err != nil {
			return "", err
		}
		if !ok {
			continue // a flag-only group like (?i) or an \E
		}
		if atom, err = p.quantifier(atom); err != nil {
			return "", err
		}
		atoms = append(atoms, atom)
	}
}

func (p *parser) quantifier(atom string) (string, error) {
	var q string
	switch c := p.peek(); c {
	case '*', '+', '?':
		p.pos++
		q = string(c)
	case '{':
		start := p.pos
		p.pos++
		minS := p.digits()
		if minS == "" {
			return "", p.errorAt("Illegal repetition", start+1)
		}
		q = "{" + minS
		maxS := minS
		if p.peekRaw() == ',' {
			p.pos++
			maxS = p.digits()
			q += "," + maxS
		}
		if p.peekRaw() != '}' {
			return "", p.errorAt("Unclosed counted closure", p.pos)
		}
		p.pos++
		q += "}"
		minV, err := strconv.Atoi(minS)
		if err != nil {
			return "", p.errorAt("Illegal repetition range", p.pos-1)
		}
		if maxS != "" {
			if maxV, err := strconv.Atoi(maxS); err != nil || maxV < minV {
				return "", p.errorAt("Illegal repetition range", p.pos-1)
			}
		}
	default:
		return atom, nil
	}
	switch p.peekRaw() {
	case '?':
		p.pos++
		return "(?:" + atom + ")" + q + "?", nil
	case '+':
		p.pos++
		return "(?>(?:" + atom + ")" + q + ")", nil
	}
	return "(?:" + atom + ")" + q, nil
}

func (p *parser) digits() string {
	start := p.pos
	for !p.eof() && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}
	return string(p.src[start:p.pos])
}

// atom parses one atom. ok is false for constructs that produce nothing (flag-only groups, \E).
func (p *parser) atom() (string, bool, error) {
	switch c := p.next(); c {
	case '(':
		return p.group()
	case '[':
		set, err := p.class()
		return emitSet(set), err == nil, err
	case '.':
		switch {
		case p.has(DotAll):
			return emitSet(everything()), true, nil
		case p.has(UnixLines):
			return emitSet(negate(single('\n'))), true, nil
		}
		return emitSet(negate(lineTerms)), true, nil
	case '^':
		return p.caret(), true, nil
	case '$':
		return p.dollar(), true, nil
	case '\\':
		return p.escape()
	case '*', '+', '?':
		return "", false, p.errorAt(fmt.Sprintf("Dangling meta character '%c'", c), p.pos-1)
	case '{':
		// Java's atom() collects no characters for '{' and returns an empty atom, which the following counted
		// closure quantifies ("{2}" matches the empty string, "a{1}{2}" equals "a"); "{" alone is a repetition error.
		p.pos--
		return "", true, nil
	default:
		return p.literal(c), true, nil
	}
}

func (p *parser) caret() string {
	switch {
	case !p.has(Multiline):
		return `\A`
	case p.has(UnixLines):
		return `(?:\A|(?<=\n)(?!\z))`
	}
	return `(?:\A|(?<=\r\n|[\n\u0085\u2028\u2029]|\r(?!\n))(?!\z))`
}

// endZ is Java's '$' (and \Z): end of input or before a final line terminator, but not between \r and \n.
const endZ = `(?=(?:\r\n|[\n\r\u0085\u2028\u2029])?\z)(?<!\r(?=\n\z))`

func (p *parser) dollar() string {
	switch {
	case p.has(UnixLines) && p.has(Multiline):
		return `(?=\n|\z)`
	case p.has(UnixLines):
		return `(?=\n?\z)`
	case p.has(Multiline):
		return `(?=[\n\r\u0085\u2028\u2029]|\z)(?<!\r(?=\n))`
	}
	return endZ
}

func (p *parser) group() (string, bool, error) {
	saved := p.flags
	open := "("
	if p.peekRaw() != '?' {
		p.groups++
	} else {
		p.pos++
		if p.eof() {
			return "", false, p.errorAt("Unknown inline modifier", p.pos)
		}
		switch c := p.next(); c {
		case ':':
			open = "(?:"
		case '=', '!', '>':
			open = "(?" + string(c)
		case '<':
			if c2 := p.peekRaw(); c2 == '=' || c2 == '!' {
				p.pos++
				open = "(?<" + string(c2)
				break
			}
			name, err := p.groupName()
			if err != nil {
				return "", false, err
			}
			if _, dup := p.names[name]; dup {
				return "", false, p.errorAt("Named capturing group <"+name+"> is already defined", p.pos-1)
			}
			p.groups++
			p.names[name] = p.groups
		default:
			p.pos--
			closed, err := p.inlineFlags()
			if err != nil {
				return "", false, err
			}
			if closed { // (?flags) applies to the rest of the enclosing group
				return "", false, nil
			}
			open = "(?:"
		}
	}
	body, err := p.alternation()
	if err != nil {
		return "", false, err
	}
	if p.peekRaw() != ')' {
		return "", false, p.errorAt("Unclosed group", len(p.src))
	}
	p.pos++
	p.flags = saved
	return open + body + ")", true, nil
}

func (p *parser) groupName() (string, error) {
	start := p.pos
	if !p.eof() && !(p.src[p.pos] >= 'a' && p.src[p.pos] <= 'z' || p.src[p.pos] >= 'A' && p.src[p.pos] <= 'Z') {
		return "", p.errorAt("capturing group name does not start with a Latin letter", p.pos)
	}
	for !p.eof() && p.src[p.pos] != '>' {
		c := p.src[p.pos]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || (p.pos > start && c >= '0' && c <= '9')) {
			return "", p.errorAt("named capturing group is missing trailing '>'", p.pos)
		}
		p.pos++
	}
	if p.eof() || p.pos == start {
		return "", p.errorAt("named capturing group is missing trailing '>'", p.pos)
	}
	name := string(p.src[start:p.pos])
	p.pos++
	return name, nil
}

// inlineFlags parses (?idmsuxU-idmsuxU) or the flag part of (?flags:X). It reports whether the group ended with ')'.
func (p *parser) inlineFlags() (bool, error) {
	on := true
	for !p.eof() {
		var f Flags
		switch c := p.next(); c {
		case 'i':
			f = CaseInsensitive
		case 'd':
			f = UnixLines
		case 'm':
			f = Multiline
		case 's':
			f = DotAll
		case 'u':
			f = UnicodeCase
		case 'x':
			f = Comments
		case 'U':
			f = UnicodeCharacterClass | UnicodeCase
		case 'c':
			f = CanonEq
		case '-':
			if !on {
				return false, p.errorAt("Unknown inline modifier", p.pos-1)
			}
			on = false
			continue
		case ')':
			return true, nil
		case ':':
			return false, nil
		default:
			return false, p.errorAt("Unknown inline modifier", p.pos-1)
		}
		if on {
			p.flags |= f
		} else {
			p.flags &^= f
		}
	}
	return false, p.errorAt("Unknown inline modifier", p.pos)
}

func (p *parser) literal(r rune) string {
	if p.has(CaseInsensitive) {
		if s := caseSingle(r, p.has(UnicodeCase)); len(s) != 1 || s[0].lo != s[0].hi {
			return emitSet(s)
		}
	}
	return escapeLiteral(r)
}

// escape parses an escape sequence outside a character class.
func (p *parser) escape() (string, bool, error) {
	if p.eof() {
		return "", false, p.errorAt("Unescaped trailing backslash", len(p.src))
	}
	switch c := p.src[p.pos]; c {
	case 'A', 'z', 'G':
		p.pos++
		return `\` + string(c), true, nil
	case 'Z':
		p.pos++
		if p.has(UnixLines) {
			return `(?=\n?\z)`, true, nil
		}
		return endZ, true, nil
	case 'b', 'B':
		p.pos++
		if p.peekRaw() == '{' {
			return "", false, p.errorAt(`unsupported: \b{g}`, p.pos)
		}
		w := emitSet(pick(p.has(UnicodeCharacterClass), unicodeWord(), asciiWord))
		if c == 'B' {
			return `(?:(?<=` + w + `)(?=` + w + `)|(?<!` + w + `)(?!` + w + `))`, true, nil
		}
		return `(?:(?<=` + w + `)(?!` + w + `)|(?<!` + w + `)(?=` + w + `))`, true, nil
	case 'R':
		p.pos++
		return `(?>\r\n|[\n\u000B\f\r\u0085\u2028\u2029])`, true, nil
	case 'X', 'N':
		return "", false, p.errorAt(`unsupported escape \`+string(c), p.pos)
	case 'Q':
		p.pos++
		var b strings.Builder
		for !p.eof() {
			if p.src[p.pos] == '\\' && p.pos+1 < len(p.src) && p.src[p.pos+1] == 'E' {
				p.pos += 2
				break
			}
			b.WriteString(p.literal(p.next()))
		}
		return "(?:" + b.String() + ")", true, nil
	case 'E':
		p.pos++
		return "", false, nil
	case 'k':
		p.pos++
		if p.peekRaw() != '<' {
			return "", false, p.errorAt("\\k is not followed by '<' for named capturing group", p.pos)
		}
		p.pos++
		name, err := p.groupName()
		if err != nil {
			return "", false, err
		}
		n, ok := p.names[name]
		if !ok {
			return "", false, p.errorAt("named capturing group <"+name+"> does not exist", p.pos-1)
		}
		return p.backref(n), true, nil
	}
	if c := p.src[p.pos]; c >= '1' && c <= '9' {
		p.pos++
		n := int(c - '0')
		for !p.eof() && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			m := n*10 + int(p.src[p.pos]-'0')
			if m > p.groups {
				break
			}
			n = m
			p.pos++
		}
		return p.backref(n), true, nil
	}
	set, r, err := p.escapeValue(false)
	if err != nil {
		return "", false, err
	}
	if set != nil {
		return emitSet(set), true, nil
	}
	return p.literal(r), true, nil
}

func (p *parser) backref(n int) string {
	if n > p.groups {
		return "(?!)" // Java compiles references to undefined groups; they never match
	}
	ref := `\k<` + strconv.Itoa(n) + `>`
	if p.has(CaseInsensitive) {
		return "(?i:" + ref + ")"
	}
	return ref
}

// escapeValue parses escapes valid both inside and outside classes. It returns either a set or a single rune.
func (p *parser) escapeValue(inClass bool) (runeSet, rune, error) {
	start := p.pos - 1
	c := p.next()
	uc := p.has(UnicodeCharacterClass)
	switch c {
	case 'd', 'D':
		return negateIf(c == 'D', pick(uc, category0("Nd"), asciiDigit)), 0, nil
	case 'w', 'W':
		return negateIf(c == 'W', pick(uc, unicodeWord(), asciiWord)), 0, nil
	case 's', 'S':
		return negateIf(c == 'S', pick(uc, whiteSpace(), asciiSpace)), 0, nil
	case 'h', 'H':
		return negateIf(c == 'H', hSpace), 0, nil
	case 'v', 'V':
		return negateIf(c == 'V', vSpace), 0, nil
	case 'p', 'P':
		var name string
		switch {
		case p.peekRaw() == '{':
			end := p.pos + 1
			for end < len(p.src) && p.src[end] != '}' {
				end++
			}
			if end >= len(p.src) {
				return nil, 0, p.errorAt("Unclosed character family", len(p.src))
			}
			name = string(p.src[p.pos+1 : end])
			p.pos = end + 1
		case !p.eof():
			name = string(p.next())
		default:
			return nil, 0, p.errorAt("Illegal character family", p.pos)
		}
		set, ok := property(name)
		if !ok {
			return nil, 0, p.errorAt("Unknown character property name {"+name+"}", p.pos-1)
		}
		if p.has(CaseInsensitive) && isCased(name) {
			set = caseClosure(set, p.has(UnicodeCase))
		}
		return negateIf(c == 'P', set), 0, nil
	case 't':
		return nil, '\t', nil
	case 'n':
		return nil, '\n', nil
	case 'r':
		return nil, '\r', nil
	case 'f':
		return nil, '\f', nil
	case 'a':
		return nil, 0x07, nil
	case 'e':
		return nil, 0x1B, nil
	case 'c':
		if p.eof() {
			return nil, 0, p.errorAt("Illegal control escape sequence", p.pos)
		}
		return nil, p.next() ^ 64, nil
	case '0':
		return p.octal()
	case 'x':
		return p.hex()
	case 'u':
		return p.unicodeEscape()
	}
	if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || (inClass && c >= '0' && c <= '9') {
		return nil, 0, p.errorAt("Illegal/unsupported escape sequence", start+1)
	}
	return nil, c, nil
}

func isCased(name string) bool {
	switch name {
	case "Lower", "Upper", "javaLowerCase", "javaUpperCase", "Ll", "Lu", "Lt", "IsLl", "IsLu", "IsLowercase", "IsUppercase":
		return true
	}
	return false
}

func pick(cond bool, a, b runeSet) runeSet {
	if cond {
		return a
	}
	return b
}

func negateIf(cond bool, s runeSet) runeSet {
	if cond {
		return negate(s)
	}
	return s
}

func (p *parser) octal() (runeSet, rune, error) {
	isOct := func(i int) bool { return i < len(p.src) && p.src[i] >= '0' && p.src[i] <= '7' }
	if !isOct(p.pos) {
		return nil, 0, p.errorAt("Illegal octal escape sequence", p.pos)
	}
	limit := 2
	if p.src[p.pos] <= '3' {
		limit = 3
	}
	n := 0
	for i := 0; i < limit && isOct(p.pos); i++ {
		n = n*8 + int(p.src[p.pos]-'0')
		p.pos++
	}
	return nil, rune(n), nil
}

func (p *parser) hex() (runeSet, rune, error) {
	if p.peekRaw() == '{' {
		end := p.pos + 1
		for end < len(p.src) && p.src[end] != '}' {
			end++
		}
		if end >= len(p.src) || end == p.pos+1 {
			return nil, 0, p.errorAt("Unclosed hexadecimal escape sequence", p.pos)
		}
		v, err := strconv.ParseUint(string(p.src[p.pos+1:end]), 16, 32)
		if err != nil {
			return nil, 0, p.errorAt("Illegal hexadecimal escape sequence", p.pos)
		}
		if v > 0x10FFFF {
			return nil, 0, p.errorAt("Hexadecimal codepoint is too big", end)
		}
		p.pos = end + 1
		return nil, rune(v), nil
	}
	if p.pos+2 > len(p.src) {
		return nil, 0, p.errorAt("Illegal hexadecimal escape sequence", p.pos)
	}
	v, err := strconv.ParseUint(string(p.src[p.pos:p.pos+2]), 16, 8)
	if err != nil {
		return nil, 0, p.errorAt("Illegal hexadecimal escape sequence", p.pos)
	}
	p.pos += 2
	return nil, rune(v), nil
}

func (p *parser) unicodeEscape() (runeSet, rune, error) {
	read := func() (rune, bool) {
		if p.pos+4 > len(p.src) {
			return 0, false
		}
		v, err := strconv.ParseUint(string(p.src[p.pos:p.pos+4]), 16, 16)
		if err != nil {
			return 0, false
		}
		p.pos += 4
		return rune(v), true
	}
	r, ok := read()
	if !ok {
		i := p.pos
		for i < len(p.src) && i < p.pos+4 && strings.ContainsRune("0123456789abcdefABCDEF", p.src[i]) {
			i++
		}
		return nil, 0, p.errorAt("Illegal Unicode escape sequence", min(i+1, len(p.src)))
	}
	if r >= 0xD800 && r <= 0xDBFF && p.pos+6 <= len(p.src) && p.src[p.pos] == '\\' && p.src[p.pos+1] == 'u' {
		save := p.pos
		p.pos += 2
		if lo, ok := read(); ok && lo >= 0xDC00 && lo <= 0xDFFF {
			return nil, (r-0xD800)<<10 + (lo - 0xDC00) + 0x10000, nil
		}
		p.pos = save
	}
	return nil, r, nil
}

func (p *parser) peekClass() rune {
	if p.has(Comments) {
		for !p.eof() && (p.src[p.pos] == ' ' || p.src[p.pos] >= '\t' && p.src[p.pos] <= '\r') {
			p.pos++
		}
	}
	return p.peekRaw()
}

// class parses a character class after '[' (Pattern.clazz). Negation applies to the whole class.
func (p *parser) class() (runeSet, error) {
	negated := false
	if p.peekClass() == '^' {
		p.pos++
		negated = true
	}
	acc, err := p.classBody(true)
	if err != nil {
		return nil, err
	}
	p.pos++ // ']'
	return negateIf(negated, acc), nil
}

// classBody parses class members up to (not including) the closing ']'. '&&' intersects the members so far with the
// rest of the class.
func (p *parser) classBody(first bool) (runeSet, error) {
	var acc runeSet
	empty := true
	for {
		switch c := p.peekClass(); c {
		case -1:
			return nil, p.errorAt("Unclosed character class", len(p.src)-1)
		case ']':
			if !(first && empty) {
				return acc, nil
			}
		case '[':
			p.pos++
			inner, err := p.class()
			if err != nil {
				return nil, err
			}
			acc, empty = union(acc, inner), false
			continue
		case '&':
			if p.pos+1 < len(p.src) && p.src[p.pos+1] == '&' {
				p.pos += 2
				rest, err := p.classBody(false)
				if err != nil {
					return nil, err
				}
				if empty {
					return rest, nil
				}
				return intersect(acc, rest), nil
			}
		}
		set, r, err := p.classAtom()
		if err != nil {
			return nil, err
		}
		if set == nil {
			if p.peekClass() == '-' && p.pos+1 < len(p.src) && p.src[p.pos+1] != ']' && p.src[p.pos+1] != '[' {
				p.pos++
				hiSet, hi, err := p.classAtom()
				if err != nil {
					return nil, err
				}
				if hiSet != nil || hi < r {
					return nil, p.errorAt("Illegal character range", p.pos-1)
				}
				set = p.caseSet(span(r, hi))
			} else if p.has(CaseInsensitive) {
				set = caseSingle(r, p.has(UnicodeCase))
			} else {
				set = single(r)
			}
		}
		acc, empty = union(acc, set), false
	}
}

func (p *parser) caseSet(s runeSet) runeSet {
	if p.has(CaseInsensitive) {
		return caseClosure(s, p.has(UnicodeCase))
	}
	return s
}

// classAtom parses a single class member: either a set (escape class, \Q..\E) or a rune.
func (p *parser) classAtom() (runeSet, rune, error) {
	c := p.next()
	if c != '\\' {
		return nil, c, nil
	}
	if p.eof() {
		return nil, 0, p.errorAt("Unclosed character class", len(p.src)-1)
	}
	if p.src[p.pos] == 'Q' {
		p.pos++
		acc := runeSet{}
		for !p.eof() && !(p.src[p.pos] == '\\' && p.pos+1 < len(p.src) && p.src[p.pos+1] == 'E') {
			r := p.next()
			if p.has(CaseInsensitive) {
				acc = union(acc, caseSingle(r, p.has(UnicodeCase)))
			} else {
				acc = union(acc, single(r))
			}
		}
		if !p.eof() {
			p.pos += 2
		}
		return acc, 0, nil
	}
	return p.escapeValue(true)
}

// ------------------------------------------------------------------------------------------------ emitting

func emitSet(s runeSet) string {
	if len(s) == 0 {
		return "(?!)"
	}
	var b strings.Builder
	b.WriteByte('[')
	for _, r := range s {
		b.WriteString(escapeInClass(r.lo))
		if r.hi > r.lo {
			b.WriteByte('-')
			b.WriteString(escapeInClass(r.hi))
		}
	}
	b.WriteByte(']')
	return b.String()
}

func escapeInClass(r rune) string {
	if r <= 0xFFFF {
		return fmt.Sprintf(`\u%04X`, r)
	}
	return string(r)
}

func escapeLiteral(r rune) string {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
		return string(r)
	case r <= 0xFFFF:
		return fmt.Sprintf(`\u%04X`, r)
	}
	return string(r)
}

func category0(name string) runeSet {
	s, _ := category(name)
	return s
}

func whiteSpace() runeSet {
	s, _ := binaryProperty("WhiteSpace")
	return s
}

// unicodeWord is \w with UNICODE_CHARACTER_CLASS: [\p{Alpha}\p{gc=Mn}\p{gc=Me}\p{gc=Mc}\p{Digit}\p{gc=Pc}\p{IsJoin_Control}].
func unicodeWord() runeSet {
	s := alphabetic()
	for _, n := range []string{"Mn", "Me", "Mc", "Nd", "Pc"} {
		s = union(s, category0(n))
	}
	j, _ := binaryProperty("JoinControl")
	return union(s, j)
}
