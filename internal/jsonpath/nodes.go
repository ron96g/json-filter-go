// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import (
	"strings"

	"github.com/ron96g/json-filter-go/internal/javaregex"
	"github.com/ron96g/json-filter-go/internal/jsonsmart"
	"github.com/ron96g/json-filter-go/internal/value"
)

// valueNode mirrors com.jayway.jsonpath.internal.filter.ValueNode. The implementations are the pointer types below;
// ClassNode, PredicateNode and OffsetDateTimeNode cannot be created from a path string with the JsonSmart provider
// and are therefore omitted.
type valueNode interface{}

type patternNode struct {
	pattern  string
	flags    string
	compiled *javaregex.Regexp
}

// jsonNode holds either the unparsed JSON text (parsed == false, json is a string) or a parsed list or map.
type jsonNode struct {
	json   any
	parsed bool
}

type stringNode struct {
	s              string
	useSingleQuote bool
}

// numberNode holds a BigDecimal; nil is NumberNode.NAN.
type numberNode struct {
	number *value.BigDecimal
}

type booleanNode struct{ v bool }
type nullNode struct{}
type undefinedNode struct{}

type valueListNode struct {
	nodes []valueNode
}

type pathNode struct {
	path        *Path
	existsCheck bool
	shouldExist bool
}

var (
	trueNode   = &booleanNode{v: true}
	falseNode  = &booleanNode{v: false}
	nullNodeV  = &nullNode{}
	undefinedV = &undefinedNode{}
	nanNode    = &numberNode{}
)

func newPatternNode(cs jstr) *patternNode {
	tmp := cs
	begin, end := -1, -1
	for i, c := range tmp {
		if c == '/' {
			if begin == -1 {
				begin = i
			}
			end = i
		}
	}
	n := &patternNode{pattern: tmp.substring(begin+1, end).String()}
	if len(tmp) > end+1 {
		n.flags = tmp[end+1:].String()
	}
	var flags javaregex.Flags
	for _, c := range toJ(n.flags) {
		flags |= patternFlag(c)
	}
	re, err := javaregex.Compile(n.pattern, flags)
	if err != nil {
		throw(javaErr(ClassPatternSyntaxException, err.Error()))
	}
	n.compiled = re
	return n
}

// newStringNode mirrors new StringNode(charSequence, escape).
func newStringNode(cs jstr, escape bool) *stringNode {
	n := &stringNode{useSingleQuote: true}
	if escape && len(cs) > 1 {
		open, cl := cs[0], cs[len(cs)-1]
		if open == '\'' && cl == '\'' {
			cs = cs[1 : len(cs)-1]
		} else if open == '"' && cl == '"' {
			cs = cs[1 : len(cs)-1]
			n.useSingleQuote = false
		}
		n.s = unescape(cs).String()
	} else {
		n.s = cs.String()
	}
	return n
}

// newNumberNodeFromString mirrors new NumberNode(CharSequence): new BigDecimal(s).
func newNumberNodeFromString(s string) *numberNode {
	d, err := parseBigDecimal(s)
	if err != nil {
		throw(err)
	}
	return &numberNode{number: &d}
}

func (n *stringNode) asNumberNode() *numberNode {
	d, err := parseBigDecimal(n.s)
	if err != nil {
		return nanNode
	}
	return &numberNode{number: &d}
}

func (n *numberNode) asStringNode() *stringNode {
	return &stringNode{s: n.number.String()}
}

// ---------------------------------------------------------------------------------------------- as* conversions

func asPathNode(n valueNode) *pathNode {
	if p, ok := n.(*pathNode); ok {
		return p
	}
	throw(invalidPath("Expected path node"))
	return nil
}

func asPatternNode(n valueNode) *patternNode {
	if p, ok := n.(*patternNode); ok {
		return p
	}
	throw(invalidPath("Expected regexp node"))
	return nil
}

func asNumberNode(n valueNode) *numberNode {
	switch x := n.(type) {
	case *numberNode:
		return x
	case *stringNode:
		return x.asNumberNode()
	}
	throw(invalidPath("Expected number node"))
	return nil
}

func asStringNode(n valueNode) *stringNode {
	switch x := n.(type) {
	case *stringNode:
		return x
	case *numberNode:
		return x.asStringNode()
	}
	throw(invalidPath("Expected string node"))
	return nil
}

func asBooleanNode(n valueNode) *booleanNode {
	if b, ok := n.(*booleanNode); ok {
		return b
	}
	throw(invalidPath("Expected boolean node"))
	return nil
}

func asJsonNode(n valueNode) *jsonNode {
	if j, ok := n.(*jsonNode); ok {
		return j
	}
	throw(invalidPath("Expected json node"))
	return nil
}

// asValueListNode mirrors the argument-less ValueNode.asValueListNode() (JsonNode does not override it).
func asValueListNode(n valueNode) *valueListNode {
	if l, ok := n.(*valueListNode); ok {
		return l
	}
	throw(invalidPath("Expected value list node"))
	return nil
}

func isNode[T any](n valueNode) bool {
	_, ok := n.(T)
	return ok
}

// ---------------------------------------------------------------------------------------------- JsonNode

// parse mirrors JsonNode.parse: unparsed text is parsed with JSONParser(MODE_PERMISSIVE) on every call.
func (n *jsonNode) parse() any {
	if n.parsed {
		return n.json
	}
	v, err := jsonsmart.Parse(n.json.(string))
	if err != nil {
		if e, ok := err.(*jsonsmart.ParseError); ok {
			throw(javaErr(ClassIllegalArgumentException, classParseException+": "+e.Error()))
		}
		throw(javaErr(ClassNumberFormatException, err.Error()))
	}
	return v
}

func (n *jsonNode) isArray() bool { return isArray(n.parse()) }
func (n *jsonNode) isMap() bool   { return isMap(n.parse()) }

func (n *jsonNode) length() int {
	if n.isArray() {
		return len(n.parse().([]any))
	}
	return -1
}

func (n *jsonNode) isEmpty() bool {
	if n.isArray() {
		return providerLength(n.parse()) == 0
	}
	if n.isMap() {
		// Java casts the map to java.util.Collection.
		if n.parsed {
			throw(javaErr("java.lang.ClassCastException", "class java.util.LinkedHashMap cannot be cast to class java.util.Collection (java.util.LinkedHashMap and java.util.Collection are in module java.base of loader 'bootstrap')"))
		}
		throw(javaErr("java.lang.ClassCastException", "class net.minidev.json.JSONObject cannot be cast to class java.util.Collection (net.minidev.json.JSONObject is in unnamed module of loader 'app'; java.util.Collection is in module java.base of loader 'bootstrap')"))
	}
	if s, ok := n.parse().(string); ok {
		return len(s) == 0
	}
	return true
}

func (n *jsonNode) asValueListNode() valueNode {
	if !n.isArray() {
		return undefinedV
	}
	return newValueListNode(n.parse().([]any))
}

// equalsJSON mirrors JsonNode.equals(JsonNode, ctx).
func (n *jsonNode) equalsJSON(o *jsonNode) bool {
	if n == o {
		return true
	}
	return javaObjectEquals(n.json, o.parse())
}

// javaObjectEquals mirrors Object.equals between a JsonNode's json field (String or parsed value) and a value.
func javaObjectEquals(a, b any) bool {
	return value.Equals(a, b)
}

// ---------------------------------------------------------------------------------------------- ValueListNode

func newValueListNode(values []any) *valueListNode {
	l := &valueListNode{}
	for _, v := range values {
		l.nodes = append(l.nodes, toValueNode(v))
	}
	return l
}

func (l *valueListNode) contains(n valueNode) bool {
	for _, e := range l.nodes {
		if nodeEquals(n, e) {
			return true
		}
	}
	return false
}

func (l *valueListNode) subsetof(right *valueListNode) bool {
	for _, n := range l.nodes {
		if !right.contains(n) {
			return false
		}
	}
	return true
}

// toValueNode mirrors ValueNode.toValueNode for values of the JsonSmart provider.
func toValueNode(o any) valueNode {
	switch x := o.(type) {
	case nil:
		return nullNodeV
	case string:
		if isPathString(x) {
			return &pathNode{path: compileStatic(toJ(x), &compileState{})}
		}
		if isJSONString(x) {
			return &jsonNode{json: x}
		}
		return newStringNode(toJ(x), true)
	case bool:
		if x {
			return trueNode
		}
		return falseNode
	}
	if value.IsNumber(o) {
		return newNumberNodeFromString(javaString(o))
	}
	throw(jsonPathErr("Could not determine value type"))
	return nil
}

func isPathString(s string) bool {
	str := javaTrim(toJ(s))
	if len(str) == 0 {
		return false
	}
	if str[0] == '@' || str[0] == '$' {
		err := try(func() { compileStatic(str, &compileState{}) })
		return err == nil
	}
	return false
}

func isJSONString(s string) bool {
	str := javaTrim(toJ(s))
	if len(str) <= 1 {
		return false
	}
	c0, c1 := str[0], str[len(str)-1]
	if (c0 == '[' && c1 == ']') || (c0 == '{' && c1 == '}') {
		_, err := jsonsmart.Parse(str.String())
		return err == nil
	}
	return false
}

// ---------------------------------------------------------------------------------------------- equals

// nodeEquals mirrors a.equals(b) of the ValueNode implementations.
func nodeEquals(a, b valueNode) bool {
	switch x := a.(type) {
	case *patternNode:
		y, ok := b.(*patternNode)
		return ok && x.compiled == y.compiled
	case *jsonNode:
		y, ok := b.(*jsonNode)
		return ok && javaObjectEquals(x.json, y.json)
	case *stringNode:
		if !isNode[*stringNode](b) && !isNode[*numberNode](b) {
			return false
		}
		return x.s == asStringNode(b).s
	case *numberNode:
		if !isNode[*stringNode](b) && !isNode[*numberNode](b) {
			return false
		}
		that := asNumberNode(b)
		if that == nanNode {
			return false
		}
		return x.number.Rat().Cmp(that.number.Rat()) == 0
	case *booleanNode:
		y, ok := b.(*booleanNode)
		return ok && x.v == y.v
	case *nullNode:
		return isNode[*nullNode](b)
	case *undefinedNode:
		return false
	case *valueListNode:
		y, ok := b.(*valueListNode)
		if !ok {
			return false
		}
		if x == y {
			return true
		}
		if len(x.nodes) != len(y.nodes) {
			return false
		}
		for i := range x.nodes {
			if !nodeEquals(x.nodes[i], y.nodes[i]) {
				return false
			}
		}
		return true
	}
	return a == b
}

// ---------------------------------------------------------------------------------------------- PathNode

func (n *pathNode) asExistsCheck(shouldExist bool) *pathNode {
	return &pathNode{path: n.path, existsCheck: true, shouldExist: shouldExist}
}

// evaluate mirrors PathNode.evaluate.
func (n *pathNode) evaluate(ctx *predicateContext) valueNode {
	if n.existsCheck {
		err := try(func() {
			n.path.evaluate(ctx.item, ctx.root, config{requireProperties: true, rs: ctx.conf.rs}).getValue()
		})
		if err != nil {
			if isPathNotFoundErr(err) {
				return falseNode
			}
			throw(err)
		}
		return trueNode
	}
	var res any
	err := try(func() { res = ctx.evaluate(n.path) })
	if err != nil {
		if isPathNotFoundErr(err) {
			return undefinedV
		}
		throw(err)
	}
	switch x := res.(type) {
	case string:
		return &stringNode{s: x, useSingleQuote: true}
	case bool:
		if x {
			return trueNode
		}
		return falseNode
	case nil:
		return nullNodeV
	case []any, *value.Object:
		return &jsonNode{json: res, parsed: true}
	}
	if value.IsNumber(res) {
		return newNumberNodeFromString(javaString(res))
	}
	throw(jsonPathErr("Could not convert class " + javaClassName(res) + ":" + javaString(res) + " to a ValueNode"))
	return nil
}

// ---------------------------------------------------------------------------------------------- evaluators

type evaluator func(left, right valueNode, ctx *predicateContext) bool

var evaluators map[relationalOperator]evaluator

func init() {
	evaluators = map[relationalOperator]evaluator{
		opEXISTS:   existsEvaluator,
		opNE:       func(l, r valueNode, ctx *predicateContext) bool { return !equalsEvaluator(l, r, ctx) },
		opTSNE:     func(l, r valueNode, ctx *predicateContext) bool { return !typeSafeEqualsEvaluator(l, r, ctx) },
		opEQ:       equalsEvaluator,
		opTSEQ:     typeSafeEqualsEvaluator,
		opLT:       compareEvaluator(func(c int) bool { return c < 0 }),
		opLTE:      compareEvaluator(func(c int) bool { return c <= 0 }),
		opGT:       compareEvaluator(func(c int) bool { return c > 0 }),
		opGTE:      compareEvaluator(func(c int) bool { return c >= 0 }),
		opREGEX:    regexpEvaluator,
		opSIZE:     sizeEvaluator,
		opEMPTY:    emptyEvaluator,
		opIN:       inEvaluator,
		opNIN:      func(l, r valueNode, ctx *predicateContext) bool { return !inEvaluator(l, r, ctx) },
		opALL:      allEvaluator,
		opCONTAINS: containsEvaluator,
		opMATCHES: func(valueNode, valueNode, *predicateContext) bool {
			throw(invalidPath("Expected predicate node"))
			return false
		},
		opTYPE: func(valueNode, valueNode, *predicateContext) bool {
			throw(invalidPath("Expected class node"))
			return false
		},
		opSUBSETOF: subsetOfEvaluator,
		opANYOF:    anyOfEvaluator(true),
		opNONEOF:   anyOfEvaluator(false),
	}
}

func existsEvaluator(left, right valueNode, _ *predicateContext) bool {
	if !isNode[*booleanNode](left) && !isNode[*booleanNode](right) {
		throw(jsonPathErr("Failed to evaluate exists expression"))
	}
	return asBooleanNode(left).v == asBooleanNode(right).v
}

func equalsEvaluator(left, right valueNode, _ *predicateContext) bool {
	if l, ok := left.(*jsonNode); ok {
		if r, ok := right.(*jsonNode); ok {
			return l.equalsJSON(r)
		}
	}
	return nodeEquals(left, right)
}

func typeSafeEqualsEvaluator(left, right valueNode, ctx *predicateContext) bool {
	if nodeClass(left) != nodeClass(right) {
		return false
	}
	return equalsEvaluator(left, right, ctx)
}

func nodeClass(n valueNode) string {
	switch n.(type) {
	case *patternNode:
		return "PatternNode"
	case *jsonNode:
		return "JsonNode"
	case *stringNode:
		return "StringNode"
	case *numberNode:
		return "NumberNode"
	case *booleanNode:
		return "BooleanNode"
	case *nullNode:
		return "NullNode"
	case *undefinedNode:
		return "UndefinedNode"
	case *valueListNode:
		return "ValueListNode"
	case *pathNode:
		return "PathNode"
	}
	return ""
}

func compareEvaluator(test func(int) bool) evaluator {
	return func(left, right valueNode, _ *predicateContext) bool {
		if l, ok := left.(*numberNode); ok {
			if r, ok := right.(*numberNode); ok {
				return test(l.number.Rat().Cmp(r.number.Rat()))
			}
		}
		if l, ok := left.(*stringNode); ok {
			if r, ok := right.(*stringNode); ok {
				return test(value.CompareUTF16(l.s, r.s))
			}
		}
		return false
	}
}

func sizeEvaluator(left, right valueNode, _ *predicateContext) bool {
	r, ok := right.(*numberNode)
	if !ok {
		return false
	}
	expectedSize := int(bigDecimalIntValue(*r.number))
	switch l := left.(type) {
	case *stringNode:
		return jlen(l.s) == expectedSize
	case *jsonNode:
		return l.length() == expectedSize
	}
	return false
}

func emptyEvaluator(left, right valueNode, _ *predicateContext) bool {
	switch l := left.(type) {
	case *stringNode:
		return (len(l.s) == 0) == asBooleanNode(right).v
	case *jsonNode:
		return l.isEmpty() == asBooleanNode(right).v
	}
	return false
}

// listOperand converts an operand of in/subsetof/anyof/noneof; ok is false for a JsonNode that is not an array.
func listOperand(n valueNode) (*valueListNode, bool) {
	if j, isJSON := n.(*jsonNode); isJSON {
		vn := j.asValueListNode()
		if vn == valueNode(undefinedV) {
			return nil, false
		}
		return asValueListNode(vn), true
	}
	return asValueListNode(n), true
}

func inEvaluator(left, right valueNode, _ *predicateContext) bool {
	list, ok := listOperand(right)
	if !ok {
		return false
	}
	return list.contains(left)
}

func allEvaluator(left, right valueNode, _ *predicateContext) bool {
	requiredValues := asValueListNode(right)
	if l, ok := left.(*jsonNode); ok {
		if shouldContainAll, ok := l.asValueListNode().(*valueListNode); ok {
			for _, required := range requiredValues.nodes {
				if !shouldContainAll.contains(required) {
					return false
				}
			}
		}
		return true
	}
	return false
}

func containsEvaluator(left, right valueNode, _ *predicateContext) bool {
	if l, ok := left.(*stringNode); ok {
		if r, ok := right.(*stringNode); ok {
			return strings.Contains(l.s, r.s)
		}
	}
	if l, ok := left.(*jsonNode); ok {
		vn := l.asValueListNode()
		if vn == valueNode(undefinedV) {
			return false
		}
		return asValueListNode(vn).contains(right)
	}
	return false
}

func subsetOfEvaluator(left, right valueNode, _ *predicateContext) bool {
	rightList, ok := listOperand(right)
	if !ok {
		return false
	}
	leftList, ok := listOperand(left)
	if !ok {
		return false
	}
	return leftList.subsetof(rightList)
}

func anyOfEvaluator(anyOf bool) evaluator {
	return func(left, right valueNode, _ *predicateContext) bool {
		rightList, ok := listOperand(right)
		if !ok {
			return false
		}
		leftList, ok := listOperand(left)
		if !ok {
			return false
		}
		for _, l := range leftList.nodes {
			for _, r := range rightList.nodes {
				if nodeEquals(l, r) {
					return anyOf
				}
			}
		}
		return !anyOf
	}
}

func regexpEvaluator(left, right valueNode, _ *predicateContext) bool {
	lp, rp := isNode[*patternNode](left), isNode[*patternNode](right)
	if lp == rp {
		return false
	}
	pattern, other := left, right
	if rp {
		pattern, other = right, left
	}
	if isNode[*valueListNode](other) || (isNode[*jsonNode](other) && other.(*jsonNode).isArray()) {
		return matchesAny(asPatternNode(pattern), asJsonNode(other).asValueListNode())
	}
	return asPatternNode(pattern).compiled.Matches(regexInput(other))
}

func matchesAny(p *patternNode, vn valueNode) bool {
	list, ok := vn.(*valueListNode)
	if !ok {
		return false
	}
	for _, n := range list.nodes {
		if p.compiled.Matches(regexInput(n)) {
			return true
		}
	}
	return false
}

func regexInput(n valueNode) string {
	switch x := n.(type) {
	case *stringNode, *numberNode:
		return asStringNode(x).s
	case *booleanNode:
		if x.v {
			return "true"
		}
		return "false"
	}
	return ""
}
