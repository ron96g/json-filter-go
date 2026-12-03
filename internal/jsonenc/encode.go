// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Package jsonenc writes values of package value as JSON the way Jackson does: compact (ObjectMapper.writeValueAsString)
// and pretty (JsonNode.toPrettyString, DefaultPrettyPrinter).
package jsonenc

import (
	"encoding/base64"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ron96g/json-filter-go/internal/value"
)

// Compact encodes v without whitespace.
func Compact(v any) string {
	var b strings.Builder
	write(&b, v, -1)
	return b.String()
}

// Pretty encodes v like Jackson's DefaultPrettyPrinter: objects one member per line indented by two spaces with
// " : " separators, arrays on one line ("[ 1, 2 ]"), empty containers as "{ }" and "[ ]".
func Pretty(v any) string {
	var b strings.Builder
	write(&b, v, 0)
	return b.String()
}

func write(b *strings.Builder, v any, level int) {
	pretty := level >= 0
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case string:
		writeString(b, x)
	case int32:
		b.WriteString(strconv.FormatInt(int64(x), 10))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case *big.Int:
		b.WriteString(x.String())
	case float32:
		writeFloat(b, float64(x), func() string { return strconv.FormatFloat(float64(x), 'g', -1, 32) })
	case float64:
		writeFloat(b, x, func() string { return value.FormatDouble(x) })
	case value.BigDecimal:
		b.WriteString(x.String())
	case []byte:
		writeString(b, base64.StdEncoding.EncodeToString(x))
	case []any:
		if len(x) == 0 {
			b.WriteString(ifThen(pretty, "[ ]", "[]"))
			return
		}
		b.WriteString(ifThen(pretty, "[ ", "["))
		for i, e := range x {
			if i > 0 {
				b.WriteString(ifThen(pretty, ", ", ","))
			}
			write(b, e, next(level))
		}
		b.WriteString(ifThen(pretty, " ]", "]"))
	case *value.Object:
		if x.Len() == 0 {
			b.WriteString(ifThen(pretty, "{ }", "{}"))
			return
		}
		b.WriteByte('{')
		for i, k := range x.Keys() {
			if i > 0 {
				b.WriteByte(',')
			}
			if pretty {
				b.WriteString("\n" + strings.Repeat("  ", level+1))
			}
			writeString(b, k)
			b.WriteString(ifThen(pretty, " : ", ":"))
			e, _ := x.Get(k)
			write(b, e, next(level))
		}
		if pretty {
			b.WriteString("\n" + strings.Repeat("  ", level))
		}
		b.WriteByte('}')
	default:
		panic(fmt.Sprintf("jsonenc: unsupported type %T", v))
	}
}

func next(level int) int {
	if level < 0 {
		return -1
	}
	return level + 1
}

func ifThen(c bool, a, b string) string {
	if c {
		return a
	}
	return b
}

// writeFloat writes non-finite numbers as strings (Jackson's WRITE_NAN_AS_STRINGS default).
func writeFloat(b *strings.Builder, f float64, format func() string) {
	switch {
	case math.IsNaN(f):
		b.WriteString(`"NaN"`)
	case math.IsInf(f, 1):
		b.WriteString(`"Infinity"`)
	case math.IsInf(f, -1):
		b.WriteString(`"-Infinity"`)
	default:
		b.WriteString(format())
	}
}

const hexDigits = "0123456789ABCDEF"

// writeString quotes like Jackson: '"' and '\\' escaped, control characters as \b \t \n \f \r or \u00XX, everything
// else verbatim. Lone surrogates (WTF-8) are written as \uXXXX escapes so the output stays valid UTF-8.
func writeString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for i := 0; i < len(s); {
		c := s[i]
		if c == 0xED && i+2 < len(s) && s[i+1] >= 0xA0 && s[i+1] <= 0xBF {
			fmt.Fprintf(b, `\u%04X`, 0xD000|uint16(s[i+1]&0x3F)<<6|uint16(s[i+2]&0x3F))
			i += 3
			continue
		}
		if c >= utf8.RuneSelf {
			r, n := utf8.DecodeRuneInString(s[i:])
			b.WriteRune(r)
			i += n
			continue
		}
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if c < 0x20 {
				b.WriteString(`\u00`)
				b.WriteByte(hexDigits[c>>4])
				b.WriteByte(hexDigits[c&0xF])
			} else {
				b.WriteByte(c)
			}
		}
		i++
	}
	b.WriteByte('"')
}
