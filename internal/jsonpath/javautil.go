// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ron96g/json-filter-go/internal/value"
)

// jstr is a Java string: a sequence of UTF-16 code units.
type jstr []uint16

func toJ(s string) jstr { return utf16.Encode([]rune(s)) }

func (s jstr) String() string { return string(utf16.Decode(s)) }

func jlen(s string) int { return len(toJ(s)) }

// isLatin1 reports whether a Java String with these chars uses the compact LATIN1 coder (relevant for the JDK's
// StringIndexOutOfBoundsException messages, which differ between the coders).
func (s jstr) isLatin1() bool {
	for _, c := range s {
		if c > 0xff {
			return false
		}
	}
	return true
}

// charAt mirrors String.charAt including its exception.
func (s jstr) charAt(i int) uint16 {
	if i < 0 || i >= len(s) {
		if s.isLatin1() {
			throw(javaErr(ClassStringIndexOutOfBoundsException, fmt.Sprintf("String index out of range: %d", i)))
		}
		throw(javaErr(ClassStringIndexOutOfBoundsException, fmt.Sprintf("index %d, length %d", i, len(s))))
	}
	return s[i]
}

// substring mirrors String.substring(begin, end) including its exception.
func (s jstr) substring(begin, end int) jstr {
	if begin < 0 || begin > end || end > len(s) {
		throw(javaErr(ClassStringIndexOutOfBoundsException, fmt.Sprintf("begin %d, end %d, length %d", begin, end, len(s))))
	}
	return s[begin:end]
}

func jcontains(s jstr, c uint16) bool {
	for _, x := range s {
		if x == c {
			return true
		}
	}
	return false
}

// javaTrim mirrors String.trim (strips chars <= ' ').
func javaTrim(s jstr) jstr {
	b, e := 0, len(s)
	for b < e && s[b] <= ' ' {
		b++
	}
	for e > b && s[e-1] <= ' ' {
		e--
	}
	return s[b:e]
}

// javaSplit mirrors String.split(sep) for a single literal char: trailing empty strings are removed.
func javaSplit(s jstr, sep uint16) []jstr {
	if !jcontains(s, sep) {
		return []jstr{s}
	}
	var parts []jstr
	start := 0
	for i, c := range s {
		if c == sep {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	parts = append(parts, s[start:])
	for len(parts) > 0 && len(parts[len(parts)-1]) == 0 {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// isDigit mirrors Character.isDigit(char).
func isDigit(c uint16) bool {
	return unicode.IsDigit(rune(c))
}

// digitValue mirrors Character.digit(char, radix).
func digitValue(c uint16, radix int) int {
	r := rune(c)
	v := -1
	switch {
	case r >= '0' && r <= '9':
		v = int(r - '0')
	case r >= 'a' && r <= 'z':
		v = int(r-'a') + 10
	case r >= 'A' && r <= 'Z':
		v = int(r-'A') + 10
	case r >= 0xff21 && r <= 0xff3a:
		v = int(r-0xff21) + 10
	case r >= 0xff41 && r <= 0xff5a:
		v = int(r-0xff41) + 10
	case unicode.IsDigit(r):
		start := r
		for unicode.IsDigit(start - 1) {
			start--
		}
		v = int(r-start) % 10
	}
	if v >= radix {
		return -1
	}
	return v
}

func numberFormatForInput(s jstr) error {
	return javaErr(ClassNumberFormatException, `For input string: "`+s.String()+`"`)
}

// parseInt mirrors Integer.parseInt(s) (radix 10) including its NumberFormatException.
func parseInt(s jstr) int32 {
	v, ok := parseIntRadix(s, 10)
	if !ok {
		throw(numberFormatForInput(s))
	}
	return v
}

func parseIntRadix(s jstr, radix int) (int32, bool) {
	if len(s) == 0 {
		return 0, false
	}
	i, neg := 0, false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		i = 1
		if len(s) == 1 {
			return 0, false
		}
	}
	var acc int64
	for ; i < len(s); i++ {
		d := digitValue(s[i], radix)
		if d < 0 {
			return 0, false
		}
		acc = acc*int64(radix) + int64(d)
		if acc > math.MaxInt32+1 {
			return 0, false
		}
	}
	if neg {
		acc = -acc
	}
	if acc > math.MaxInt32 || acc < math.MinInt32 {
		return 0, false
	}
	return int32(acc), true
}

// parseBigDecimal mirrors new java.math.BigDecimal(String). The error is a NumberFormatException.
func parseBigDecimal(str string) (value.BigDecimal, error) {
	s := toJ(str)
	fail := func(msg string) (value.BigDecimal, error) {
		return value.BigDecimal{}, javaErr(ClassNumberFormatException, msg)
	}
	if len(s) == 0 {
		return fail("Index 0 out of bounds for length 0")
	}
	i := 0
	neg := false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		i++
	}
	var digits strings.Builder
	scale := int64(0)
	dot := false
	nDigits := 0
	exp := int64(0)
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case isDigit(c):
			digits.WriteByte(byte('0' + digitValue(c, 10)))
			nDigits++
			if dot {
				scale++
			}
			continue
		case c == '.':
			if dot {
				return fail("Character array contains more than one decimal point.")
			}
			dot = true
			continue
		case c == 'e' || c == 'E':
			if nDigits == 0 {
				return fail("No digits found.")
			}
			e, ok := parseExponent(s[i+1:])
			if !ok {
				return fail("Exponent overflow.")
			}
			exp = e
			i = len(s)
		default:
			return fail(fmt.Sprintf("Character %s is neither a decimal digit number, decimal point, nor \"e\" notation exponential mark.", jstr{c}.String()))
		}
	}
	if nDigits == 0 {
		return fail("No digits found.")
	}
	newScale := scale - exp
	if newScale > math.MaxInt32 || newScale < math.MinInt32 {
		return fail("Scale out of range.")
	}
	unscaled, _ := new(big.Int).SetString(digits.String(), 10)
	if neg {
		unscaled.Neg(unscaled)
	}
	return value.BigDecimal{Unscaled: unscaled, Scale: int32(newScale)}, nil
}

func parseExponent(s jstr) (int64, bool) {
	if len(s) == 0 {
		return 0, false
	}
	i, neg := 0, false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		i++
	}
	if i >= len(s) {
		return 0, false
	}
	var e int64
	for ; i < len(s); i++ {
		if !isDigit(s[i]) {
			return 0, false
		}
		e = e*10 + int64(digitValue(s[i], 10))
		if e > math.MaxInt32 {
			return 0, false
		}
	}
	if neg {
		e = -e
	}
	return e, true
}

// unescape mirrors com.jayway.jsonpath.internal.Utils.unescape.
func unescape(s jstr) jstr {
	out := make(jstr, 0, len(s))
	var unicodeBuf jstr
	hadSlash, inUnicode := false, false
	for _, ch := range s {
		if inUnicode {
			unicodeBuf = append(unicodeBuf, ch)
			if len(unicodeBuf) == 4 {
				v, ok := parseIntRadix(unicodeBuf, 16)
				if !ok {
					throw(jsonPathErr("Unable to parse unicode value: " + unicodeBuf.String()))
				}
				out = append(out, uint16(v))
				unicodeBuf = nil
				inUnicode = false
				hadSlash = false
			}
			continue
		}
		if hadSlash {
			hadSlash = false
			switch ch {
			case '\\':
				out = append(out, '\\')
			case '\'':
				out = append(out, '\'')
			case '"':
				out = append(out, '"')
			case 'r':
				out = append(out, '\r')
			case 'f':
				out = append(out, '\f')
			case 't':
				out = append(out, '\t')
			case 'n':
				out = append(out, '\n')
			case 'b':
				out = append(out, '\b')
			case 'u':
				inUnicode = true
			default:
				out = append(out, ch)
			}
			continue
		} else if ch == '\\' {
			hadSlash = true
			continue
		}
		out = append(out, ch)
	}
	if hadSlash {
		out = append(out, '\\')
	}
	return out
}

// javaClassName mirrors model.getClass().getName() for values of the JsonSmart provider.
func javaClassName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case []any:
		return classJSONArray
	case *value.Object:
		return classLinkedHashMap
	case KeySet:
		return classLinkedKeySet
	}
	return value.JavaClass(v)
}

// javaString mirrors String.valueOf(v) for values of the JsonSmart provider.
func javaString(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case int64:
		return strconv.FormatInt(x, 10)
	case *big.Int:
		return x.String()
	case float32:
		return formatFloat(x)
	case float64:
		return value.FormatDouble(x)
	case value.BigDecimal:
		return x.String()
	case []any:
		var sb strings.Builder
		writeJSON(&sb, x)
		return sb.String()
	case *value.Object:
		var sb strings.Builder
		sb.WriteByte('{')
		for i, k := range x.Keys() {
			if i > 0 {
				sb.WriteString(", ")
			}
			e, _ := x.Get(k)
			sb.WriteString(k)
			sb.WriteByte('=')
			sb.WriteString(javaString(e))
		}
		sb.WriteByte('}')
		return sb.String()
	case KeySet:
		return "[" + strings.Join(x, ", ") + "]"
	}
	return fmt.Sprint(v)
}

// writeJSON mirrors json-smart's JSONValue.writeJSONString with JSONStyle.NO_COMPRESS (used by JSONArray.toString()).
func writeJSON(sb *strings.Builder, v any) {
	switch x := v.(type) {
	case nil:
		sb.WriteString("null")
	case string:
		writeJSONString(sb, x)
	case float64:
		if math.IsInf(x, 0) {
			sb.WriteString("null")
		} else {
			sb.WriteString(value.FormatDouble(x))
		}
	case float32:
		if math.IsInf(float64(x), 0) {
			sb.WriteString("null")
		} else {
			sb.WriteString(formatFloat(x))
		}
	case []any:
		sb.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				sb.WriteByte(',')
			}
			writeJSON(sb, e)
		}
		sb.WriteByte(']')
	case KeySet:
		sb.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				sb.WriteByte(',')
			}
			writeJSONString(sb, e)
		}
		sb.WriteByte(']')
	case *value.Object:
		sb.WriteByte('{')
		for i, k := range x.Keys() {
			if i > 0 {
				sb.WriteByte(',')
			}
			e, _ := x.Get(k)
			writeJSONString(sb, k)
			sb.WriteByte(':')
			writeJSON(sb, e)
		}
		sb.WriteByte('}')
	default:
		sb.WriteString(javaString(v))
	}
}

// writeJSONString mirrors json-smart's quoting with JStylerObj.ESCAPE4Web.
func writeJSONString(sb *strings.Builder, s string) {
	sb.WriteByte('"')
	for _, c := range toJ(s) {
		switch c {
		case '"':
			sb.WriteString(`\"`)
		case '\\':
			sb.WriteString(`\\`)
		case '\b':
			sb.WriteString(`\b`)
		case '\f':
			sb.WriteString(`\f`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		case '/':
			sb.WriteString(`\/`)
		default:
			if c <= 0x1f || (c >= 0x7f && c <= 0x9f) || (c >= 0x2000 && c <= 0x20ff) {
				fmt.Fprintf(sb, `\u%04X`, c)
			} else {
				sb.WriteString(jstr{c}.String())
			}
		}
	}
	sb.WriteByte('"')
}

// doubleValue mirrors Number.doubleValue().
func doubleValue(v any) float64 {
	switch x := v.(type) {
	case int32:
		return float64(x)
	case int64:
		return float64(x)
	case *big.Int:
		f, _ := new(big.Float).SetInt(x).Float64()
		return f
	case float32:
		return float64(x)
	case float64:
		return x
	case value.BigDecimal:
		f, _ := x.Rat().Float64()
		return f
	}
	return 0
}

// intValue mirrors Number.intValue().
func intValue(v any) int32 {
	switch x := v.(type) {
	case int32:
		return x
	case int64:
		return int32(x)
	case *big.Int:
		return bigIntValue(x)
	case float32:
		return intValue(float64(x))
	case float64:
		switch {
		case math.IsNaN(x):
			return 0
		case x >= math.MaxInt32:
			return math.MaxInt32
		case x <= math.MinInt32:
			return math.MinInt32
		}
		return int32(x)
	case value.BigDecimal:
		return bigDecimalIntValue(x)
	}
	return 0
}

// bigIntValue mirrors BigInteger.intValue() (low-order 32 bits).
func bigIntValue(x *big.Int) int32 {
	m := new(big.Int).And(x, big.NewInt(0xffffffff))
	return int32(uint32(m.Uint64()))
}

// bigDecimalIntValue mirrors BigDecimal.intValue().
func bigDecimalIntValue(d value.BigDecimal) int32 {
	r := d.Rat()
	q := new(big.Int).Quo(r.Num(), r.Denom())
	return bigIntValue(q)
}

// formatFloat mirrors Float.toString. json-smart only produces Float for NaN; for other values the shortest float32
// digits are formatted in Java's notation.
func formatFloat(f float32) string {
	if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) || f == 0 {
		return value.FormatDouble(float64(f))
	}
	d, _ := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'e', -1, 32), 64)
	return value.FormatDouble(d)
}

// KeySet is the result of the keys() function: java.util.LinkedHashMap's key set view. It is a java.util.Set, not a
// java.util.List, so JsonPath does not treat it as an array.
type KeySet []string
