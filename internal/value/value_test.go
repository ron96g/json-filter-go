// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package value

import (
	"math"
	"math/big"
	"strconv"
	"testing"
)

// The expected strings were produced by OpenJDK 21 (Double.toString / BigDecimal.toString).
func TestFormatDoubleMatchesJDK(t *testing.T) {
	for _, c := range [][2]string{
		{"1.0", "1.0"},
		{"100.0", "100.0"},
		{"1e7", "1.0E7"},
		{"9999999.0", "9999999.0"},
		{"1e-3", "0.001"},
		{"0.001", "0.001"},
		{"0.0009999", "9.999E-4"},
		{"1e23", "1.0E23"},
		{"4.9e-324", "4.9E-324"},
		{"1.7976931348623157e308", "1.7976931348623157E308"},
		{"0.1", "0.1"},
		{"2.0E-3", "0.002"},
		{"123456789.0", "1.23456789E8"},
		{"1.2345678901234567E19", "1.2345678901234567E19"},
		{"-1.5", "-1.5"},
		{"1e22", "1.0E22"},
		{"5e-324", "4.9E-324"},
		{"3.141592653589793", "3.141592653589793"},
		{"1e-7", "1.0E-7"},
		{"12345.678", "12345.678"},
	} {
		f, _ := strconv.ParseFloat(c[0], 64)
		if got := FormatDouble(f); got != c[1] {
			t.Errorf("%s: got %s, Java %s", c[0], got, c[1])
		}
	}
	for f, want := range map[float64]string{math.NaN(): "NaN", math.Inf(1): "Infinity", math.Inf(-1): "-Infinity", 0: "0.0", math.Copysign(0, -1): "-0.0"} {
		if got := FormatDouble(f); got != want {
			t.Errorf("%v: got %s", f, got)
		}
	}
}

func TestBigDecimalMatchesJDK(t *testing.T) {
	for _, c := range [][2]string{
		{"1.000000000000000000", "1.000000000000000000"},
		{"1.234567890123456e2", "123.4567890123456"},
		{"3.14159265358979323846264338327950288", "3.14159265358979323846264338327950288"},
		{"1E+400", "1E+400"},
		{"-0.000000012345", "-1.2345E-8"},
		{"12345678901234567890123E-30", "1.2345678901234567890123E-8"},
		{"1E3", "1E+3"},
	} {
		d, err := ParseBigDecimal(c[0])
		if err != nil || d.String() != c[1] {
			t.Errorf("%s: got %v %v, Java %s", c[0], d, err, c[1])
		}
	}
	if _, err := ParseBigDecimal("1e"); err == nil {
		t.Error("expected an error")
	}
}

func TestJavaSemantics(t *testing.T) {
	if Equals(0.0, math.Copysign(0, -1)) || !Equals(math.NaN(), math.NaN()) || Equals(int32(1), int64(1)) || Equals(1.0, int32(1)) {
		t.Error("Double/Integer equals")
	}
	if c, _ := Compare(math.Copysign(0, -1), 0.0); c != -1 {
		t.Error("-0.0 < 0.0")
	}
	if c, _ := Compare("\uffff", "\U0001F600"); c != 1 {
		t.Error("UTF-16 order")
	}
	if _, err := Compare(int32(1), int64(1)); err == nil {
		t.Error("int32 vs int64 must not be comparable")
	}
	if c, _ := Compare(BigDecimal{big.NewInt(10), 1}, BigDecimal{big.NewInt(1), 0}); c != 0 {
		t.Error("BigDecimal compareTo ignores scale")
	}
	if Equals(BigDecimal{big.NewInt(10), 1}, BigDecimal{big.NewInt(1), 0}) {
		t.Error("BigDecimal equals respects scale")
	}
	if c := CompareUTF16("\xed\xa0\xbd", "\uffff"); c != -1 {
		t.Error("WTF-8 lone surrogate sorts below U+FFFF")
	}
}
