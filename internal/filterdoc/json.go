// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Package filterdoc reads filter documents into the value model exactly like the reference implementation's Jackson
// ObjectMapper does (JSON: jackson-core 2.17; YAML: jackson-dataformat-yaml 2.17 on SnakeYAML 2.2).
package filterdoc

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ron96g/json-filter-go/internal/value"
)

// SyntaxError reports a document that is not well-formed (Jackson: JsonProcessingException).
type SyntaxError struct {
	Msg string
}

func (e *SyntaxError) Error() string { return e.Msg }

// Jackson's default StreamReadConstraints.
const (
	maxNestingDepth = 1000
	maxNumberLength = 1000
)

// ErrNoContent is returned for documents without any value.
var ErrNoContent = &SyntaxError{Msg: "No content to map due to end-of-input"}

// ParseJSON parses the first JSON value of data. Content after it is not read (ObjectMapper.readValue default).
func ParseJSON(data []byte) (any, error) {
	p := &jsonParser{s: string(data)}
	p.skipWS()
	if p.i >= len(p.s) {
		return nil, ErrNoContent
	}
	v, err := p.value(0)
	if err == nil && value.IsNumber(v) && p.i < len(p.s) {
		// Jackson requires white space after a root-level number ("Expected space separating root-level values").
		switch p.s[p.i] {
		case ' ', '\t', '\n', '\r':
		default:
			return nil, p.errorf("Unexpected character: Expected space separating root-level values")
		}
	}
	return v, err
}

type jsonParser struct {
	s string
	i int
}

func (p *jsonParser) errorf(format string, args ...any) error {
	return &SyntaxError{Msg: fmt.Sprintf(format, args...) + fmt.Sprintf(" (at offset %d)", p.i)}
}

func (p *jsonParser) skipWS() {
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func (p *jsonParser) value(depth int) (any, error) {
	if p.i >= len(p.s) {
		return nil, p.errorf("Unexpected end-of-input")
	}
	switch c := p.s[p.i]; {
	case c == '{':
		return p.object(depth + 1)
	case c == '[':
		return p.array(depth + 1)
	case c == '"':
		return p.str()
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	case strings.HasPrefix(p.s[p.i:], "true"):
		p.i += 4
		return true, p.literalEnd()
	case strings.HasPrefix(p.s[p.i:], "false"):
		p.i += 5
		return false, p.literalEnd()
	case strings.HasPrefix(p.s[p.i:], "null"):
		p.i += 4
		return nil, p.literalEnd()
	default:
		return nil, p.errorf("Unexpected character (%q)", c)
	}
}

// literalEnd rejects tokens like "truex" (Jackson: Unrecognized token).
func (p *jsonParser) literalEnd() error {
	if p.i < len(p.s) {
		if c := p.s[p.i]; c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c >= utf8.RuneSelf {
			return p.errorf("Unrecognized token")
		}
	}
	return nil
}

func (p *jsonParser) checkDepth(depth int) error {
	if depth > maxNestingDepth {
		return p.errorf("Document nesting depth (%d) exceeds the maximum allowed (%d)", depth, maxNestingDepth)
	}
	return nil
}

func (p *jsonParser) object(depth int) (any, error) {
	if err := p.checkDepth(depth); err != nil {
		return nil, err
	}
	p.i++
	obj := value.NewObject()
	p.skipWS()
	if p.i < len(p.s) && p.s[p.i] == '}' {
		p.i++
		return obj, nil
	}
	for {
		p.skipWS()
		if p.i >= len(p.s) || p.s[p.i] != '"' {
			return nil, p.errorf("Unexpected character: was expecting double-quote to start field name")
		}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if p.i >= len(p.s) || p.s[p.i] != ':' {
			return nil, p.errorf("Unexpected character: was expecting a colon to separate field name and value")
		}
		p.i++
		p.skipWS()
		v, err := p.value(depth)
		if err != nil {
			return nil, err
		}
		obj.Set(key.(string), v)
		p.skipWS()
		if p.i >= len(p.s) {
			return nil, p.errorf("Unexpected end-of-input: expected close marker for Object")
		}
		switch p.s[p.i] {
		case ',':
			p.i++
		case '}':
			p.i++
			return obj, nil
		default:
			return nil, p.errorf("Unexpected character: was expecting comma to separate Object entries")
		}
	}
}

func (p *jsonParser) array(depth int) (any, error) {
	if err := p.checkDepth(depth); err != nil {
		return nil, err
	}
	p.i++
	arr := []any{}
	p.skipWS()
	if p.i < len(p.s) && p.s[p.i] == ']' {
		p.i++
		return arr, nil
	}
	for {
		p.skipWS()
		v, err := p.value(depth)
		if err != nil {
			return nil, err
		}
		arr = append(arr, v)
		p.skipWS()
		if p.i >= len(p.s) {
			return nil, p.errorf("Unexpected end-of-input: expected close marker for Array")
		}
		switch p.s[p.i] {
		case ',':
			p.i++
		case ']':
			p.i++
			return arr, nil
		default:
			return nil, p.errorf("Unexpected character: was expecting comma to separate Array entries")
		}
	}
}

func (p *jsonParser) str() (any, error) {
	p.i++
	var b strings.Builder
	for {
		if p.i >= len(p.s) {
			return nil, p.errorf("Unexpected end-of-input in VALUE_STRING")
		}
		c := p.s[p.i]
		switch {
		case c == '"':
			p.i++
			return b.String(), nil
		case c < 0x20:
			return nil, p.errorf("Illegal unquoted character: has to be escaped using backslash to be included in string value")
		case c != '\\':
			b.WriteByte(c)
			p.i++
			continue
		}
		p.i++
		if p.i >= len(p.s) {
			return nil, p.errorf("Unexpected end-of-input in character escape sequence")
		}
		e := p.s[p.i]
		p.i++
		switch e {
		case '"', '\\', '/':
			b.WriteByte(e)
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'u':
			u, err := p.hex4()
			if err != nil {
				return nil, err
			}
			if utf16.IsSurrogate(rune(u)) && u < 0xDC00 && strings.HasPrefix(p.s[p.i:], `\u`) {
				save := p.i
				p.i += 2
				if lo, err := p.hex4(); err == nil && lo >= 0xDC00 && lo <= 0xDFFF {
					b.WriteRune(utf16.DecodeRune(rune(u), rune(lo)))
					continue
				}
				p.i = save
			}
			writeCodeUnit(&b, u)
		default:
			return nil, p.errorf("Unrecognized character escape %q", e)
		}
	}
}

func (p *jsonParser) hex4() (uint16, error) {
	if p.i+4 > len(p.s) {
		return 0, p.errorf("Unexpected end-of-input in character escape sequence")
	}
	v, err := strconv.ParseUint(p.s[p.i:p.i+4], 16, 16)
	if err != nil {
		return 0, p.errorf("Unexpected character in escape sequence: expected a hex-digit")
	}
	p.i += 4
	return uint16(v), nil
}

// writeCodeUnit writes a BMP code unit; lone surrogates are written in WTF-8 (like the payload parser).
func writeCodeUnit(b *strings.Builder, u uint16) {
	if utf16.IsSurrogate(rune(u)) {
		b.WriteByte(0xED)
		b.WriteByte(byte(0x80 | (u>>6)&0x3F))
		b.WriteByte(byte(0x80 | u&0x3F))
		return
	}
	b.WriteRune(rune(u))
}

func (p *jsonParser) number() (any, error) {
	start := p.i
	if p.s[p.i] == '-' {
		p.i++
	}
	digits := p.digits()
	switch {
	case digits == 0:
		return nil, p.errorf("Unexpected character: expected digit (0-9) to follow minus sign, for valid numeric value")
	case digits > 1 && p.s[p.i-digits] == '0':
		return nil, p.errorf("Invalid numeric value: Leading zeroes not allowed")
	}
	isFloat := false
	if p.i < len(p.s) && p.s[p.i] == '.' {
		p.i++
		isFloat = true
		if p.digits() == 0 {
			return nil, p.errorf("Unexpected character: Decimal point not followed by a digit")
		}
	}
	if p.i < len(p.s) && (p.s[p.i] == 'e' || p.s[p.i] == 'E') {
		p.i++
		isFloat = true
		if p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
			p.i++
		}
		if p.digits() == 0 {
			return nil, p.errorf("Unexpected character: Exponent indicator not followed by a digit")
		}
	}
	text := p.s[start:p.i]
	if isFloat {
		f, err := strconv.ParseFloat(text, 64)
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return nil, p.errorf("Malformed numeric value '%s'", text)
		}
		return f, nil
	}
	if digits > maxNumberLength {
		return nil, p.errorf("Number value length (%d) exceeds the maximum allowed (%d)", digits, maxNumberLength)
	}
	return Integer(text), nil
}

func (p *jsonParser) digits() int {
	n := 0
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
		n++
	}
	return n
}

// Integer types a decimal integer literal by value: int32, int64 or *big.Int.
func Integer(text string) any {
	if v, err := strconv.ParseInt(text, 10, 32); err == nil {
		return int32(v)
	}
	if v, err := strconv.ParseInt(text, 10, 64); err == nil {
		return v
	}
	b, _ := new(big.Int).SetString(text, 10)
	return b
}
