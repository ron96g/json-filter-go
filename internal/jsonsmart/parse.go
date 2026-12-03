// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Package jsonsmart parses JSON text exactly like net.minidev json-smart 2.5.1 in the configuration used by Jayway
// JsonPath's default JsonSmartJsonProvider (JSONParser.MODE_PERMISSIVE, ordered maps).
//
// The parser is a port of JSONParserBase, JSONParserMemory and JSONParserString, specialised to MODE_PERMISSIVE
// (which sets every flag): branches that cannot be taken with these flags are omitted. Like Java, it works on UTF-16
// code units, so error positions are Java string indices.
//
// String conventions: Java strings are UTF-16 and may contain lone surrogates, which valid UTF-8 cannot represent.
// Results (strings, object keys and characters quoted in error messages) therefore use WTF-8: surrogate pairs become
// one rune, and a lone surrogate is encoded like a code point (3 bytes ED A0..BF 80..BF). This is lossless, so two
// different lone surrogates stay different (e.g. as object keys), exactly as in Java. Conversely the input is decoded
// as WTF-8: such byte sequences become the surrogate code unit, any other invalid UTF-8 byte becomes U+FFFD.
package jsonsmart

import (
	"math"
	"slices"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ron96g/json-filter-go/internal/value"
)

const (
	// eoi is JSONParserBase.EOI: the character returned at end of input. A literal U+001A in the input is
	// indistinguishable from it, as in Java.
	eoi = 0x1A
	// maxStop is JSONParserBase.MAX_STOP: characters >= maxStop never stop a non-quoted string.
	maxStop = 126
	// maxDepth is JSONParserBase.MAX_DEPTH (MODE_PERMISSIVE includes LIMIT_JSON_DEPTH).
	maxDepth = 400
)

type stopSet [maxStop]bool

var stopArray, stopKey, stopValue, stopX stopSet

func init() {
	stopKey[':'], stopKey[eoi] = true, true
	stopValue[','], stopValue['}'], stopValue[eoi] = true, true, true
	stopArray[','], stopArray[']'], stopArray[eoi] = true, true, true
	stopX[eoi] = true
}

// floatNaN is Float.valueOf(Float.NaN), which json-smart returns for the literal NaN (ACCEPT_NAN).
var floatNaN = math.Float32frombits(0x7fc00000)

type parser struct {
	in    []uint16
	pos   int
	c     uint16
	depth int
	// xs is the last extracted token (JSONParserBase.xs); it may alias in or sb and must be consumed immediately.
	xs []uint16
	sb []uint16
}

// Parse parses text like `new JSONParser(JSONParser.MODE_PERMISSIVE).parse(text, JSONValue.defaultReader.DEFAULT_ORDERED)`
// (that is what com.jayway.jsonpath.spi.json.JsonSmartJsonProvider.parse(String) does).
//
// Results: null → nil, booleans → bool, strings → string, Integer → int32, Long → int64, BigInteger → *big.Int,
// Double → float64, BigDecimal → value.BigDecimal, Float (only the literal NaN) → float32, arrays → []any,
// objects → *value.Object. Errors are *ParseError, or *NumberFormatError for the one input shape where Java lets a
// java.lang.NumberFormatException escape.
//
// MODE_PERMISSIVE has no trailing data check: anything after the first complete value is ignored.
func Parse(text string) (any, error) {
	p := &parser{in: toUTF16(text), pos: -1}
	p.read()
	// readFirst equals readMain(stopX) because the DEFAULT_ORDERED mapper's convert is the identity.
	return p.readMain(&stopX)
}

func (p *parser) read() {
	p.pos++
	if p.pos >= len(p.in) {
		p.c = eoi
	} else {
		p.c = p.in[p.pos]
	}
}

// readNoEnd reads the next character, which must not be the end of input.
func (p *parser) readNoEnd() error {
	p.read()
	if p.pos >= len(p.in) {
		return newError(p.pos-1, ErrorUnexpectedEOF, "EOF")
	}
	return nil
}

func (p *parser) readMain(stop *stopSet) (any, error) {
	for {
		switch p.c {
		case ' ', '\r', '\n', '\t':
			p.read()
			continue
		case ':', '}', ']':
			return nil, newError(p.pos, ErrorUnexpectedChar, rune(p.c))
		case '{':
			return p.readObject()
		case '[':
			return p.readArray()
		case '"', '\'':
			if err := p.readString(); err != nil {
				return nil, err
			}
			return str(p.xs), nil
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', '-':
			return p.readNumber(stop)
		}
		// Java's cases 'n', 'f', 't' and 'N' accept their literal; everything else (including these when the token
		// differs) is a non-quoted string (ACCEPT_NON_QUOTE). The case is chosen by the first character, before
		// trimming: "\vnull" is the string "null".
		first := p.c
		p.readNQString(stop)
		s := str(p.xs)
		switch {
		case first == 'n' && s == "null":
			return nil, nil
		case first == 'f' && s == "false":
			return false, nil
		case first == 't' && s == "true":
			return true, nil
		case first == 'N' && s == "NaN":
			return floatNaN, nil
		}
		return s, nil
	}
}

func (p *parser) readArray() (any, error) {
	if p.depth++; p.depth > maxDepth {
		return nil, newError(p.pos, ErrorUnexpectedJSONDepth, rune(p.c))
	}
	arr := []any{}
	p.read()
	for {
		switch p.c {
		case ' ', '\r', '\n', '\t', ',': // ACCEPT_USELESS_COMMA: commas are never checked
			p.read()
		case ']':
			p.depth--
			p.read()
			return arr, nil
		case ':', '}':
			return nil, newError(p.pos, ErrorUnexpectedChar, rune(p.c))
		case eoi:
			return nil, newError(p.pos-1, ErrorUnexpectedEOF, "EOF")
		default:
			v, err := p.readMain(&stopArray)
			if err != nil {
				return nil, err
			}
			arr = append(arr, v)
		}
	}
}

func (p *parser) readObject() (any, error) {
	if p.depth++; p.depth > maxDepth {
		return nil, newError(p.pos, ErrorUnexpectedJSONDepth, rune(p.c))
	}
	obj := value.NewObject()
	for {
		p.read()
		switch p.c {
		case ' ', '\r', '\t', '\n', ',': // ACCEPT_USELESS_COMMA: commas are never checked
			continue
		case ':', ']', '[', '{':
			return nil, newError(p.pos, ErrorUnexpectedChar, rune(p.c))
		case '}':
			p.depth--
			p.read()
			return obj, nil
		}
		if p.c == '"' || p.c == '\'' {
			if err := p.readString(); err != nil {
				return nil, err
			}
		} else {
			p.readNQString(&stopKey)
		}
		key := str(p.xs)
		p.skipSpace()
		if p.c != ':' {
			if p.c == eoi {
				return nil, newError(p.pos-1, ErrorUnexpectedEOF, nil)
			}
			return nil, newError(p.pos-1, ErrorUnexpectedChar, rune(p.c))
		}
		if err := p.readNoEnd(); err != nil {
			return nil, err
		}
		v, err := p.readMain(&stopValue)
		if err != nil {
			return nil, err
		}
		// LinkedHashMap.put: a duplicate key keeps its first position and gets the last value.
		obj.Set(key, v)
		p.skipSpace()
		switch p.c {
		case '}':
			p.depth--
			p.read()
			return obj, nil
		case eoi:
			return nil, newError(p.pos-1, ErrorUnexpectedEOF, nil)
		case ',':
		default:
			return nil, newError(p.pos-1, ErrorUnexpectedToken, rune(p.c))
		}
	}
}

// readString reads a quoted string (both quote characters are accepted, ACCEPT_SIMPLE_QUOTE) into xs.
func (p *parser) readString() error {
	end := p.indexOf(p.c, p.pos+1)
	if end == -1 {
		return newError(len(p.in), ErrorUnexpectedEOF, nil)
	}
	p.xs = p.in[p.pos+1 : end]
	if !slices.Contains(p.xs, '\\') {
		// Fast path: IGNORE_CONTROL_CHAR skips checkControleChar, so control characters are kept here.
		p.pos = end
		p.read()
		return nil
	}
	p.sb = p.sb[:0]
	return p.readString2()
}

// readString2 decodes a quoted string containing escapes. Unlike the fast path, it drops control characters and
// DEL (IGNORE_CONTROL_CHAR), drops unknown escapes together with their backslash, and treats U+001A as end of input.
func (p *parser) readString2() error {
	sep := p.c
	for {
		p.read()
		switch c := p.c; {
		case c == eoi:
			return newError(p.pos-1, ErrorUnexpectedEOF, nil)
		case c == sep:
			p.read()
			p.xs = p.sb
			return nil
		case c == '\\':
			p.read()
			switch p.c {
			case 't':
				p.sb = append(p.sb, '\t')
			case 'n':
				p.sb = append(p.sb, '\n')
			case 'r':
				p.sb = append(p.sb, '\r')
			case 'f':
				p.sb = append(p.sb, '\f')
			case 'b':
				p.sb = append(p.sb, '\b')
			case '\\', '/', '\'', '"':
				p.sb = append(p.sb, p.c)
			case 'u', 'x':
				n := 4
				if p.c == 'x' {
					n = 2
				}
				u, err := p.readUnicode(n)
				if err != nil {
					return err
				}
				p.sb = append(p.sb, u)
			}
		case c <= 31 || c == 127:
		default:
			p.sb = append(p.sb, c)
		}
	}
}

func (p *parser) readUnicode(totalChars int) (uint16, error) {
	var v uint16
	for range totalChars {
		v *= 16
		p.read()
		switch c := p.c; {
		case c >= '0' && c <= '9':
			v += c - '0'
		case c >= 'A' && c <= 'F':
			v += c - 'A' + 10
		case c >= 'a' && c <= 'f':
			v += c - 'a' + 10
		case c == eoi:
			return 0, newError(p.pos, ErrorUnexpectedEOF, "EOF")
		default:
			return 0, newError(p.pos, ErrorUnexpectedUnicode, rune(c))
		}
	}
	return v, nil
}

// readNQString reads a non-quoted string up to a stop character into xs (trimmed).
func (p *parser) readNQString(stop *stopSet) {
	start := p.pos
	p.skipNQString(stop)
	p.extractStringTrim(start, p.pos)
}

// continuesAsString reports whether the character after a number token turns the token into a non-quoted string.
func (p *parser) continuesAsString(stop *stopSet) bool {
	return p.c < maxStop && !stop[p.c] && p.c != eoi
}

// readNumber is JSONParserMemory.readNumber: a token starting with a digit or '-' is a number unless it continues
// with something other than whitespace and a stop character, in which case it is a non-quoted string.
func (p *parser) readNumber(stop *stopSet) (any, error) {
	start := p.pos
	p.read()
	p.skipDigits()
	if p.c != '.' && p.c != 'E' && p.c != 'e' {
		p.skipSpace()
		if p.continuesAsString(stop) {
			return p.nqStringFrom(start, stop), nil
		}
		p.extractStringTrim(start, p.pos)
		return p.parseNumber(p.xs)
	}
	if p.c == '.' {
		p.read()
		p.skipDigits()
	}
	if p.c != 'E' && p.c != 'e' {
		p.skipSpace()
		if p.continuesAsString(stop) {
			return p.nqStringFrom(start, stop), nil
		}
		p.extractStringTrim(start, p.pos)
		return p.extractFloat()
	}
	p.read()
	if p.c == '+' || p.c == '-' || p.c >= '0' && p.c <= '9' {
		p.read()
		p.skipDigits()
		p.skipSpace()
		if p.continuesAsString(stop) {
			return p.nqStringFrom(start, stop), nil
		}
		p.extractStringTrim(start, p.pos)
		return p.extractFloat()
	}
	return p.nqStringFrom(start, stop), nil
}

func (p *parser) nqStringFrom(start int, stop *stopSet) string {
	p.skipNQString(stop)
	p.extractStringTrim(start, p.pos)
	return str(p.xs)
}

func (p *parser) skipDigits() {
	for p.c >= '0' && p.c <= '9' {
		p.read()
	}
}

func (p *parser) skipNQString(stop *stopSet) {
	for p.c != eoi && (p.c >= maxStop || !stop[p.c]) {
		p.read()
	}
}

// skipSpace skips every character <= ' ' (including control characters) except end of input.
func (p *parser) skipSpace() {
	for p.c <= ' ' && p.c != eoi {
		p.read()
	}
}

func (p *parser) extractStringTrim(start, stop int) {
	for start < stop-1 && isJavaWhitespace(p.in[start]) {
		start++
	}
	for stop-1 > start && isJavaWhitespace(p.in[stop-1]) {
		stop--
	}
	p.xs = p.in[start:stop]
}

func (p *parser) indexOf(c uint16, from int) int {
	for i := max(from, 0); i < len(p.in); i++ {
		if p.in[i] == c {
			return i
		}
	}
	return -1
}

// isJavaWhitespace is java.lang.Character.isWhitespace(char).
func isJavaWhitespace(c uint16) bool {
	switch {
	case c >= '\t' && c <= '\r', c >= 0x1C && c <= ' ':
		return true
	case c == 0x1680, c >= 0x2000 && c <= 0x2006, c >= 0x2008 && c <= 0x200A,
		c == 0x2028, c == 0x2029, c == 0x205F, c == 0x3000:
		return true
	}
	return false
}

// toUTF16 converts WTF-8 text to UTF-16 code units (see package doc).
func toUTF16(s string) []uint16 {
	u := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && n == 1 && i+2 < len(s) && s[i] == 0xED && s[i+1]&0xE0 == 0xA0 && s[i+2]&0xC0 == 0x80 {
			r, n = 0xD000|rune(s[i+1]&0x3F)<<6|rune(s[i+2]&0x3F), 3
		}
		if r >= 0x10000 {
			r1, r2 := utf16.EncodeRune(r)
			u = append(u, uint16(r1), uint16(r2))
		} else {
			u = append(u, uint16(r))
		}
		i += n
	}
	return u
}

// str converts UTF-16 code units to a WTF-8 string (see package doc).
func str(u []uint16) string {
	b := make([]byte, 0, len(u))
	for i := 0; i < len(u); i++ {
		r := rune(u[i])
		switch {
		case r < utf8.RuneSelf:
			b = append(b, byte(r))
			continue
		case utf16.IsSurrogate(r):
			if r < 0xDC00 && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF {
				i++
				r = utf16.DecodeRune(r, rune(u[i]))
			} else {
				b = append(b, 0xED, 0x80|byte(r>>6)&0x3F, 0x80|byte(r)&0x3F)
				continue
			}
		}
		b = utf8.AppendRune(b, r)
	}
	return string(b)
}
