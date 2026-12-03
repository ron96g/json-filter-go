// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Package jsonfilter evaluates JSON payloads against filters made of comparison and logic operators.
//
// It is a port of telekom/JSON-Filter (Java) and behaves identically; the behavior is specified in spec/SPEC.md and
// verified by the language-agnostic conformance suite in conformance/.
package jsonfilter

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strings"

	"github.com/ron96g/json-filter-go/internal/javaregex"
	"github.com/ron96g/json-filter-go/internal/jsonenc"
	"github.com/ron96g/json-filter-go/internal/jsonpath"
	"github.com/ron96g/json-filter-go/internal/jsonsmart"
	"github.com/ron96g/json-filter-go/internal/value"
)

// Operator is a node of a filter: a comparison or a logic operator.
type Operator interface {
	// Kind returns the operator kind.
	Kind() Kind
	// Validate validates the operator (tree).
	Validate() ValidationResult
	// Evaluate evaluates a JSON payload against the operator (tree).
	Evaluate(json string) EvaluationResult
	// String returns the serialized operator (see Serialize).
	String() string

	evaluate(doc *document) EvaluationResult
	serialize(b *strings.Builder) bool
}

// ValidationResult describes the result of a validation.
type ValidationResult struct {
	Valid           bool
	ValidationError string
	// Operator is the operator whose validation failed (0 if valid).
	Operator Kind
	// Code classifies the failure.
	Code ErrorCode
	// Err is the underlying error, if any (for IsValidFilter*: the *ParseError).
	Err error
}

func valid() ValidationResult { return ValidationResult{Valid: true} }

func invalid(msg string, kind Kind, code ErrorCode) ValidationResult {
	return ValidationResult{ValidationError: msg, Operator: kind, Code: code}
}

// ------------------------------------------------------------------------------------------------ comparison

// Comparison compares the value(s) found at a JSON path with an expected value.
type Comparison struct {
	kind  Kind
	path  *string
	value any
}

// NewComparison creates a comparison operator like ComparisonOperator.instantiate. The value is converted to the
// Java-equivalent type (Go int → Integer if it fits 32 bits, else Long; float64 → Double; slices → List; ...).
// "in" and "nin" require a slice value (or nil). The operator is not validated; call Validate.
func NewComparison(kind Kind, path string, expected any) (*Comparison, error) {
	return newComparison(kind, &path, expected)
}

// NewComparisonWithoutPath creates a comparison operator whose path is null (Java: instantiate with a null path).
func NewComparisonWithoutPath(kind Kind, expected any) (*Comparison, error) {
	return newComparison(kind, nil, expected)
}

func newComparison(kind Kind, path *string, expected any) (*Comparison, error) {
	if !kind.IsComparison() {
		return nil, fmt.Errorf("jsonfilter: %v is not a comparison operator", kind)
	}
	v, err := normalize(expected)
	if err != nil {
		return nil, err
	}
	// (List<?>) value: null passes the cast, everything else but a list fails.
	if _, isList := v.([]any); (kind == In || kind == Nin) && !isList && v != nil {
		return nil, &ParseError{Code: CodeRuntimeType,
			Detail: fmt.Sprintf("class %s cannot be cast to class java.util.List", value.JavaClass(v))}
	}
	return &Comparison{kind: kind, path: path, value: v}, nil
}

// normalize converts Go values into the value model.
func normalize(v any) (any, error) {
	switch x := v.(type) {
	case nil, string, bool, int32, int64, float32, float64, *big.Int, value.BigDecimal:
		return x, nil
	case int:
		if x >= math.MinInt32 && x <= math.MaxInt32 {
			return int32(x), nil
		}
		return int64(x), nil
	case int8:
		return int32(x), nil
	case int16:
		return int32(x), nil
	case uint8:
		return int32(x), nil
	case uint16:
		return int32(x), nil
	case uint32:
		return int64(x), nil
	case uint:
		return normalize(new(big.Int).SetUint64(uint64(x)))
	case uint64:
		if x <= math.MaxInt64 {
			return int64(x), nil
		}
		return new(big.Int).SetUint64(x), nil
	case json.Number:
		return jsonNumber(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			n, err := normalize(e)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		out := make([]any, rv.Len())
		for i := range out {
			n, err := normalize(rv.Index(i).Interface())
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	}
	return nil, fmt.Errorf("jsonfilter: unsupported value type %T", v)
}

func jsonNumber(n json.Number) (any, error) {
	if strings.ContainsAny(string(n), ".eE") {
		f, err := n.Float64()
		return f, err
	}
	if i, ok := new(big.Int).SetString(string(n), 10); ok {
		switch {
		case i.IsInt64() && i.Int64() >= math.MinInt32 && i.Int64() <= math.MaxInt32:
			return int32(i.Int64()), nil
		case i.IsInt64():
			return i.Int64(), nil
		}
		return i, nil
	}
	return nil, fmt.Errorf("jsonfilter: invalid number %q", n)
}

// Kind returns the operator kind.
func (c *Comparison) Kind() Kind { return c.kind }

// Path returns the JSON path and false if it is null.
func (c *Comparison) Path() (string, bool) {
	if c.path == nil {
		return "", false
	}
	return *c.path, true
}

// Expected returns the expected value (value model: int32, int64, *big.Int, float64, string, bool, []any or nil).
func (c *Comparison) Expected() any { return c.value }

// Validate validates the JSON path and, for rx, the regular expression.
func (c *Comparison) Validate() ValidationResult {
	if c.path == nil {
		return invalid("java.lang.NullPointerException", c.kind, CodeInvalidPath)
	}
	if _, err := jsonpath.Compile(*c.path); err != nil {
		return invalid(err.Error(), c.kind, CodeInvalidPath)
	}
	if c.kind == Rx {
		pattern, ok := c.value.(string)
		switch {
		case c.value == nil:
			// The reference throws a NullPointerException here instead of returning a result.
			return invalid("expected value is null", c.kind, CodeNullExpectedValue)
		case !ok:
			// The reference throws a ClassCastException here instead of returning a result.
			return invalid(fmt.Sprintf("class %s cannot be cast to class java.lang.String", value.JavaClass(c.value)), c.kind, CodeRuntimeType)
		}
		if _, err := javaregex.Compile(pattern, 0); err != nil {
			return invalid(err.Error(), c.kind, CodeInvalidRegex)
		}
	}
	return valid()
}

// Evaluate evaluates a JSON payload.
func (c *Comparison) Evaluate(json string) EvaluationResult {
	return c.evaluate(parseDocument(json))
}

// String returns the serialized operator.
func (c *Comparison) String() string { return Serialize(c) }

func (c *Comparison) evaluate(d *document) EvaluationResult {
	match, err := c.compare(d)
	switch {
	case err != nil:
		return withException(c, err)
	case match:
		return validResult(c)
	}
	return withError(c, causes[c.kind])
}

var causes = map[Kind]string{
	Eq:  "Actual value did not equal expected value.",
	Ne:  "Actual value was equal to unexpected value.",
	Rx:  "Actual value did not match regex.",
	Lt:  "Actual value was not less than expected value",
	Le:  "Actual value was not less or equal than expected value.",
	Gt:  "Actual value was not greater than expected value.",
	Ge:  "Actual value was not greater or equal to expected value.",
	In:  "Actual value was not in expected values.",
	Nin: "Actual value was in expected values.",
	Ct:  "Actual value did not contain expected value.",
	Nct: "Actual value did contain expected value.",
}

// compare mirrors the compare methods of the reference operators, including the order in which values are resolved.
func (c *Comparison) compare(d *document) (bool, error) {
	switch c.kind {
	case Eq, Ne:
		actual, err := c.single(d)
		if err != nil {
			return false, err
		}
		return value.Equals(actual, c.value) == (c.kind == Eq), nil
	case Lt, Le, Gt, Ge:
		actual, err := c.single(d)
		if err != nil {
			return false, err
		}
		if c.value == nil {
			return false, errNullExpected
		}
		cmp, err := value.Compare(actual, c.value)
		if err != nil {
			return false, err
		}
		switch c.kind {
		case Lt:
			return cmp < 0, nil
		case Le:
			return cmp <= 0, nil
		case Gt:
			return cmp > 0, nil
		}
		return cmp >= 0, nil
	case In, Nin:
		// expectedValue.stream() is evaluated before the actual value is resolved.
		if c.value == nil {
			return false, errNullExpected
		}
		actual, err := c.single(d)
		if err != nil {
			return false, err
		}
		found := false
		for _, e := range c.value.([]any) {
			if value.Equals(actual, e) {
				found = true
				break
			}
		}
		return found == (c.kind == In), nil
	case Ct, Nct:
		actuals, err := c.values(d)
		if err != nil {
			return false, err
		}
		if c.value == nil {
			return false, errNullExpected
		}
		found := false
		for _, a := range actuals {
			if value.Equals(c.value, a) {
				found = true
				break
			}
		}
		return found == (c.kind == Ct), nil
	}
	// rx: Pattern.matches((String) expected, (CharSequence) actual)
	pattern, isString := c.value.(string)
	if !isString && c.value != nil {
		return false, &value.TypeMismatchError{Actual: "", Expected: c.value}
	}
	actual, err := c.single(d)
	if err != nil {
		return false, err
	}
	s, ok := actual.(string)
	if !ok {
		return false, &value.TypeMismatchError{Actual: "", Expected: actual}
	}
	if c.value == nil {
		return false, errNullExpected
	}
	re, err := javaregex.Compile(pattern, 0)
	if err != nil {
		return false, err
	}
	return re.Matches(s), nil
}

func (c *Comparison) single(d *document) (any, error) {
	vs, err := c.values(d)
	if err != nil {
		return nil, err
	}
	if len(vs) != 1 {
		return nil, &NoSingleValueError{Path: *c.path, Count: len(vs)} // values() fails for a null path
	}
	return vs[0], nil
}

// values resolves the actual values: a comparable result, or the comparable elements of an array result flattened
// by one level.
func (c *Comparison) values(d *document) ([]any, error) {
	if d.err != nil {
		return nil, d.err
	}
	if c.path == nil || *c.path == "" {
		return nil, &jsonpath.JavaError{Class: jsonpath.ClassIllegalArgumentException, Message: "path can not be null or empty"}
	}
	p, err := jsonpath.Compile(*c.path)
	if err != nil {
		return nil, err
	}
	res, err := p.Read(d.root)
	if err != nil {
		return nil, err
	}
	if value.IsComparable(res) {
		return []any{res}, nil
	}
	arr, ok := res.([]any)
	if !ok {
		return nil, nil
	}
	var out []any
	for _, e := range arr {
		if inner, ok := e.([]any); ok {
			for _, x := range inner {
				if value.IsComparable(x) {
					out = append(out, x)
				}
			}
		} else if value.IsComparable(e) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (c *Comparison) serialize(b *strings.Builder) bool {
	b.WriteString(`{"` + c.kind.String() + `":{"field":`)
	if c.path == nil {
		b.WriteString("null")
	} else {
		b.WriteString(jsonenc.Compact(*c.path))
	}
	b.WriteString(`,"value":` + jsonenc.Compact(c.value) + `}}`)
	return true
}

// ------------------------------------------------------------------------------------------------ logic

// Logic combines operators with "and" or "or".
type Logic struct {
	kind      Kind
	operators []Operator
}

// NewLogic creates a logic operator like LogicOperator.instantiate.
func NewLogic(kind Kind, operators ...Operator) (*Logic, error) {
	if !kind.IsLogic() {
		return nil, fmt.Errorf("jsonfilter: %v is not a logic operator", kind)
	}
	return &Logic{kind: kind, operators: operators}, nil
}

// Kind returns the operator kind.
func (l *Logic) Kind() Kind { return l.kind }

// Operators returns the child operators.
func (l *Logic) Operators() []Operator { return l.operators }

// Validate is valid if all children are valid (stopping at the first invalid child). Results of a child that the
// reference reports by throwing (RUNTIME_TYPE_ERROR, NULL_EXPECTED_VALUE) are passed on unchanged, like the
// exception propagates in the reference.
func (l *Logic) Validate() ValidationResult {
	for _, op := range l.operators {
		if r := op.Validate(); !r.Valid {
			if r.Code == CodeRuntimeType || r.Code == CodeNullExpectedValue {
				return r
			}
			return invalid("One or more children are not valid", l.kind, CodeChildrenInvalid)
		}
	}
	return valid()
}

// Evaluate evaluates a JSON payload; all children are evaluated.
func (l *Logic) Evaluate(json string) EvaluationResult {
	return l.evaluate(parseDocument(json))
}

// String returns the serialized operator.
func (l *Logic) String() string { return Serialize(l) }

func (l *Logic) evaluate(d *document) EvaluationResult {
	results := make([]EvaluationResult, len(l.operators))
	matches := 0
	for i, op := range l.operators {
		results[i] = op.evaluate(d)
		if results[i].Match {
			matches++
		}
	}
	if l.kind == And && matches == len(results) || l.kind == Or && matches > 0 {
		return EvaluationResult{OperatorName: l.kind.Description(), Match: true, Operator: l, ChildOperators: []EvaluationResult{}}
	}
	cause := "Not all child-operators matched."
	if l.kind == Or {
		cause = "No child-operator matched."
	}
	return EvaluationResult{OperatorName: l.kind.Description(), CauseDescription: cause, ChildOperators: results}
}

// serialize writes nothing for a logic operator without children (reference behavior).
func (l *Logic) serialize(b *strings.Builder) bool {
	if len(l.operators) == 0 {
		return false
	}
	b.WriteString(`{"` + l.kind.String() + `":[`)
	first := true
	for _, op := range l.operators {
		var child strings.Builder
		if op.serialize(&child) {
			if !first {
				b.WriteByte(',')
			}
			b.WriteString(child.String())
			first = false
		}
	}
	b.WriteString("]}")
	return true
}

// Serialize returns the JSON form of an operator ({"eq":{"field":...,"value":...}}, {"and":[...]}). A logic
// operator without children serializes to nothing (an empty string), as in the reference implementation.
func Serialize(op Operator) string {
	var b strings.Builder
	op.serialize(&b)
	return b.String()
}

// ------------------------------------------------------------------------------------------------ evaluation

// EvaluationResult describes if and why a payload matched.
type EvaluationResult struct {
	OperatorName     string
	Match            bool
	CauseDescription string
	// Operator is the evaluated operator; nil for logic operators that did not match.
	Operator Operator
	// ChildOperators holds the results of all children of a logic operator that did not match.
	ChildOperators []EvaluationResult
	// Err is set if the evaluation failed with an error; CauseDescription then contains its text.
	Err *EvaluationError
}

const exceptionPrefix = "An exception occurred during the evaluation: \n"

func validResult(op Operator) EvaluationResult {
	return EvaluationResult{OperatorName: op.Kind().Description(), Match: true, Operator: op, ChildOperators: []EvaluationResult{}}
}

func withError(op Operator, cause string) EvaluationResult {
	return EvaluationResult{OperatorName: op.Kind().Description(), CauseDescription: cause, Operator: op, ChildOperators: []EvaluationResult{}}
}

func withException(op Operator, err error) EvaluationResult {
	r := withError(op, exceptionPrefix+err.Error())
	r.Err = &EvaluationError{Code: classify(err), Err: err}
	return r
}

// document is a parsed payload, or the error that reading it raised (JsonPath.read(String, ...)).
type document struct {
	root any
	err  error
}

func parseDocument(json string) *document {
	if json == "" {
		return &document{err: &jsonpath.JavaError{Class: jsonpath.ClassIllegalArgumentException, Message: "json string can not be null or empty"}}
	}
	root, err := jsonsmart.Parse(json)
	if err != nil {
		var pe *jsonsmart.ParseError
		if asParseError(err, &pe) {
			return &document{err: &jsonpath.InvalidJsonError{Message: "net.minidev.json.parser.ParseException: " + err.Error()}}
		}
		return &document{err: err}
	}
	if root == nil {
		return &document{err: &jsonpath.JavaError{Class: jsonpath.ClassIllegalArgumentException, Message: "json can not be null"}}
	}
	return &document{root: root}
}

func asParseError(err error, target **jsonsmart.ParseError) bool {
	pe, ok := err.(*jsonsmart.ParseError)
	if ok {
		*target = pe
	}
	return ok
}
