// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonfilter_test

import (
	"errors"
	"fmt"

	jsonfilter "github.com/ron96g/json-filter-go"
)

func Example() {
	filter, err := jsonfilter.ParseYAML([]byte(`
and:
  - eq:
      field: $.processing.state
      value: IN_PROGRESS
  - or:
      - ge:
          field: $.total.amount
          value: 100000
      - eq:
          field: $.notify.policy
          value: ALWAYS
`))
	if err != nil {
		panic(err)
	}

	result := filter.Evaluate(`{"processing": {"state": "IN_PROGRESS"}, "total": {"amount": 250}, "notify": {"policy": "NEVER"}}`)
	fmt.Println(result.Match, result.CauseDescription)
	for _, or := range result.ChildOperators[1].ChildOperators {
		fmt.Printf("  %s: %s\n", or.OperatorName, or.CauseDescription)
	}

	result = filter.Evaluate(`{"processing": {"state": "IN_PROGRESS"}, "total": {"amount": 100000}}`)
	fmt.Println(result.Match)
	// Output:
	// false Not all child-operators matched.
	//   greater or equal: Actual value was not greater or equal to expected value.
	//   equal: Actual value did not equal expected value.
	// true
}

func ExampleParse_typedValues() {
	// Values are typed like in Java: 1 (Integer) never equals 1.0 (Double).
	filter, _ := jsonfilter.Parse([]byte(`{"in": {"field": "$.v", "value": [1, "2"]}}`))
	for _, payload := range []string{`{"v": 1}`, `{"v": 1.0}`, `{"v": "2"}`, `{"v": 2}`} {
		fmt.Println(payload, filter.Evaluate(payload).Match)
	}
	// Output:
	// {"v": 1} true
	// {"v": 1.0} false
	// {"v": "2"} true
	// {"v": 2} false
}

func ExampleParse_error() {
	_, err := jsonfilter.Parse([]byte(`{"and": [{"eq": {"field": "$.a"}}]}`))
	var pe *jsonfilter.ParseError
	if errors.As(err, &pe) {
		fmt.Println(pe.Code, pe.Message, pe.Node())
	}
	// Output:
	// MISSING_VALUE Mandatory field "value" not set {"eq":{"field":"$.a"}}
}
