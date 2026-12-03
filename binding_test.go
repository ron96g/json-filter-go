// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonfilter

import (
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"strings"
	"testing"
)

// The binding tests cover the Go API surface that has no language-agnostic counterpart (conversion of Go values,
// accessors, error helpers). Behavior is verified by the conformance suite (scripts/go-conformance.sh).

func TestBindingNormalizeGoValues(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{1, `1`}, {math.MaxInt32 + 1, `2147483648`}, {int8(1), `1`}, {int16(1), `1`}, {uint8(1), `1`}, {uint16(1), `1`},
		{uint32(1), `1`}, {uint(1), `1`}, {uint64(1), `1`}, {uint64(math.MaxUint64), `18446744073709551615`},
		{json.Number("1"), `1`}, {json.Number("3000000000"), `3000000000`}, {json.Number("99999999999999999999"), `99999999999999999999`},
		{json.Number("1.5"), `1.5`}, {[]string{"a", "b"}, `["a","b"]`}, {[2]int{1, 2}, `[1,2]`}, {[]any{1, "x"}, `[1,"x"]`},
		{float32(1), `1`}, {big.NewInt(5), `5`}, {nil, `null`},
	}
	for _, c := range cases {
		op, err := NewComparison(Eq, "$.a", c.in)
		if err != nil {
			t.Fatalf("%v: %v", c.in, err)
		}
		if got := op.String(); got != `{"eq":{"field":"$.a","value":`+c.want+`}}` {
			t.Errorf("%T %v: %s", c.in, c.in, got)
		}
	}
	for _, bad := range []any{map[string]any{}, struct{}{}, json.Number("x"), []any{struct{}{}}, []struct{}{{}}} {
		if _, err := NewComparison(Eq, "$.a", bad); err == nil {
			t.Errorf("%T: expected an error", bad)
		}
	}
}

func TestBindingConstructors(t *testing.T) {
	if _, err := NewComparison(And, "$.a", 1); err == nil {
		t.Error("and is not a comparison")
	}
	if _, err := NewLogic(Eq); err == nil {
		t.Error("eq is not a logic operator")
	}
	c, _ := NewComparison(Ct, "$.a", "x")
	if p, ok := c.Path(); !ok || p != "$.a" || c.Expected() != "x" || c.Kind() != Ct {
		t.Errorf("accessors: %v %v %v", p, ok, c.Expected())
	}
	n, _ := NewComparisonWithoutPath(Eq, 1)
	if _, ok := n.Path(); ok {
		t.Error("expected null path")
	}
	l, _ := NewLogic(Or, c)
	if l.Kind() != Or || len(l.Operators()) != 1 || l.String() != `{"or":[{"ct":{"field":"$.a","value":"x"}}]}` {
		t.Errorf("logic accessors: %s", l)
	}
	if Kind(0).String() != "" || !Ct.IsComparison() || Ct.IsLogic() || Ct.Description() != "contains" {
		t.Error("kind helpers")
	}
}

func TestBindingErrors(t *testing.T) {
	_, err := Parse([]byte(`{"eq":{"field":"$.a"}}`))
	var pe *ParseError
	if !errors.As(err, &pe) || pe.Node() != `{"eq":{"field":"$.a"}}` || errors.Unwrap(pe) != nil {
		t.Fatalf("parse error: %v", err)
	}
	if !strings.HasPrefix(pe.Error(), "An error occurred during the parsing of the JSON-filter.\nError: Mandatory field \"value\" not set\nNode:\n{\n  \"eq\" : {") {
		t.Errorf("message: %q", pe.Error())
	}
	_, err = Parse([]byte(`{`))
	if !errors.As(err, &pe) || pe.Node() != "" || errors.Unwrap(pe) == nil || pe.Code != CodeSyntax {
		t.Fatalf("syntax error: %v", err)
	}
	op, _ := Parse([]byte(`{"eq":{"field":"$.a","value":1}}`))
	r := op.Evaluate(`{}`)
	if r.Err == nil || !errors.Is(r.Err, errors.Unwrap(r.Err)) || r.Err.Code != CodePathNotFound {
		t.Errorf("evaluation error: %+v", r.Err)
	}
}

func TestBindingIsValidFilterOperator(t *testing.T) {
	ok := map[string]any{"and": []any{map[string]any{"eq": map[string]any{"field": "$.a", "value": 1}}}}
	if r := IsValidFilterOperator(ok); !r.Valid {
		t.Errorf("valid filter rejected: %+v", r)
	}
	bad := map[string]any{"eq": map[string]any{"field": "$.a", "value": float32(1)}}
	if r := IsValidFilterOperator(bad); r.Valid || r.Code != CodeInvalidValueType || !strings.Contains(r.ValidationError, "POJO") {
		t.Errorf("float32 value: %+v", r)
	}
	if r := IsValidFilterOperator(map[string]any{"eq": struct{}{}}); r.Valid || r.Code != CodeInvalidValueType {
		t.Errorf("unsupported Go value: %+v", r)
	}
	if r := IsValidFilterOperator(map[string]any{"in": map[string]any{"field": "$.a", "value": []any{[]byte("x")}}}); r.Valid || r.Code != CodeInvalidArrayItem {
		t.Errorf("binary item: %+v", r)
	}
	if r := IsValidFilterOperator(map[string]any{"or": []any{map[string]any{"x": []any{struct{}{}}}}}); r.Valid {
		t.Errorf("nested unsupported value: %+v", r)
	}
	if r := IsValidFilterOperator(map[string]any{"or": []any{map[string]any{"x": map[string]any{"y": struct{}{}}}}}); r.Valid {
		t.Errorf("nested unsupported map value: %+v", r)
	}
	if r := IsValidFilter([]byte("{")); r.Valid || r.Code != CodeSyntax {
		t.Errorf("json syntax: %+v", r)
	}
	if r := IsValidFilterYAML([]byte("eq: [")); r.Valid || r.Code != CodeSyntax {
		t.Errorf("yaml syntax: %+v", r)
	}
}
