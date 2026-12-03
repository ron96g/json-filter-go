// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonfilter

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/ron96g/json-filter-go/internal/filterdoc"
	"github.com/ron96g/json-filter-go/internal/value"
)

// DefaultMaxComplexity is the default maximum number of operators in a filter.
const DefaultMaxComplexity = 42

// Option configures parsing.
type Option func(*options)

type options struct {
	maxComplexity int
}

// WithMaxComplexity sets the maximum number of operators (logic and comparison) of a filter.
func WithMaxComplexity(n int) Option {
	return func(o *options) { o.maxComplexity = n }
}

// Parse parses a filter from a JSON document. A JSON null document yields a nil operator and a nil error.
// Content after the first JSON value is ignored.
func Parse(data []byte, opts ...Option) (Operator, error) {
	doc, err := filterdoc.ParseJSON(data)
	if err != nil {
		return nil, syntaxError(err)
	}
	return build(doc, opts)
}

// ParseYAML parses a filter from a YAML document (YAML 1.1 scalar rules, like the reference implementation).
func ParseYAML(data []byte, opts ...Option) (Operator, error) {
	doc, err := filterdoc.ParseYAML(data)
	if err != nil {
		return nil, syntaxError(err)
	}
	return build(doc, opts)
}

func build(doc any, opts []Option) (Operator, error) {
	o := options{maxComplexity: DefaultMaxComplexity}
	for _, opt := range opts {
		opt(&o)
	}
	if doc == nil {
		return nil, nil
	}
	p := &deserializer{max: o.maxComplexity}
	op, complexity, err := p.parse(doc, 0)
	if err != nil {
		return nil, err
	}
	if complexity > p.max {
		return nil, p.complexityError(doc)
	}
	return op, nil
}

type deserializer struct {
	max int
}

func (p *deserializer) complexityError(node any) error {
	return nodeError(CodeComplexityExceeded, fmt.Sprintf("Complexity of the filter exceeds the allowed complexity of %d", p.max), node)
}

// parse mirrors OperatorDeserializer.parseOperator.
func (p *deserializer) parse(n any, complexity int) (Operator, int, error) {
	if complexity > p.max {
		return nil, 0, p.complexityError(n)
	}
	obj, ok := n.(*value.Object)
	if !ok || obj.Len() == 0 {
		return nil, 0, nodeError(CodeNoOperator, "Could not find field name", n)
	}
	key := obj.Keys()[0]
	body, _ := obj.Get(key)
	kind, name, ok := ParseKind(key)
	switch {
	case ok && kind.IsComparison():
		op, err := p.comparison(n, kind, body)
		return op, complexity + 1, err
	case ok:
		var children []Operator
		for _, child := range containerValues(body) {
			op, c, err := p.parse(child, complexity)
			if err != nil {
				return nil, 0, err
			}
			children = append(children, op)
			complexity = c
		}
		return &Logic{kind: kind, operators: children}, complexity + 1, nil
	}
	return nil, 0, nodeError(CodeUnknownOperator, "Operator "+name+" is no valid operator", n)
}

// containerValues mirrors iterating a JsonNode: array elements, object values, nothing for scalars.
func containerValues(n any) []any {
	switch x := n.(type) {
	case []any:
		return x
	case *value.Object:
		out := make([]any, 0, x.Len())
		for _, k := range x.Keys() {
			v, _ := x.Get(k)
			out = append(out, v)
		}
		return out
	}
	return nil
}

func (p *deserializer) comparison(n any, kind Kind, body any) (Operator, error) {
	obj, _ := body.(*value.Object)
	if obj == nil || !obj.Has("field") {
		return nil, nodeError(CodeMissingField, `Mandatory field "field" not set`, n)
	}
	if !obj.Has("value") {
		return nil, nodeError(CodeMissingValue, `Mandatory field "value" not set`, n)
	}
	raw, _ := obj.Get("value")
	v, err := valueFromNode(raw)
	if err != nil {
		return nil, err
	}
	var path *string
	if f, _ := obj.Get("field"); f != nil {
		if s, ok := f.(string); ok {
			path = &s
		}
	}
	op, err := newComparison(kind, path, v)
	if err != nil {
		return nil, err
	}
	if vr := op.Validate(); !vr.Valid {
		if vr.Code == CodeRuntimeType {
			// The reference fails with an unchecked ClassCastException here.
			return nil, &ParseError{Code: CodeRuntimeType, Detail: vr.ValidationError}
		}
		return nil, &ParseError{Code: vr.Code, Message: "Operator of type " + kind.Description() + " was created, but is not valid",
			Operator: kind.Description(), Detail: vr.ValidationError, node: body, hasNode: true}
	}
	return op, nil
}

// valueFromNode mirrors OperatorDeserializer.getValueFromNode.
func valueFromNode(n any) (any, error) {
	switch x := n.(type) {
	case string, bool, int32, int64, *big.Int, float64:
		return x, nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			v, err := valueFromNode(e)
			if err != nil {
				return nil, nodeError(CodeInvalidArrayItem, "Invalid type in array", n)
			}
			out[i] = v
		}
		return out, nil
	}
	return nil, nodeError(CodeInvalidValueType, "Cannot use value of type "+nodeType(n), n)
}

func nodeType(n any) string {
	switch n.(type) {
	case nil:
		return "NULL"
	case *value.Object:
		return "OBJECT"
	case []byte:
		return "BINARY"
	}
	return "POJO"
}

// IsValidFilter checks whether a JSON filter document can be parsed (Validator.isValidFilterOperator).
func IsValidFilter(data []byte) ValidationResult {
	doc, err := filterdoc.ParseJSON(data)
	if err != nil {
		return parseValidation(syntaxError(err))
	}
	return isValidDocument(doc)
}

// IsValidFilterYAML checks whether a YAML filter document can be parsed.
func IsValidFilterYAML(data []byte) ValidationResult {
	doc, err := filterdoc.ParseYAML(data)
	if err != nil {
		return parseValidation(syntaxError(err))
	}
	return isValidDocument(doc)
}

// IsValidFilterOperator checks whether a filter given as a map can be parsed (Validator.isValidFilterOperator).
// Go maps are unordered; keys of nested maps are processed in sorted order. Use IsValidFilter when the order of keys
// matters (only the first key of an operator object is considered).
func IsValidFilterOperator(m map[string]any) ValidationResult {
	v, err := fromGo(m)
	if err != nil {
		return ValidationResult{ValidationError: err.Error(), Code: CodeInvalidValueType}
	}
	return isValidDocument(v)
}

func isValidDocument(doc any) ValidationResult {
	if _, err := build(doc, nil); err != nil {
		return parseValidation(err)
	}
	return valid()
}

func parseValidation(err error) ValidationResult {
	var pe *ParseError
	if errors.As(err, &pe) {
		return ValidationResult{ValidationError: pe.Error(), Code: pe.Code, Err: pe}
	}
	return ValidationResult{ValidationError: err.Error(), Code: CodeSyntax, Err: err}
}
