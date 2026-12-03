// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ron96g/json-filter-go/internal/value"
)

// pathToken mirrors com.jayway.jsonpath.internal.path.PathToken.
type pathToken interface {
	tb() *tokenBase
	evaluate(currentPath string, model any, ctx *evalContext)
	isTokenDefinite() bool
	pathFragment() string
}

// tokenBase holds the linked-list state shared by all tokens.
type tokenBase struct {
	prev, next         pathToken
	upstreamArrayIndex int
}

func (b *tokenBase) tb() *tokenBase { return b }

func newTokenBase() tokenBase { return tokenBase{upstreamArrayIndex: -1} }

func appendTailToken(t, next pathToken) pathToken {
	t.tb().next = next
	next.tb().prev = t
	return next
}

func isLeaf(t pathToken) bool { return t.tb().next == nil }

func isRoot(t pathToken) bool { return t.tb().prev == nil }

// nextToken mirrors PathToken.next(), which throws on a leaf.
func nextToken(t pathToken) pathToken {
	if isLeaf(t) {
		throw(javaErr(ClassIllegalStateException, "Current path token is a leaf"))
	}
	return t.tb().next
}

func isUpstreamDefinite(t pathToken) bool {
	if isRoot(t) {
		return true
	}
	p := t.tb().prev
	return p.isTokenDefinite() && isUpstreamDefinite(p)
}

func isPathDefinite(t pathToken) bool {
	d := t.isTokenDefinite()
	if d && !isLeaf(t) {
		d = isPathDefinite(t.tb().next)
	}
	return d
}

func tokenString(t pathToken) string {
	var sb strings.Builder
	for ; t != nil; t = t.tb().next {
		sb.WriteString(t.pathFragment())
	}
	return sb.String()
}

// undefined mirrors JsonProvider.UNDEFINED.
type undefinedValue struct{}

var undefined = undefinedValue{}

func getMapValue(model any, key string) any {
	if v, ok := model.(*value.Object).Get(key); ok {
		return v
	}
	return undefined
}

func isMap(v any) bool   { _, ok := v.(*value.Object); return ok }
func isArray(v any) bool { _, ok := v.([]any); return ok }

// providerLength mirrors AbstractJsonProvider.length.
func providerLength(v any) int {
	switch x := v.(type) {
	case []any:
		return len(x)
	case *value.Object:
		return x.Len()
	case string:
		return jlen(x)
	}
	throw(jsonPathErr("length operation cannot be applied to " + javaClassName(v)))
	return 0
}

func isIndexOutOfBounds(err error) bool {
	if e, ok := err.(*JavaError); ok {
		switch e.Class {
		case ClassIndexOutOfBoundsException, ClassStringIndexOutOfBoundsException, "java.lang.ArrayIndexOutOfBoundsException":
			return true
		}
	}
	return false
}

// handleObjectProperty mirrors PathToken.handleObjectProperty.
func handleObjectProperty(t pathToken, currentPath string, model any, ctx *evalContext, properties []string) {
	if len(properties) == 1 {
		property := properties[0]
		evalPath := currentPath + "['" + property + "']"
		propertyVal := getMapValue(model, property)
		if propertyVal == undefined {
			if isLeaf(t) {
				if !ctx.conf.requireProperties {
					return
				}
				throw(pathNotFound("No results for path: " + evalPath))
			}
			if !(isUpstreamDefinite(t) && t.isTokenDefinite()) && !ctx.conf.requireProperties {
				return
			}
			throw(pathNotFound("Missing property in path " + evalPath))
		}
		if isLeaf(t) {
			idx := "[" + strconv.Itoa(t.tb().upstreamArrayIndex) + "]"
			if idx == "[-1]" {
				ctx.addResult(evalPath, propertyVal)
				return
			}
			prev := ctx.path.root.tail.tb().prev
			if prev == nil {
				throw(javaErr(ClassNullPointerException, `Cannot invoke "com.jayway.jsonpath.internal.path.PathToken.getPathFragment()" because the return value of "com.jayway.jsonpath.internal.path.PathToken.prev()" is null`))
			}
			if prev.pathFragment() == idx {
				ctx.addResult(evalPath, propertyVal)
			}
		} else {
			nextToken(t).evaluate(evalPath, propertyVal, ctx)
		}
		return
	}
	quoted := make([]string, len(properties))
	for i, p := range properties {
		quoted[i] = "'" + p + "'"
	}
	evalPath := currentPath + "[" + strings.Join(quoted, ", ") + "]"
	merged := value.NewObject()
	obj := model.(*value.Object)
	for _, property := range properties {
		if obj.Has(property) {
			v, _ := obj.Get(property)
			merged.Set(property, v)
		} else if ctx.conf.requireProperties {
			throw(pathNotFound("Missing property in path " + evalPath))
		}
	}
	ctx.addResult(evalPath, merged)
}

// handleArrayIndex mirrors PathToken.handleArrayIndex.
func handleArrayIndex(t pathToken, index int, currentPath string, model any, ctx *evalContext) {
	evalPath := currentPath + "[" + strconv.Itoa(index) + "]"
	effectiveIndex := index
	if index < 0 {
		effectiveIndex = providerLength(model) + index
	}
	err := try(func() {
		arr := model.([]any)
		if effectiveIndex < 0 || effectiveIndex >= len(arr) {
			throw(javaErr(ClassIndexOutOfBoundsException, fmt.Sprintf("Index %d out of bounds for length %d", effectiveIndex, len(arr))))
		}
		evalHit := arr[effectiveIndex]
		if isLeaf(t) {
			ctx.addResult(evalPath, evalHit)
		} else {
			nextToken(t).evaluate(evalPath, evalHit, ctx)
		}
	})
	if err != nil && !isIndexOutOfBounds(err) {
		throw(err)
	}
}

// ------------------------------------------------------------------------------------------------ RootPathToken

type rootToken struct {
	tokenBase
	tail       pathToken
	tokenCount int
	rootTok    string
}

func newRootToken(c uint16) *rootToken {
	r := &rootToken{tokenBase: newTokenBase(), tokenCount: 1, rootTok: jstr{c}.String()}
	r.tail = r
	return r
}

func (r *rootToken) append(next pathToken) {
	r.tail = appendTailToken(r.tail, next)
	r.tokenCount++
}

func (r *rootToken) evaluate(_ string, model any, ctx *evalContext) {
	if isLeaf(r) {
		ctx.addResult(r.rootTok, model)
	} else {
		nextToken(r).evaluate(r.rootTok, model, ctx)
	}
}

func (r *rootToken) pathFragment() string  { return r.rootTok }
func (r *rootToken) isTokenDefinite() bool { return true }
func (r *rootToken) isFunctionPath() bool  { _, ok := r.tail.(*functionToken); return ok }

// ------------------------------------------------------------------------------------------------ PropertyPathToken

type propertyToken struct {
	tokenBase
	properties      []string
	stringDelimiter string
}

func newPropertyToken(properties []string, delim uint16) *propertyToken {
	if len(properties) == 0 {
		throw(invalidPath("Empty properties"))
	}
	return &propertyToken{tokenBase: newTokenBase(), properties: properties, stringDelimiter: jstr{delim}.String()}
}

func (t *propertyToken) singlePropertyCase() bool     { return len(t.properties) == 1 }
func (t *propertyToken) multiPropertyMergeCase() bool { return isLeaf(t) && len(t.properties) > 1 }

func (t *propertyToken) evaluate(currentPath string, model any, ctx *evalContext) {
	if !isMap(model) {
		if !isUpstreamDefinite(t) {
			return
		}
		throw(pathNotFound(fmt.Sprintf("Expected to find an object with property %s in path %s but found '%s'. "+
			"This is not a json object according to the JsonProvider: '%s'.",
			t.pathFragment(), currentPath, javaClassName(model), classJsonSmartJsonProvider)))
	}
	if t.singlePropertyCase() || t.multiPropertyMergeCase() {
		handleObjectProperty(t, currentPath, model, ctx, t.properties)
		return
	}
	for _, property := range t.properties {
		handleObjectProperty(t, currentPath, model, ctx, []string{property})
	}
}

func (t *propertyToken) isTokenDefinite() bool {
	return t.singlePropertyCase() || t.multiPropertyMergeCase()
}

func (t *propertyToken) pathFragment() string {
	q := make([]string, len(t.properties))
	for i, p := range t.properties {
		q[i] = t.stringDelimiter + p + t.stringDelimiter
	}
	return "[" + strings.Join(q, ",") + "]"
}

// ------------------------------------------------------------------------------------------------ ArrayPathToken

// checkArrayModel mirrors ArrayPathToken.checkArrayModel.
func checkArrayModel(t pathToken, currentPath string, model any) bool {
	if model == nil {
		if !isUpstreamDefinite(t) {
			return false
		}
		throw(pathNotFound("The path " + currentPath + " is null"))
	}
	if !isArray(model) {
		if !isUpstreamDefinite(t) {
			return false
		}
		throw(pathNotFound(fmt.Sprintf("Filter: %s can only be applied to arrays. Current context is: %s", tokenString(t), javaString(model))))
	}
	return true
}

type arrayIndexToken struct {
	tokenBase
	indexes []int32
}

func (t *arrayIndexToken) evaluate(currentPath string, model any, ctx *evalContext) {
	if !checkArrayModel(t, currentPath, model) {
		return
	}
	for _, index := range t.indexes {
		handleArrayIndex(t, int(index), currentPath, model, ctx)
	}
}

func (t *arrayIndexToken) pathFragment() string {
	s := make([]string, len(t.indexes))
	for i, x := range t.indexes {
		s[i] = strconv.Itoa(int(x))
	}
	return "[" + strings.Join(s, ",") + "]"
}

func (t *arrayIndexToken) isTokenDefinite() bool { return len(t.indexes) == 1 }

type sliceOp int

const (
	sliceFrom sliceOp = iota
	sliceTo
	sliceBetween
)

type arraySliceToken struct {
	tokenBase
	from, to *int32
	op       sliceOp
}

func (t *arraySliceToken) evaluate(currentPath string, model any, ctx *evalContext) {
	if !checkArrayModel(t, currentPath, model) {
		return
	}
	length := providerLength(model)
	switch t.op {
	case sliceFrom:
		from := int(*t.from)
		if from < 0 {
			from = length + from
		}
		from = max(0, from)
		if length == 0 || from >= length {
			return
		}
		for i := from; i < length; i++ {
			handleArrayIndex(t, i, currentPath, model, ctx)
		}
	case sliceBetween:
		from, to := int(*t.from), int(*t.to)
		to = min(length, to)
		if from >= to || length == 0 {
			return
		}
		for i := from; i < to; i++ {
			handleArrayIndex(t, i, currentPath, model, ctx)
		}
	case sliceTo:
		if length == 0 {
			return
		}
		to := int(*t.to)
		if to < 0 {
			to = length + to
		}
		to = min(length, to)
		for i := 0; i < to; i++ {
			handleArrayIndex(t, i, currentPath, model, ctx)
		}
	}
}

func (t *arraySliceToken) pathFragment() string {
	s := "["
	if t.from != nil {
		s += strconv.Itoa(int(*t.from))
	}
	s += ":"
	if t.to != nil {
		s += strconv.Itoa(int(*t.to))
	}
	return s + "]"
}

func (t *arraySliceToken) isTokenDefinite() bool { return false }

// ------------------------------------------------------------------------------------------------ WildcardPathToken

type wildcardToken struct {
	tokenBase
}

func newWildcardToken() *wildcardToken { return &wildcardToken{tokenBase: newTokenBase()} }

func (t *wildcardToken) evaluate(currentPath string, model any, ctx *evalContext) {
	switch m := model.(type) {
	case *value.Object:
		for _, property := range m.Keys() {
			handleObjectProperty(t, currentPath, model, ctx, []string{property})
		}
	case []any:
		for idx := 0; idx < len(m); idx++ {
			err := try(func() { handleArrayIndex(t, idx, currentPath, model, ctx) })
			if err != nil && (!isPathNotFoundErr(err) || ctx.conf.requireProperties) {
				throw(err)
			}
		}
	}
}

func (t *wildcardToken) isTokenDefinite() bool { return false }
func (t *wildcardToken) pathFragment() string  { return "[*]" }

// ------------------------------------------------------------------------------------------------ ScanPathToken

type scanToken struct {
	tokenBase
}

func (t *scanToken) evaluate(currentPath string, model any, ctx *evalContext) {
	pt := nextToken(t)
	walk(pt, currentPath, model, ctx, createScanPredicate(pt, ctx))
}

func walk(pt pathToken, currentPath string, model any, ctx *evalContext, predicate func(any) bool) {
	if isMap(model) {
		walkObject(pt, currentPath, model, ctx, predicate)
	} else if isArray(model) {
		walkArray(pt, currentPath, model, ctx, predicate)
	}
}

func walkArray(pt pathToken, currentPath string, model any, ctx *evalContext, predicate func(any) bool) {
	if predicate(model) {
		if isLeaf(pt) {
			pt.evaluate(currentPath, model, ctx)
		} else {
			next := nextToken(pt)
			for idx, evalModel := range model.([]any) {
				evalPath := currentPath + "[" + strconv.Itoa(idx) + "]"
				next.tb().upstreamArrayIndex = idx
				next.evaluate(evalPath, evalModel, ctx)
			}
		}
	}
	for idx, evalModel := range model.([]any) {
		evalPath := currentPath + "[" + strconv.Itoa(idx) + "]"
		walk(pt, evalPath, evalModel, ctx, predicate)
	}
}

func walkObject(pt pathToken, currentPath string, model any, ctx *evalContext, predicate func(any) bool) {
	if predicate(model) {
		pt.evaluate(currentPath, model, ctx)
	}
	obj := model.(*value.Object)
	for _, property := range obj.Keys() {
		evalPath := currentPath + "['" + property + "']"
		propertyModel, _ := obj.Get(property)
		walk(pt, evalPath, propertyModel, ctx, predicate)
	}
}

func createScanPredicate(target pathToken, ctx *evalContext) func(any) bool {
	switch t := target.(type) {
	case *propertyToken:
		return func(model any) bool {
			obj, ok := model.(*value.Object)
			if !ok {
				return false
			}
			if !t.isTokenDefinite() {
				return true
			}
			for _, p := range t.properties {
				if !obj.Has(p) {
					return false
				}
			}
			return true
		}
	case *arrayIndexToken, *arraySliceToken:
		return isArray
	case *wildcardToken:
		return func(any) bool { return true }
	case *predicateToken:
		return func(model any) bool { return t.accept(model, ctx.root, ctx.conf, ctx) }
	}
	return func(any) bool { return false }
}

func (t *scanToken) isTokenDefinite() bool { return false }
func (t *scanToken) pathFragment() string  { return ".." }

// ------------------------------------------------------------------------------------------------ PredicatePathToken

type predicateToken struct {
	tokenBase
	predicates []expressionNode
}

func (t *predicateToken) evaluate(currentPath string, model any, ctx *evalContext) {
	switch m := model.(type) {
	case *value.Object:
		if t.accept(model, ctx.root, ctx.conf, ctx) {
			if isLeaf(t) {
				ctx.addResult(currentPath, model)
			} else {
				nextToken(t).evaluate(currentPath, model, ctx)
			}
		}
	case []any:
		for idx, idxModel := range m {
			if t.accept(idxModel, ctx.root, ctx.conf, ctx) {
				handleArrayIndex(t, idx, currentPath, model, ctx)
			}
		}
	default:
		if isUpstreamDefinite(t) {
			throw(invalidPath(fmt.Sprintf("Filter: %s can not be applied to primitives. Current context is: %s", tokenString(t), javaString(model))))
		}
	}
}

func (t *predicateToken) accept(obj, root any, conf config, ctx *evalContext) bool {
	pctx := &predicateContext{item: obj, root: root, conf: conf, docCache: ctx.docCache}
	for _, p := range t.predicates {
		var ok bool
		err := try(func() { ok = p.apply(pctx) })
		if err != nil {
			if isInvalidPathErr(err) {
				return false
			}
			throw(err)
		}
		if !ok {
			return false
		}
	}
	return true
}

func (t *predicateToken) pathFragment() string {
	q := make([]string, len(t.predicates))
	for i := range q {
		q[i] = "?"
	}
	return "[" + strings.Join(q, ",") + "]"
}

func (t *predicateToken) isTokenDefinite() bool { return false }

// predicateContext mirrors PredicateContextImpl.
type predicateContext struct {
	item, root any
	conf       config
	docCache   map[*Path]any
}

func (c *predicateContext) evaluate(path *Path) any {
	if path.isRootPath {
		if r, ok := c.docCache[path]; ok {
			return r
		}
		r := path.evaluate(c.root, c.root, c.conf).getValue()
		c.docCache[path] = r
		return r
	}
	return path.evaluate(c.item, c.root, c.conf).getValue()
}
