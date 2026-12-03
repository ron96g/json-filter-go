// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Package jsonpath is a port of Jayway JsonPath 2.9.0 (com.jayway.jsonpath) for reading already parsed documents with
// the default configuration (JsonSmartJsonProvider, no options).
//
// The port keeps the structure of the Java implementation (PathCompiler, CharacterIndex, the PathToken classes,
// FilterCompiler, the ValueNodes and evaluators, the path functions) so it can be verified against the original line by
// line. Java exceptions are mirrored by the error types in errors.go; internally they are thrown as panics and caught
// where the Java code catches them.
//
// Documents use the value model of package value: nil, bool, string, int32, int64, *big.Int, float64,
// value.BigDecimal, []any (net.minidev.json.JSONArray) and *value.Object (java.util.LinkedHashMap). The keys()
// function returns a KeySet (java.util.Set).
package jsonpath

// Path is a compiled JsonPath (com.jayway.jsonpath.internal.path.CompiledPath).
type Path struct {
	root       *rootToken
	isRootPath bool
	definite   bool
	// source is the text the path was compiled from; fresh paths are recompiled from it for every Read because their
	// evaluation mutates the compiled tokens (deep scan array index bookkeeping, function parameters), which in Java
	// would leak from one evaluation into the next.
	source string
	fresh  bool
}

// config mirrors the parts of com.jayway.jsonpath.Configuration that matter for reading with the default
// configuration: only REQUIRE_PROPERTIES is ever set internally (by existence checks in filters).
type config struct {
	requireProperties bool
	// rs is the state shared by all evaluations of one Read; it is not part of the Java configuration.
	rs *readState
}

// readState is shared by all (nested) evaluations of one Read.
type readState struct {
	// docVersion counts the in-place modifications Java's append() makes to the document. Java's
	// PathLateBindingValue.equals compares rootDocument.toString(), which changes with each modification.
	docVersion int
}

// Compile mirrors PathCompiler.compile(path): it trims the path, adds the implicit "$." prefix to paths not starting
// with '$' or '@' and validates the syntax. Errors are *InvalidPathError.
func Compile(path string) (*Path, error) {
	var p *Path
	st := &compileState{}
	err := try(func() {
		p = compileStatic(toJ(path), st)
	})
	if err != nil {
		return nil, err
	}
	p.source = path
	p.fresh = st.fresh
	return p, nil
}

func newCompiledPath(root *rootToken, isRootPath bool) *Path {
	p := &Path{root: invertScannerFunctionRelationship(root), isRootPath: isRootPath}
	p.definite = isPathDefinite(p.root)
	return p
}

// invertScannerFunctionRelationship rewrites $..path.function() to $.function($..path).
func invertScannerFunctionRelationship(path *rootToken) *rootToken {
	if path.isFunctionPath() {
		if _, ok := path.next.(*scanToken); ok {
			var token pathToken = path
			var prior pathToken
			for {
				token = token.tb().next
				if token == nil {
					break
				}
				if _, isFn := token.(*functionToken); isFn {
					break
				}
				prior = token
			}
			if fn, isFn := token.(*functionToken); isFn {
				prior.tb().next = nil
				path.tail = prior
				param := &parameter{typ: paramPath, path: newCompiledPath(path, true)}
				fn.params = []*parameter{param}
				functionRoot := newRootToken('$')
				functionRoot.tail = fn
				functionRoot.next = fn
				return functionRoot
			}
		}
	}
	return path
}

// IsDefinite reports whether the path is definite (returns a single value rather than a list).
func (p *Path) IsDefinite() bool { return p.definite }

// IsFunctionPath reports whether the path ends with a function call.
func (p *Path) IsFunctionPath() bool { return p.root.isFunctionPath() }

// String returns the normalized path like Jayway's toString, e.g. $['store']['book'][*].
func (p *Path) String() string { return tokenString(p.root) }

// Read mirrors JsonPath.read(Object jsonDocument) with the default configuration for an already parsed document.
// A definite path returns the value, an indefinite path returns []any. Errors mirror the Java exceptions (see
// errors.go).
func (p *Path) Read(doc any) (any, error) {
	q := p
	if p.fresh {
		var err error
		if q, err = Compile(p.source); err != nil {
			return nil, err
		}
	}
	var res any
	err := try(func() {
		ctx := q.evaluate(doc, doc, config{rs: &readState{}})
		res = ctx.getValue()
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// evaluate mirrors CompiledPath.evaluate(document, rootDocument, configuration).
func (p *Path) evaluate(document, rootDocument any, conf config) *evalContext {
	if rootDocument == nil {
		throw(javaErr(ClassIllegalArgumentException, "root can not be null"))
	}
	ctx := &evalContext{path: p, root: rootDocument, conf: conf, docCache: map[*Path]any{}}
	p.root.evaluate("", document, ctx)
	return ctx
}

// evalContext mirrors EvaluationContextImpl.
type evalContext struct {
	path     *Path
	root     any
	conf     config
	values   []any
	docCache map[*Path]any
}

func (ctx *evalContext) addResult(_ string, model any) {
	ctx.values = append(ctx.values, model)
}

// getValue mirrors EvaluationContextImpl.getValue (unwrap is a no-op for the JsonSmart provider).
func (ctx *evalContext) getValue() any {
	if ctx.path.definite {
		if len(ctx.values) == 0 {
			throw(pathNotFound("No results for path: " + ctx.path.String()))
		}
		return ctx.values[len(ctx.values)-1]
	}
	if ctx.values == nil {
		return []any{}
	}
	return ctx.values
}
