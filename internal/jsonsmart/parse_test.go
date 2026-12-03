// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonsmart

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"

	"github.com/ron96g/json-filter-go/internal/value"
)

// TestCorpus compares Parse with the behaviour of json-smart observed by the Java oracle (corpus_test.go).
func TestCorpus(t *testing.T) {
	for i, tc := range corpus {
		v, err := Parse(tc.in)
		if got := dumpResult(v, err); got != tc.want {
			t.Errorf("#%d Parse(%q)\n got: %s\nwant: %s", i, tc.in, got, tc.want)
		}
	}
}

func TestParseErrorMessages(t *testing.T) {
	tests := []struct {
		err  ParseError
		want string
	}{
		{ParseError{3, ErrorUnexpectedChar, 'x'}, "Unexpected character (x) at position 3."},
		{ParseError{3, ErrorUnexpectedToken, "abc"}, "Unexpected token abc at position 3."},
		{ParseError{3, ErrorUnexpectedException, "boom"}, "Unexpected exception boom occur at position 3."},
		{ParseError{3, ErrorUnexpectedEOF, nil}, "Unexpected End Of File position 3: null"},
		{ParseError{3, ErrorUnexpectedUnicode, 'G'}, "Unexpected unicode escape sequence G at position 3."},
		{ParseError{3, ErrorUnexpectedDuplicateKey, "k"}, "Unexpected duplicate key:k at position 3."},
		{ParseError{3, ErrorUnexpectedLeading0, "01"}, "Unexpected leading 0 in digit for token:01 at position 3."},
		{ParseError{3, ErrorUnexpectedJSONDepth, '['}, "Malicious payload, having non natural depths, parsing stoped on [ at position 3."},
		{ParseError{3, 42, nil}, "Unkown error at position 3."},
		{ParseError{0, ErrorUnexpectedChar, rune(0xD83D)}, "Unexpected character (\xed\xa0\xbd) at position 0."},
		{ParseError{0, ErrorUnexpectedChar, '😀'}, "Unexpected character (😀) at position 0."},
	}
	for _, tc := range tests {
		if got := tc.err.Error(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestParseErrorFields(t *testing.T) {
	_, err := Parse(`{"a" 1}`)
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Position != 4 || pe.ErrorType != ErrorUnexpectedChar || pe.Unexpected != '1' {
		t.Fatalf("got %#v", err)
	}
	_, err = Parse("[11111111111111111111\x01]")
	var nfe *NumberFormatError
	if !errors.As(err, &nfe) || nfe.Input != "11111111\x01" {
		t.Fatalf("got %#v", err)
	}
}

func dumpResult(v any, err error) string {
	var b strings.Builder
	var pe *ParseError
	var nfe *NumberFormatError
	switch {
	case errors.As(err, &pe):
		b.WriteString("ERR:ParseException:")
		dumpString(&b, err.Error())
	case errors.As(err, &nfe):
		b.WriteString("ERR:NumberFormatException:")
		dumpString(&b, err.Error())
	case err != nil:
		return "ERR:unexpected Go error type: " + err.Error()
	default:
		dump(&b, v)
	}
	return b.String()
}

// dump writes the same canonical, typed representation as the Java oracle.
func dump(b *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString("B:" + strconv.FormatBool(x))
	case string:
		b.WriteString("S:")
		dumpString(b, x)
	case int32:
		b.WriteString("I:" + strconv.FormatInt(int64(x), 10))
	case int64:
		b.WriteString("L:" + strconv.FormatInt(x, 10))
	case *big.Int:
		b.WriteString("BI:" + x.String())
	case float64:
		b.WriteString("D:" + strconv.FormatUint(math.Float64bits(x), 16))
	case float32:
		b.WriteString("F:" + strconv.FormatUint(uint64(math.Float32bits(x)), 16))
	case value.BigDecimal:
		fmt.Fprintf(b, "BD:(%s,%d)", x.Unscaled, x.Scale)
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			dump(b, e)
		}
		b.WriteByte(']')
	case *value.Object:
		b.WriteByte('{')
		for i, k := range x.Keys() {
			if i > 0 {
				b.WriteByte(',')
			}
			dumpString(b, k)
			b.WriteByte(':')
			e, _ := x.Get(k)
			dump(b, e)
		}
		b.WriteByte('}')
	default:
		fmt.Fprintf(b, "?%T", v)
	}
}

func dumpString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, u := range toUTF16(s) {
		if u < 0x20 || u > 0x7e || u == '"' || u == '\\' {
			fmt.Fprintf(b, "\\u%04X", u)
		} else {
			b.WriteByte(byte(u))
		}
	}
	b.WriteByte('"')
}

// Lone surrogates are WTF-8 encoded in results and decoded back from WTF-8 input; other invalid bytes are U+FFFD.
func TestWTF8(t *testing.T) {
	tests := []struct{ in, want string }{
		{`"\uD83D"`, "\xed\xa0\xbd"},
		{"\"\xed\xa0\xbd\"", "\xed\xa0\xbd"},
		{"\"\xed\xa0\xbd\\uDE00\"", "😀"},
		{"\"\xff\xed\xa0\"", "\uFFFD\uFFFD\uFFFD"},
	}
	for _, tc := range tests {
		if got, err := Parse(tc.in); err != nil || got != tc.want {
			t.Errorf("Parse(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}
