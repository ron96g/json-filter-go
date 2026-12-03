// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonsmart

import (
	"fmt"
	"strconv"
	"unicode/utf16"
)

// Error types of net.minidev.json.parser.ParseException.
const (
	ErrorUnexpectedChar = iota
	ErrorUnexpectedToken
	ErrorUnexpectedException
	ErrorUnexpectedEOF
	ErrorUnexpectedUnicode
	ErrorUnexpectedDuplicateKey
	ErrorUnexpectedLeading0
	ErrorUnexpectedJSONDepth
)

// ParseError mirrors net.minidev.json.parser.ParseException.
type ParseError struct {
	// Position is the index (in UTF-16 code units, like a Java string index) where the error occurred.
	Position int
	// ErrorType is one of the Error* constants.
	ErrorType int
	// Unexpected is the offending object: a rune for a java.lang.Character (a UTF-16 code unit, possibly a
	// surrogate), a string, or nil.
	Unexpected any
}

func newError(position, errorType int, unexpected any) *ParseError {
	return &ParseError{Position: position, ErrorType: errorType, Unexpected: unexpected}
}

// Error returns exactly what ParseException.getMessage() returns in Java.
func (e *ParseError) Error() string {
	var u string
	switch v := e.Unexpected.(type) {
	case nil:
		u = "null"
	case rune:
		u = string(v)
		if utf16.IsSurrogate(v) {
			u = str([]uint16{uint16(v)})
		}
	default:
		u = fmt.Sprint(v)
	}
	pos := strconv.Itoa(e.Position)
	switch e.ErrorType {
	case ErrorUnexpectedChar:
		return "Unexpected character (" + u + ") at position " + pos + "."
	case ErrorUnexpectedToken:
		return "Unexpected token " + u + " at position " + pos + "."
	case ErrorUnexpectedException:
		return "Unexpected exception " + u + " occur at position " + pos + "."
	case ErrorUnexpectedEOF:
		return "Unexpected End Of File position " + pos + ": " + u
	case ErrorUnexpectedUnicode:
		return "Unexpected unicode escape sequence " + u + " at position " + pos + "."
	case ErrorUnexpectedDuplicateKey:
		return "Unexpected duplicate key:" + u + " at position " + pos + "."
	case ErrorUnexpectedLeading0:
		return "Unexpected leading 0 in digit for token:" + u + " at position " + pos + "."
	case ErrorUnexpectedJSONDepth:
		return "Malicious payload, having non natural depths, parsing stoped on " + u + " at position " + pos + "."
	}
	return "Unkown error at position " + pos + "."
}

// NumberFormatError mirrors the java.lang.NumberFormatException that escapes JSONParser.parse (it is not wrapped in
// a ParseException) when an integer token too long for a long is followed by control characters before a stop
// character, e.g. "[11111111111111111111\u0001]": json-smart then calls new BigInteger(token, 10), which rejects the
// 9-digit group containing the control character.
type NumberFormatError struct {
	// Input is the rejected digit group.
	Input string
}

// Error returns exactly what NumberFormatException.getMessage() returns in Java.
func (e *NumberFormatError) Error() string {
	return `For input string: "` + e.Input + `"`
}
