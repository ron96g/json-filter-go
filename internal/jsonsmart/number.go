// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonsmart

import (
	"errors"
	"math"
	"math/big"
	"strconv"

	"github.com/ron96g/json-filter-go/internal/value"
)

// Number tokens (xs) consist of an optional '-', ASCII digits, '.', 'E'/'e' and '+'/'-' after the exponent mark,
// possibly followed by characters <= ' ' that skipSpace passed over but extractStringTrim did not trim (it only
// trims Character.isWhitespace). The helpers below reproduce the Java conversions for exactly this alphabet.

// parseNumber is JSONParserBase.parseNumber with USE_INTEGER_STORAGE and ACCEPT_LEADING_ZERO. Like Java it
// accumulates the negated value digit by digit without validating the characters, so trailing control characters
// take part in the arithmetic.
func (p *parser) parseNumber(s []uint16) (any, error) {
	i, l, maxLen, neg := 0, len(s), 19, false
	if s[0] == '-' {
		i, maxLen, neg = 1, 20, true
	}
	mustCheck := false
	switch {
	case l < maxLen:
		maxLen = l
	case l > maxLen:
		return javaBigInteger(s)
	default:
		maxLen, mustCheck = l-1, true
	}
	var r int64
	for ; i < maxLen; i++ {
		r = r*10 + ('0' - int64(s[i]))
	}
	if mustCheck {
		var isBig bool
		switch {
		case r > -922337203685477580:
			isBig = false
		case r < -922337203685477580:
			isBig = true
		case neg:
			isBig = s[i] > '8'
		default:
			isBig = s[i] > '7'
		}
		if isBig {
			return javaBigInteger(s)
		}
		r = r*10 + ('0' - int64(s[i]))
	}
	if neg {
		if r >= math.MinInt32 {
			return int32(r), nil // Java (int) cast: keeps the low 32 bits
		}
		return r, nil
	}
	r = -r
	if r <= math.MaxInt32 {
		return int32(r), nil
	}
	return r, nil
}

// javaBigInteger is new BigInteger(s, 10). Java parses the digits after the leading zeros in groups of 9 (the first
// group takes the remainder) with Integer.parseInt and reports the first invalid group.
func javaBigInteger(s []uint16) (any, error) {
	neg := s[0] == '-'
	cursor := 0
	if neg {
		cursor = 1
	}
	for cursor < len(s) && s[cursor] == '0' {
		cursor++
	}
	digits := s[cursor:]
	group := len(digits) % 9
	if group == 0 {
		group = 9
	}
	for i := 0; i < len(digits); i, group = i+group, 9 {
		if g := digits[i : i+group]; !allDigits(g) {
			return nil, &NumberFormatError{Input: str(g)}
		}
	}
	b, _ := new(big.Int).SetString("0"+str(digits), 10)
	if neg {
		b.Neg(b)
	}
	return b, nil
}

// extractFloat is JSONParserBase.extractFloat with USE_HI_PRECISION_FLOAT and BIG_DIGIT_UNRESTRICTED: tokens longer
// than 18 characters become a BigDecimal, shorter ones a Double.
func (p *parser) extractFloat() (any, error) {
	if len(p.xs) > 18 {
		if d, ok := javaBigDecimal(p.xs); ok {
			return d, nil
		}
	} else if f, ok := javaParseDouble(p.xs); ok {
		return f, nil
	}
	return nil, newError(p.pos, ErrorUnexpectedToken, str(p.xs))
}

// javaParseDouble is Double.parseDouble: the input is trimmed of characters <= ' ', overflow yields an infinity.
func javaParseDouble(s []uint16) (float64, bool) {
	for len(s) > 0 && s[len(s)-1] <= ' ' {
		s = s[:len(s)-1]
	}
	f, err := strconv.ParseFloat(str(s), 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0, false
	}
	return f, true
}

// javaBigDecimal is new BigDecimal(s): a significand with at least one digit and at most one '.', an optional
// exponent of at most 10 significant digits, and a resulting scale that fits an int.
func javaBigDecimal(s []uint16) (value.BigDecimal, bool) {
	neg := s[0] == '-'
	if neg {
		s = s[1:]
	}
	var digits []uint16
	var scale, exp int64
	dot := false
loop:
	for i, c := range s {
		switch {
		case c >= '0' && c <= '9':
			digits = append(digits, c)
			if dot {
				scale++
			}
		case c == '.' && !dot:
			dot = true
		case c == 'e' || c == 'E':
			var ok bool
			if exp, ok = parseExp(s[i+1:]); !ok {
				return value.BigDecimal{}, false
			}
			break loop
		default:
			return value.BigDecimal{}, false
		}
	}
	if len(digits) == 0 {
		return value.BigDecimal{}, false
	}
	scale -= exp
	if scale < math.MinInt32 || scale > math.MaxInt32 {
		return value.BigDecimal{}, false
	}
	unscaled, _ := new(big.Int).SetString(str(digits), 10)
	if neg {
		unscaled.Neg(unscaled)
	}
	return value.BigDecimal{Unscaled: unscaled, Scale: int32(scale)}, true
}

// parseExp is BigDecimal.parseExp.
func parseExp(e []uint16) (int64, bool) {
	neg := len(e) > 0 && e[0] == '-'
	if len(e) > 0 && (neg || e[0] == '+') {
		e = e[1:]
	}
	for len(e) > 10 && e[0] == '0' {
		e = e[1:]
	}
	if len(e) == 0 || len(e) > 10 || !allDigits(e) {
		return 0, false
	}
	var exp int64
	for _, c := range e {
		exp = exp*10 + int64(c-'0')
	}
	if neg {
		exp = -exp
	}
	return exp, true
}

func allDigits(s []uint16) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
