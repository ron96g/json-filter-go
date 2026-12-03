// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package javaregex

import (
	"strings"
	"unicode"
)

var (
	asciiDigit = span('0', '9')
	asciiWord  = setOf('a', 'z', 'A', 'Z', '0', '9', '_', '_')
	asciiSpace = setOf(' ', ' ', '\t', '\r') // [ \t\n\x0B\f\r]: \t..\r are contiguous
	hSpace     = setOf(' ', ' ', '\t', '\t', 0xA0, 0xA0, 0x1680, 0x1680, 0x180E, 0x180E, 0x2000, 0x200A, 0x202F, 0x202F, 0x205F, 0x205F, 0x3000, 0x3000)
	vSpace     = setOf('\n', '\r', 0x85, 0x85, 0x2028, 0x2029) // [\n\x0B\f\r\x85\u2028\u2029]
	lineTerms  = setOf('\n', '\n', '\r', '\r', 0x85, 0x85, 0x2028, 0x2029)
)

// posix are the US-ASCII POSIX classes of java.util.regex.Pattern.
var posix = map[string]runeSet{
	"Lower":  span('a', 'z'),
	"Upper":  span('A', 'Z'),
	"ASCII":  span(0, 0x7F),
	"Alpha":  setOf('a', 'z', 'A', 'Z'),
	"Digit":  asciiDigit,
	"Alnum":  setOf('a', 'z', 'A', 'Z', '0', '9'),
	"Punct":  setOf('!', '/', ':', '@', '[', '`', '{', '~'),
	"Graph":  span('!', '~'),
	"Print":  span(' ', '~'),
	"Blank":  setOf(' ', ' ', '\t', '\t'),
	"Cntrl":  setOf(0, 0x1F, 0x7F, 0x7F),
	"XDigit": setOf('0', '9', 'a', 'f', 'A', 'F'),
	"Space":  setOf(' ', ' ', '\t', '\r'),
}

// javaClasses are the java.lang.Character classes (\p{javaLowerCase}, ...).
func javaClass(name string) (runeSet, bool) {
	switch name {
	case "javaLowerCase":
		return fromTables(unicode.Ll, unicode.Other_Lowercase), true
	case "javaUpperCase":
		return fromTables(unicode.Lu, unicode.Other_Uppercase), true
	case "javaTitleCase":
		return fromTables(unicode.Lt), true
	case "javaDigit":
		return fromTables(unicode.Nd), true
	case "javaLetter":
		return fromTables(unicode.L), true
	case "javaLetterOrDigit":
		return fromTables(unicode.L, unicode.Nd), true
	case "javaAlphabetic":
		return alphabetic(), true
	case "javaIdeographic":
		return fromTables(unicode.Ideographic), true
	case "javaSpaceChar":
		return fromTables(unicode.Zs, unicode.Zl, unicode.Zp), true
	case "javaWhitespace":
		return union(intersect(fromTables(unicode.Zs, unicode.Zl, unicode.Zp), negate(setOf(0xA0, 0xA0, 0x2007, 0x2007, 0x202F, 0x202F))), setOf(0x09, 0x0D, 0x1C, 0x1F)), true
	case "javaISOControl":
		return setOf(0, 0x1F, 0x7F, 0x9F), true
	case "javaDefined":
		return assigned(), true
	}
	return nil, false
}

func assigned() runeSet {
	var all runeSet
	for name, t := range unicode.Categories {
		if len(name) == 1 {
			all = union(all, fromTables(t))
		}
	}
	return all
}

func alphabetic() runeSet {
	return fromTables(unicode.L, unicode.Nl, unicode.Other_Alphabetic)
}

// property resolves the name inside \p{...} like java.util.regex.Pattern.
func property(name string) (runeSet, bool) {
	if s, ok := posix[name]; ok {
		return s, true
	}
	if strings.HasPrefix(name, "java") {
		return javaClass(name)
	}
	if k, v, ok := strings.Cut(name, "="); ok {
		switch strings.ToLower(k) {
		case "gc", "general_category":
			return category(v)
		case "sc", "script":
			return script(v)
		case "blk", "block":
			return block(v)
		}
		return nil, false
	}
	if rest, ok := strings.CutPrefix(name, "In"); ok {
		return block(rest)
	}
	if rest, ok := strings.CutPrefix(name, "Is"); ok {
		if s, ok := category(rest); ok {
			return s, true
		}
		if s, ok := script(rest); ok {
			return s, true
		}
		return binaryProperty(rest)
	}
	if s, ok := category(name); ok {
		return s, true
	}
	return nil, false
}

func category(name string) (runeSet, bool) {
	switch name {
	case "LC":
		return fromTables(unicode.Lu, unicode.Ll, unicode.Lt), true
	case "LD":
		return fromTables(unicode.L, unicode.Nd), true
	case "L1":
		return span(0, 0xFF), true
	case "all":
		return everything(), true
	case "Cn":
		return negate(assigned()), true
	}
	if t, ok := unicode.Categories[name]; ok {
		return fromTables(t), true
	}
	return nil, false
}

// block resolves a block like Character.UnicodeBlock.forName: canonical name, canonical name without spaces or the
// constant identifier, case-insensitively.
func block(name string) (runeSet, bool) {
	key := strings.ToUpper(name)
	for _, b := range unicodeBlocks {
		canonical := strings.ToUpper(b.name)
		if key == b.id || key == canonical || key == strings.ReplaceAll(canonical, " ", "") {
			return span(b.lo, b.hi), true
		}
	}
	return nil, false
}

func script(name string) (runeSet, bool) {
	for k, t := range unicode.Scripts {
		if strings.EqualFold(k, name) {
			return fromTables(t), true
		}
	}
	return nil, false
}

func binaryProperty(name string) (runeSet, bool) {
	switch strings.ToLower(strings.ReplaceAll(name, "_", "")) {
	case "alphabetic":
		return alphabetic(), true
	case "letter":
		return fromTables(unicode.L), true
	case "ideographic":
		return fromTables(unicode.Ideographic), true
	case "lowercase":
		return fromTables(unicode.Ll, unicode.Other_Lowercase), true
	case "uppercase":
		return fromTables(unicode.Lu, unicode.Other_Uppercase), true
	case "titlecase":
		return fromTables(unicode.Lt), true
	case "punctuation":
		return fromTables(unicode.P), true
	case "control":
		return fromTables(unicode.Cc), true
	case "whitespace":
		return fromTables(unicode.White_Space), true
	case "digit":
		return fromTables(unicode.Nd), true
	case "hexdigit":
		return union(fromTables(unicode.Nd), fromTables(unicode.Hex_Digit)), true
	case "joincontrol":
		return fromTables(unicode.Join_Control), true
	case "noncharactercodepoint":
		return fromTables(unicode.Noncharacter_Code_Point), true
	case "assigned":
		return assigned(), true
	}
	return nil, false
}
