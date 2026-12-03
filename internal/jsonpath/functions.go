// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import (
	"fmt"
	"math"
	"strings"

	"github.com/ron96g/json-filter-go/internal/jsonsmart"
	"github.com/ron96g/json-filter-go/internal/value"
)

// parameter mirrors com.jayway.jsonpath.internal.function.Parameter.
type parameter struct {
	typ         paramType
	path        *Path
	json        string
	lateBinding lateBinding
	evaluated   bool
}

type lateBinding interface {
	get() any
}

// pathLateBinding mirrors PathLateBindingValue: the path is evaluated against the root document when created.
type pathLateBinding struct {
	path       *Path
	conf       config
	docVersion int
	result     any
}

func (b *pathLateBinding) get() any { return b.result }

// equals mirrors PathLateBindingValue.equals: same path, same document text (tracked by the document version) and an
// equal configuration (same options).
func (b *pathLateBinding) equals(o lateBinding) bool {
	that, ok := o.(*pathLateBinding)
	return ok && b.path == that.path && b.docVersion == that.docVersion &&
		b.conf.requireProperties == that.conf.requireProperties
}

// jsonLateBinding mirrors JsonLateBindingValue: the JSON text is parsed on every access.
type jsonLateBinding struct {
	param *parameter
}

func (b *jsonLateBinding) get() any { return providerParse(b.param.json) }

// providerParse mirrors JsonSmartJsonProvider.parse(String).
func providerParse(json string) any {
	v, err := jsonsmart.Parse(json)
	if err != nil {
		switch e := err.(type) {
		case *jsonsmart.ParseError:
			throw(&InvalidJsonError{Message: classParseException + ": " + e.Error()})
		case *jsonsmart.NumberFormatError:
			throw(javaErr(ClassNumberFormatException, e.Error()))
		}
		throw(&InvalidJsonError{Message: err.Error()})
	}
	return v
}

func (p *parameter) getValue() any {
	if p.lateBinding == nil {
		throw(javaErr(ClassNullPointerException, `Cannot invoke "com.jayway.jsonpath.internal.function.latebinding.ILateBindingValue.get()" because "this.lateBinding" is null`))
	}
	return p.lateBinding.get()
}

// toNumberList mirrors Parameter.toList(Number.class, ctx, parameters).
func toNumberList(parameters []*parameter) []any {
	var values []any
	for _, p := range parameters {
		v := p.getValue()
		if arr, ok := v.([]any); ok {
			for _, o := range arr {
				if value.IsNumber(o) {
					values = append(values, o)
				}
			}
		} else if value.IsNumber(v) {
			values = append(values, v)
		}
	}
	return values
}

// toStringList mirrors Parameter.toList(String.class, ctx, parameters).
func toStringList(parameters []*parameter) []string {
	var values []string
	for _, p := range parameters {
		v := p.getValue()
		if arr, ok := v.([]any); ok {
			for _, o := range arr {
				if o != nil {
					values = append(values, javaString(o))
				}
			}
		} else if v != nil {
			values = append(values, javaString(v))
		}
	}
	return values
}

// ------------------------------------------------------------------------------------------------ FunctionPathToken

type functionToken struct {
	tokenBase
	functionName string
	fragment     string
	params       []*parameter
}

func newFunctionToken(name string, parameters []*parameter) *functionToken {
	frag := name + "()"
	if len(parameters) > 0 {
		frag = name + "(...)"
	}
	return &functionToken{tokenBase: newTokenBase(), functionName: name, fragment: frag, params: parameters}
}

func (t *functionToken) evaluate(currentPath string, model any, ctx *evalContext) {
	fn := newFunction(t.functionName)
	t.evaluateParameters(ctx)
	result := fn(model, ctx, t.params)
	ctx.addResult(currentPath+"."+t.functionName, result)
	t.cleanWildcardPathToken()
	if !isLeaf(t) {
		nextToken(t).evaluate(currentPath, result, ctx)
	}
}

func (t *functionToken) cleanWildcardPathToken() {
	if len(t.params) > 0 {
		path := t.params[0].path
		if path != nil && !path.IsFunctionPath() {
			tail := path.root.next
			for tail != nil && tail.tb().next != nil {
				if _, ok := tail.tb().next.(*wildcardToken); ok {
					tail.tb().next = tail.tb().next.tb().next
					break
				}
				tail = tail.tb().next
			}
		}
	}
}

func (t *functionToken) evaluateParameters(ctx *evalContext) {
	for _, param := range t.params {
		switch param.typ {
		case paramPath:
			b := &pathLateBinding{path: param.path, conf: ctx.conf, docVersion: ctx.conf.rs.docVersion}
			b.result = param.path.evaluate(ctx.root, ctx.root, ctx.conf).getValue()
			if !param.evaluated || !b.equals(param.lateBinding) {
				param.lateBinding = b
				param.evaluated = true
			}
		case paramJSON:
			if !param.evaluated {
				param.lateBinding = &jsonLateBinding{param: param}
				param.evaluated = true
			}
		}
	}
}

func (t *functionToken) isTokenDefinite() bool { return true }
func (t *functionToken) pathFragment() string  { return "." + t.fragment }

// ------------------------------------------------------------------------------------------------ functions

type pathFunction func(model any, ctx *evalContext, parameters []*parameter) any

// newFunction mirrors PathFunctionFactory.newFunction.
func newFunction(name string) pathFunction {
	switch name {
	case "avg":
		return aggregation(newAverage)
	case "stddev":
		return aggregation(newStdDev)
	case "sum":
		return aggregation(newSum)
	case "min":
		return aggregation(newMin)
	case "max":
		return aggregation(newMax)
	case "concat":
		return concatenate
	case "length", "size":
		return length
	case "append":
		return appendFn
	case "keys":
		return keys
	case "first":
		return sequence(func([]*parameter) int { return 0 })
	case "last":
		return sequence(func([]*parameter) int { return -1 })
	case "index":
		return sequence(indexFromParameters)
	}
	throw(invalidPath("Function with name: " + name + " does not exist."))
	return nil
}

type aggregator interface {
	next(v float64)
	value() float64
}

// aggregation mirrors AbstractAggregation.invoke.
func aggregation(newAgg func() aggregator) pathFunction {
	return func(model any, _ *evalContext, parameters []*parameter) any {
		agg := newAgg()
		count := 0
		if arr, ok := model.([]any); ok {
			for _, obj := range arr {
				if value.IsNumber(obj) {
					count++
					agg.next(doubleValue(obj))
				}
			}
		}
		if parameters != nil {
			for _, v := range toNumberList(parameters) {
				count++
				agg.next(doubleValue(v))
			}
		}
		if count != 0 {
			return agg.value()
		}
		throw(jsonPathErr("Aggregation function attempted to calculate value using empty array"))
		return nil
	}
}

type average struct{ summation, count float64 }

func newAverage() aggregator { return &average{} }
func (a *average) next(v float64) {
	a.count++
	a.summation += v
}
func (a *average) value() float64 {
	if a.count != 0 {
		return a.summation / a.count
	}
	return 0
}

type stdDev struct{ sumSq, sum, count float64 }

func newStdDev() aggregator { return &stdDev{} }
func (a *stdDev) next(v float64) {
	a.sum += v
	a.sumSq += float64(v * v)
	a.count++
}
func (a *stdDev) value() float64 {
	return math.Sqrt(float64(a.sumSq/a.count) - float64(float64(a.sum*a.sum)/a.count)/a.count)
}

type sum struct{ summation float64 }

func newSum() aggregator      { return &sum{} }
func (a *sum) next(v float64) { a.summation += v }
func (a *sum) value() float64 { return a.summation }

type minAgg struct{ min float64 }

func newMin() aggregator { return &minAgg{min: math.MaxFloat64} }
func (a *minAgg) next(v float64) {
	if a.min > v {
		a.min = v
	}
}
func (a *minAgg) value() float64 { return a.min }

type maxAgg struct{ max float64 }

func newMax() aggregator { return &maxAgg{max: math.SmallestNonzeroFloat64} }
func (a *maxAgg) next(v float64) {
	if a.max < v {
		a.max = v
	}
}
func (a *maxAgg) value() float64 { return a.max }

// concatenate mirrors Concatenate.invoke.
func concatenate(model any, _ *evalContext, parameters []*parameter) any {
	var sb strings.Builder
	if arr, ok := model.([]any); ok {
		for _, obj := range arr {
			if s, ok := obj.(string); ok {
				sb.WriteString(s)
			}
		}
	}
	if parameters != nil {
		for _, s := range toStringList(parameters) {
			sb.WriteString(s)
		}
	}
	return sb.String()
}

// length mirrors Length.invoke, including its modification of the parameter path.
func length(model any, ctx *evalContext, parameters []*parameter) any {
	if len(parameters) > 0 {
		lengthOfParameter := parameters[0]
		if lengthOfParameter.path == nil {
			throw(javaErr(ClassNullPointerException, `Cannot invoke "com.jayway.jsonpath.internal.Path.isFunctionPath()" because the return value of "com.jayway.jsonpath.internal.function.Parameter.getPath()" is null`))
		}
		if !lengthOfParameter.path.IsFunctionPath() {
			tail := lengthOfParameter.path.root.next
			for tail != nil && tail.tb().next != nil {
				tail = tail.tb().next
			}
			if tail != nil {
				tail.tb().next = newWildcardToken()
			}
		}
		innerModel := parameters[0].path.evaluate(model, model, ctx.conf).getValue()
		if arr, ok := innerModel.([]any); ok {
			return int32(len(arr))
		}
	}
	switch m := model.(type) {
	case []any:
		return int32(len(m))
	case *value.Object:
		return int32(m.Len())
	}
	return nil
}

// appendFn mirrors Append.invoke. Java appends to the array in place, modifying the document; here the result is a
// new slice and the document is left unchanged (only the modification count is tracked, see readState).
func appendFn(model any, ctx *evalContext, parameters []*parameter) any {
	if len(parameters) > 0 {
		for _, param := range parameters {
			if arr, ok := model.([]any); ok {
				v := param.getValue()
				model = append(arr[:len(arr):len(arr)], v)
				ctx.conf.rs.docVersion++
			}
		}
	}
	return model
}

// keys mirrors KeySetFunction.invoke.
func keys(model any, _ *evalContext, _ []*parameter) any {
	if m, ok := model.(*value.Object); ok {
		return KeySet(append([]string(nil), m.Keys()...))
	}
	return nil
}

// sequence mirrors AbstractSequenceAggregation.invoke.
func sequence(targetIndex func([]*parameter) int) pathFunction {
	return func(model any, _ *evalContext, parameters []*parameter) any {
		if objectList, ok := model.([]any); ok {
			idx := targetIndex(parameters)
			if idx >= 0 {
				return listGet(objectList, idx)
			}
			realIndex := len(objectList) + idx
			if realIndex > 0 {
				return listGet(objectList, realIndex)
			}
			throw(jsonPathErr(fmt.Sprintf("Target index:%d larger than object count:%d", idx, len(objectList))))
		}
		throw(jsonPathErr("Aggregation function attempted to calculate value using empty array"))
		return nil
	}
}

func listGet(l []any, idx int) any {
	if idx < 0 || idx >= len(l) {
		throw(javaErr(ClassIndexOutOfBoundsException, fmt.Sprintf("Index %d out of bounds for length %d", idx, len(l))))
	}
	return l[idx]
}

func indexFromParameters(parameters []*parameter) int {
	numbers := toNumberList(parameters)
	return int(intValue(listGet(numbers, 0)))
}
