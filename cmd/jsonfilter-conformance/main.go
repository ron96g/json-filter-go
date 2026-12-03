// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

// Command jsonfilter-conformance is the conformance adapter of the Go implementation (spec/protocol.md): it reads one
// JSON request per line from stdin and writes one normalized JSON response per line to stdout.
package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

	jsonfilter "github.com/ron96g/json-filter-go"
	"github.com/ron96g/json-filter-go/internal/filterdoc"
	"github.com/ron96g/json-filter-go/internal/jsonenc"
	"github.com/ron96g/json-filter-go/internal/value"
)

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(in io.Reader, out io.Writer) error {
	r := bufio.NewReaderSize(in, 1<<20)
	w := bufio.NewWriter(out)
	defer w.Flush()
	for {
		line, err := r.ReadString('\n')
		if strings.TrimSpace(line) != "" {
			if _, werr := w.WriteString(jsonenc.Compact(handleLine(line)) + "\n"); werr != nil {
				return werr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func handleLine(line string) (resp *value.Object) {
	resp = value.NewObject()
	defer func() {
		if r := recover(); r != nil {
			id, _ := resp.Get("id")
			resp = value.NewObject()
			resp.Set("id", id)
			resp.Set("adapterError", fmt.Sprint(r))
		}
	}()
	doc, err := filterdoc.ParseJSON([]byte(line))
	if err != nil {
		resp.Set("adapterError", err.Error())
		return resp
	}
	req := doc.(*value.Object)
	id, _ := req.Get("id")
	resp.Set("id", id)
	if hello, _ := req.Get("hello"); hello == true {
		resp.Set("implementation", implementation())
		return resp
	}

	var op jsonfilter.Operator
	build := value.NewObject()
	if tree, ok := req.Get("construct"); ok {
		op, err = construct(tree)
	} else {
		op, err = parse(req)
	}
	switch {
	case err != nil:
		build.Set("ok", false)
		build.Set("error", parseError(err))
	case op == nil:
		build.Set("ok", true)
		build.Set("null", true)
	default:
		build.Set("ok", true)
	}
	resp.Set("build", build)

	opsV, _ := req.Get("ops")
	payload, _ := req.Get("payload")
	for _, o := range opsV.([]any) {
		switch o {
		case "serialize":
			if op != nil {
				resp.Set("serialize", serialize(op))
			}
		case "validate":
			if op != nil {
				resp.Set("validate", validate(op))
			}
		case "evaluate":
			if op != nil {
				resp.Set("evaluate", node(op.Evaluate(payload.(string))))
			}
		case "isValidFilter":
			f, _ := req.Get("filter")
			resp.Set("isValidFilter", isValidFilter(f.(*value.Object)))
		default:
			panic(fmt.Sprintf("unknown op %v", o))
		}
	}
	return resp
}

func implementation() *value.Object {
	impl := value.NewObject()
	impl.Set("name", "json-filter-go")
	impl.Set("language", "go")
	impl.Set("runtime", runtime.Version())
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				impl.Set("revision", s.Value)
			}
		}
	}
	return impl
}

func parse(req *value.Object) (jsonfilter.Operator, error) {
	f, _ := req.Get("filter")
	fo := f.(*value.Object)
	format, _ := fo.Get("format")
	text, _ := fo.Get("text")
	var opts []jsonfilter.Option
	if mc, ok := req.Get("maxComplexity"); ok && mc != nil {
		opts = append(opts, jsonfilter.WithMaxComplexity(int(mc.(int32))))
	}
	if format == "yaml" {
		return jsonfilter.ParseYAML([]byte(text.(string)), opts...)
	}
	return jsonfilter.Parse([]byte(text.(string)), opts...)
}

// construct builds an operator tree through the programmatic API (no validation), like the Java adapter.
func construct(n any) (jsonfilter.Operator, error) {
	obj, ok := n.(*value.Object)
	if !ok || obj.Len() != 1 {
		panic("construct node must be an object with exactly one key")
	}
	key := obj.Keys()[0]
	body, _ := obj.Get(key)
	kind, _, ok := jsonfilter.ParseKind(key)
	if !ok {
		panic("unknown operator " + key)
	}
	if kind.IsLogic() {
		var children []jsonfilter.Operator
		for _, c := range containerValues(body) {
			op, err := construct(c)
			if err != nil {
				return nil, err
			}
			children = append(children, op)
		}
		return checked(jsonfilter.NewLogic(kind, children...))
	}
	b, _ := body.(*value.Object)
	var expected any
	if b != nil {
		expected, _ = b.Get("value")
	}
	if _, isObj := expected.(*value.Object); isObj {
		panic("unsupported construct value: OBJECT")
	}
	if b != nil {
		if f, ok := b.Get("field"); ok && f != nil {
			return checked(jsonfilter.NewComparison(kind, asText(f), expected))
		}
	}
	return checked(jsonfilter.NewComparisonWithoutPath(kind, expected))
}

// checked avoids returning a typed nil pointer inside a non-nil Operator interface.
func checked[T jsonfilter.Operator](op T, err error) (jsonfilter.Operator, error) {
	if err != nil {
		return nil, err
	}
	return op, nil
}

// asText mirrors JsonNode.asText().
func asText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return jsonenc.Compact(v)
}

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

func parseError(err error) *value.Object {
	e := value.NewObject()
	var pe *jsonfilter.ParseError
	if !errors.As(err, &pe) {
		e.Set("code", "UNCLASSIFIED")
		e.Set("detail", err.Error())
		return e
	}
	e.Set("code", string(pe.Code))
	if pe.Message != "" {
		e.Set("message", pe.Message)
	}
	if pe.Operator != "" {
		e.Set("operator", pe.Operator)
	}
	if pe.Detail != "" {
		e.Set("detail", pe.Detail)
	}
	if n, ok := pe.NodeValue(); ok {
		e.Set("node", n)
	}
	return e
}

func serialize(op jsonfilter.Operator) *value.Object {
	res := value.NewObject()
	res.Set("ok", true)
	text := jsonfilter.Serialize(op)
	if text == "" {
		res.Set("empty", true)
		return res
	}
	v, err := filterdoc.ParseJSON([]byte(text))
	if err != nil {
		panic("serializer produced invalid JSON: " + err.Error())
	}
	res.Set("value", v)
	return res
}

func validate(op jsonfilter.Operator) *value.Object {
	vr := op.Validate()
	res := value.NewObject()
	res.Set("valid", vr.Valid)
	if !vr.Valid {
		res.Set("operator", vr.Operator.Description())
		e := value.NewObject()
		e.Set("code", string(vr.Code))
		if vr.Code == jsonfilter.CodeChildrenInvalid {
			e.Set("message", vr.ValidationError)
		} else {
			e.Set("detail", vr.ValidationError)
		}
		res.Set("error", e)
	}
	return res
}

func isValidFilter(f *value.Object) *value.Object {
	res := value.NewObject()
	fv, _ := f.Get("format")
	tv, _ := f.Get("text")
	data := []byte(tv.(string))
	var doc any
	var err error
	if fv == "yaml" {
		doc, err = filterdoc.ParseYAML(data)
	} else {
		doc, err = filterdoc.ParseJSON(data)
	}
	if err != nil {
		res.Set("skipped", "input is not a JSON/YAML document")
		return res
	}
	if _, ok := doc.(*value.Object); !ok {
		res.Set("skipped", "input is not an object")
		return res
	}
	var vr jsonfilter.ValidationResult
	if fv == "yaml" {
		vr = jsonfilter.IsValidFilterYAML(data)
	} else {
		vr = jsonfilter.IsValidFilter(data)
	}
	res.Set("valid", vr.Valid)
	if !vr.Valid {
		res.Set("error", parseError(vr.Err))
	}
	return res
}

func node(r jsonfilter.EvaluationResult) *value.Object {
	n := value.NewObject()
	n.Set("operatorName", r.OperatorName)
	n.Set("match", r.Match)
	if r.Err != nil {
		n.Set("causeDescription", nil)
		e := value.NewObject()
		e.Set("code", string(r.Err.Code))
		if r.Err.Code == jsonfilter.CodeNoSingleValue {
			e.Set("message", r.Err.Error())
		} else {
			e.Set("detail", r.Err.Error())
		}
		n.Set("exception", e)
	} else {
		n.Set("causeDescription", r.CauseDescription)
		n.Set("exception", nil)
	}
	if r.Operator == nil {
		n.Set("operator", nil)
	} else if s := serialize(r.Operator); s.Has("value") {
		v, _ := s.Get("value")
		n.Set("operator", v)
	} else {
		n.Set("operator", "<empty>")
	}
	children := make([]any, len(r.ChildOperators))
	for i, c := range r.ChildOperators {
		children[i] = node(c)
	}
	n.Set("childOperators", children)
	return n
}
