// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonfilter

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ron96g/json-filter-go/internal/javaregex"
	"github.com/ron96g/json-filter-go/internal/jsonenc"
	"github.com/ron96g/json-filter-go/internal/jsonpath"
	"github.com/ron96g/json-filter-go/internal/jsonsmart"
	"github.com/ron96g/json-filter-go/internal/value"
)

// ErrorCode classifies errors independently of their message (see spec/protocol.md).
type ErrorCode string

// Error codes.
const (
	CodeSyntax             ErrorCode = "SYNTAX_ERROR"
	CodeNoOperator         ErrorCode = "NO_OPERATOR"
	CodeUnknownOperator    ErrorCode = "UNKNOWN_OPERATOR"
	CodeMissingField       ErrorCode = "MISSING_FIELD"
	CodeMissingValue       ErrorCode = "MISSING_VALUE"
	CodeInvalidValueType   ErrorCode = "INVALID_VALUE_TYPE"
	CodeInvalidArrayItem   ErrorCode = "INVALID_ARRAY_ITEM"
	CodeInvalidPath        ErrorCode = "INVALID_PATH"
	CodeInvalidRegex       ErrorCode = "INVALID_REGEX"
	CodeComplexityExceeded ErrorCode = "COMPLEXITY_EXCEEDED"
	CodeRuntimeType        ErrorCode = "RUNTIME_TYPE_ERROR"
	CodeChildrenInvalid    ErrorCode = "CHILDREN_INVALID"
	CodeNoSingleValue      ErrorCode = "NO_SINGLE_VALUE"
	CodePathNotFound       ErrorCode = "PATH_NOT_FOUND"
	CodeInvalidPayload     ErrorCode = "INVALID_PAYLOAD"
	CodeTypeMismatch       ErrorCode = "TYPE_MISMATCH"
	CodeNullExpectedValue  ErrorCode = "NULL_EXPECTED_VALUE"
	CodeJSONPath           ErrorCode = "JSONPATH_ERROR"
)

// ParseError is returned when a filter document cannot be turned into an operator tree
// (the reference implementation's OperatorParsingException, plus syntax and type errors).
type ParseError struct {
	Code ErrorCode
	// Message is the message defined by JSON-Filter ("Mandatory field \"field\" not set", ...). For INVALID_PATH and
	// INVALID_REGEX it is "Operator of type <name> was created, but is not valid" and Detail holds the cause.
	Message string
	// Operator is the descriptive name of the operator whose validation failed (INVALID_PATH, INVALID_REGEX).
	Operator string
	// Detail is the text of the underlying error, if any.
	Detail string
	// Err is the underlying error, if any.
	Err error

	node    any
	hasNode bool
}

// Error returns the message in the format of the reference implementation.
func (e *ParseError) Error() string {
	if !e.hasNode {
		return e.Detail
	}
	msg := e.Message
	if e.Operator != "" {
		msg += ": " + e.Detail
	}
	return "An error occurred during the parsing of the JSON-filter.\nError: " + msg + "\nNode:\n" + jsonenc.Pretty(e.node)
}

// Unwrap returns the underlying error.
func (e *ParseError) Unwrap() error { return e.Err }

// Node returns the offending filter node as compact JSON (empty if the error has no node).
func (e *ParseError) Node() string {
	if !e.hasNode {
		return ""
	}
	return jsonenc.Compact(e.node)
}

// NodeValue returns the offending node in the internal value model and whether there is one (used by adapters).
func (e *ParseError) NodeValue() (any, bool) { return e.node, e.hasNode }

func nodeError(code ErrorCode, message string, node any) *ParseError {
	return &ParseError{Code: code, Message: message, node: node, hasNode: true}
}

// EvaluationError is the cause of an evaluation result that failed with an exception.
type EvaluationError struct {
	Code ErrorCode
	Err  error
}

func (e *EvaluationError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying error.
func (e *EvaluationError) Unwrap() error { return e.Err }

// NoSingleValueError is raised when an operator requires exactly one actual value.
type NoSingleValueError struct {
	Path  string
	Count int
}

func (e *NoSingleValueError) Error() string {
	return fmt.Sprintf("The evaluation of \"%s\" did not return a single value. Expected 1 value, got %d.", e.Path, e.Count)
}

// errNullExpected mirrors the NullPointerException of the reference for operators without expected value.
var errNullExpected = errors.New("expected value is null")

// classify maps an error raised while evaluating a comparison to its code.
func classify(err error) ErrorCode {
	var (
		nsv  *NoSingleValueError
		tm   *value.TypeMismatchError
		pnf  *jsonpath.PathNotFoundError
		ip   *jsonpath.InvalidPathError
		ij   *jsonpath.InvalidJsonError
		jerr *jsonpath.JavaError
		sx   *javaregex.SyntaxError
		pe   *jsonsmart.ParseError
		nfe  *jsonsmart.NumberFormatError
	)
	switch {
	case errors.As(err, &nsv):
		return CodeNoSingleValue
	case errors.As(err, &tm):
		return CodeTypeMismatch
	case errors.Is(err, errNullExpected):
		return CodeNullExpectedValue
	case errors.As(err, &pnf):
		return CodePathNotFound
	case errors.As(err, &ip):
		return CodeInvalidPath
	case errors.As(err, &ij), errors.As(err, &pe), errors.As(err, &nfe):
		return CodeInvalidPayload
	case errors.As(err, &sx):
		return CodeInvalidRegex
	case errors.As(err, &jerr) && jerr.Class == jsonpath.ClassIllegalArgumentException:
		if strings.HasPrefix(jerr.Message, "path") {
			return CodeInvalidPath
		}
		return CodeInvalidPayload
	default: // other JsonPath errors (JsonPathException, JDK exceptions raised by path functions)
		return CodeJSONPath
	}
}

func syntaxError(err error) *ParseError {
	return &ParseError{Code: CodeSyntax, Detail: err.Error(), Err: err}
}
