// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Package value is the JSON value model shared by the filter parser, the payload parser and the JsonPath engine.
//
// It reproduces the Java types the reference implementation works with, because equality and ordering in JSON-Filter
// are typed (spec/SPEC.md §6.6, §6.7):
//
//	JSON null   nil
//	boolean     bool                      java.lang.Boolean
//	string      string                    java.lang.String
//	number      int32                     java.lang.Integer
//	            int64                     java.lang.Long
//	            *big.Int                  java.math.BigInteger
//	            float32                   java.lang.Float (only json-smart's NaN)
//	            float64                   java.lang.Double
//	            BigDecimal                java.math.BigDecimal
//	array       []any                     java.util.List
//	object      *Object                   java.util.Map (insertion ordered)
package value

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Object is an insertion-ordered JSON object (like java.util.LinkedHashMap).
type Object struct {
	keys []string
	m    map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object {
	return &Object{m: map[string]any{}}
}

// Set adds or replaces a member. Replacing keeps the original position.
func (o *Object) Set(key string, v any) {
	if _, ok := o.m[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.m[key] = v
}

// Get returns the member value and whether it exists.
func (o *Object) Get(key string) (any, bool) {
	v, ok := o.m[key]
	return v, ok
}

// Has reports whether the member exists.
func (o *Object) Has(key string) bool {
	_, ok := o.m[key]
	return ok
}

// Keys returns the member names in insertion order.
func (o *Object) Keys() []string {
	return o.keys
}

// Len returns the number of members.
func (o *Object) Len() int {
	return len(o.keys)
}

// BigDecimal is an arbitrary precision decimal Unscaled × 10^-Scale (like java.math.BigDecimal).
type BigDecimal struct {
	Unscaled *big.Int
	Scale    int32
}

// ParseBigDecimal parses a decimal literal like new java.math.BigDecimal(String).
func ParseBigDecimal(s string) (BigDecimal, error) {
	mantissa, exp := s, int64(0)
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		e, err := strconv.ParseInt(strings.TrimPrefix(s[i+1:], "+"), 10, 32)
		if err != nil {
			return BigDecimal{}, fmt.Errorf("invalid BigDecimal %q", s)
		}
		mantissa, exp = s[:i], e
	}
	scale := int64(0)
	if i := strings.IndexByte(mantissa, '.'); i >= 0 {
		scale = int64(len(mantissa) - i - 1)
		mantissa = mantissa[:i] + mantissa[i+1:]
	}
	unscaled, ok := new(big.Int).SetString(strings.TrimPrefix(mantissa, "+"), 10)
	if !ok {
		return BigDecimal{}, fmt.Errorf("invalid BigDecimal %q", s)
	}
	return BigDecimal{Unscaled: unscaled, Scale: int32(scale - exp)}, nil
}

// Rat returns the exact value.
func (d BigDecimal) Rat() *big.Rat {
	r := new(big.Rat).SetInt(d.Unscaled)
	s := int64(d.Scale)
	if s < 0 {
		s = -s
	}
	p := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(s), nil))
	if d.Scale >= 0 {
		return r.Quo(r, p)
	}
	return r.Mul(r, p)
}

// String formats like java.math.BigDecimal.toString().
func (d BigDecimal) String() string {
	digits := new(big.Int).Abs(d.Unscaled).String()
	sign := ""
	if d.Unscaled.Sign() < 0 {
		sign = "-"
	}
	adjusted := int64(len(digits)) - 1 - int64(d.Scale)
	if d.Scale >= 0 && adjusted >= -6 {
		switch {
		case d.Scale == 0:
			return sign + digits
		case int(d.Scale) >= len(digits):
			return sign + "0." + strings.Repeat("0", int(d.Scale)-len(digits)) + digits
		}
		return sign + digits[:len(digits)-int(d.Scale)] + "." + digits[len(digits)-int(d.Scale):]
	}
	m := digits[:1]
	if len(digits) > 1 {
		m += "." + digits[1:]
	}
	e := "E"
	if adjusted >= 0 {
		e += "+"
	}
	return sign + m + e + strconv.FormatInt(adjusted, 10)
}

// IsNumber reports whether v is one of the number types.
func IsNumber(v any) bool {
	switch v.(type) {
	case int32, int64, *big.Int, float32, float64, BigDecimal:
		return true
	}
	return false
}

// IsComparable reports whether v is a java.lang.Comparable scalar (string, boolean or number).
func IsComparable(v any) bool {
	switch v.(type) {
	case string, bool:
		return true
	}
	return IsNumber(v)
}

// JavaClass returns the name of the Java class corresponding to v (used in diagnostics only).
func JavaClass(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "java.lang.Boolean"
	case string:
		return "java.lang.String"
	case int32:
		return "java.lang.Integer"
	case int64:
		return "java.lang.Long"
	case *big.Int:
		return "java.math.BigInteger"
	case float32:
		return "java.lang.Float"
	case float64:
		return "java.lang.Double"
	case BigDecimal:
		return "java.math.BigDecimal"
	case []any:
		return "java.util.List"
	case *Object:
		return "java.util.Map"
	}
	return fmt.Sprintf("%T", v)
}

// Equals implements Java's a.equals(b) for values of this model.
func Equals(a, b any) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case int32:
		y, ok := b.(int32)
		return ok && x == y
	case int64:
		y, ok := b.(int64)
		return ok && x == y
	case *big.Int:
		y, ok := b.(*big.Int)
		return ok && x.Cmp(y) == 0
	case float32:
		y, ok := b.(float32)
		return ok && floatBits(x) == floatBits(y)
	case float64:
		y, ok := b.(float64)
		return ok && doubleBits(x) == doubleBits(y)
	case BigDecimal:
		y, ok := b.(BigDecimal)
		return ok && x.Scale == y.Scale && x.Unscaled.Cmp(y.Unscaled) == 0
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !Equals(x[i], y[i]) {
				return false
			}
		}
		return true
	case *Object:
		y, ok := b.(*Object)
		if !ok || x.Len() != y.Len() {
			return false
		}
		for _, k := range x.keys {
			yv, ok := y.m[k]
			if !ok || !Equals(x.m[k], yv) {
				return false
			}
		}
		return true
	}
	return false
}

// doubleBits mirrors Double.doubleToLongBits (all NaNs are equal).
func doubleBits(f float64) uint64 {
	if math.IsNaN(f) {
		return 0x7ff8000000000000
	}
	return math.Float64bits(f)
}

// floatBits mirrors Float.floatToIntBits (all NaNs are equal).
func floatBits(f float32) uint32 {
	if f != f {
		return 0x7fc00000
	}
	return math.Float32bits(f)
}

// TypeMismatchError is returned by Compare when the values have different types (Java: ClassCastException).
type TypeMismatchError struct {
	Actual, Expected any
}

func (e *TypeMismatchError) Error() string {
	return fmt.Sprintf("class %s cannot be cast to class %s", JavaClass(e.Expected), JavaClass(e.Actual))
}

// Compare implements Java's a.compareTo(b) for comparable values: both must have the same type.
func Compare(a, b any) (int, error) {
	switch x := a.(type) {
	case string:
		if y, ok := b.(string); ok {
			return CompareUTF16(x, y), nil
		}
	case bool:
		if y, ok := b.(bool); ok {
			return compareBool(x, y), nil
		}
	case int32:
		if y, ok := b.(int32); ok {
			return cmp3(x < y, x > y), nil
		}
	case int64:
		if y, ok := b.(int64); ok {
			return cmp3(x < y, x > y), nil
		}
	case *big.Int:
		if y, ok := b.(*big.Int); ok {
			return x.Cmp(y), nil
		}
	case float32:
		if y, ok := b.(float32); ok {
			return CompareDouble(float64(x), float64(y)), nil
		}
	case float64:
		if y, ok := b.(float64); ok {
			return CompareDouble(x, y), nil
		}
	case BigDecimal:
		if y, ok := b.(BigDecimal); ok {
			return x.Rat().Cmp(y.Rat()), nil
		}
	}
	return 0, &TypeMismatchError{Actual: a, Expected: b}
}

func compareBool(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return 1
	}
	return -1
}

func cmp3(less, greater bool) int {
	switch {
	case less:
		return -1
	case greater:
		return 1
	}
	return 0
}

// CompareDouble implements Double.compare (-0.0 < 0.0; NaN is greater than everything and equal to itself).
func CompareDouble(x, y float64) int {
	switch {
	case x < y:
		return -1
	case x > y:
		return 1
	}
	bx, by := int64(doubleBits(x)), int64(doubleBits(y))
	return cmp3(bx < by, bx > by)
}

// CompareUTF16 compares strings by UTF-16 code units like String.compareTo. Lone surrogates encoded as WTF-8 (as
// produced by the payload parser) are decoded to their code unit.
func CompareUTF16(a, b string) int {
	ua, ub := ToUTF16(a), ToUTF16(b)
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			return cmp3(ua[i] < ub[i], true)
		}
	}
	return cmp3(len(ua) < len(ub), len(ua) > len(ub))
}

// ToUTF16 converts a (WTF-8) string to UTF-16 code units.
func ToUTF16(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		if s[i] == 0xED && i+2 < len(s) && s[i+1] >= 0xA0 && s[i+1] <= 0xBF && s[i+2] >= 0x80 && s[i+2] <= 0xBF {
			out = append(out, uint16(0xD000|uint16(s[i+1]&0x3F)<<6|uint16(s[i+2]&0x3F)))
			i += 3
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		out = utf16.AppendRune(out, r)
		i += n
	}
	return out
}

// FormatDouble formats like java.lang.Double.toString (JDK 19+ shortest-decimal algorithm).
func FormatDouble(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	case f == 0:
		if math.Signbit(f) {
			return "-0.0"
		}
		return "0.0"
	}
	s := strconv.FormatFloat(f, 'e', -1, 64)
	if mant, _, _ := strings.Cut(s, "e"); len(strings.Trim(mant, "-.")) == 1 {
		// Java also considers decimals of length 2 when the shortest has length 1 and picks the closest one.
		if two := strconv.FormatFloat(f, 'e', 1, 64); parse(two) == f {
			s = two
		}
	}
	mant, expPart, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expPart)
	neg := strings.HasPrefix(mant, "-")
	digits := strings.TrimRight(strings.ReplaceAll(strings.TrimPrefix(mant, "-"), ".", ""), "0")
	var out string
	if a := math.Abs(f); a >= 1e-3 && a < 1e7 {
		point := exp + 1
		switch {
		case point <= 0:
			out = "0." + strings.Repeat("0", -point) + digits
		case point >= len(digits):
			out = digits + strings.Repeat("0", point-len(digits)) + ".0"
		default:
			out = digits[:point] + "." + digits[point:]
		}
	} else {
		frac := digits[1:]
		if frac == "" {
			frac = "0"
		}
		out = digits[:1] + "." + frac + "E" + strconv.Itoa(exp)
	}
	if neg {
		return "-" + out
	}
	return out
}

func parse(s string) float64 {
	f, _ := strconv.ParseFloat(s, 64)
	return f
}
