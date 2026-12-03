// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"reflect"
	"testing"

	"github.com/ron96g/json-filter-go/internal/jsonsmart"
	"github.com/ron96g/json-filter-go/internal/value"
)

type oracleError struct {
	Class string `json:"class"`
	Msg   string `json:"msg"`
}

type oracleCase struct {
	Doc     string `json:"doc"`
	Path    string `json:"path"`
	Compile *struct {
		Definite bool   `json:"definite"`
		String   string `json:"string"`
	} `json:"compile"`
	CompileError *oracleError    `json:"compileError"`
	Read         json.RawMessage `json:"read"`
	ReadError    *oracleError    `json:"readError"`
}

type oracleResults struct {
	Docs  map[string]json.RawMessage `json:"docs"`
	Cases []oracleCase               `json:"cases"`
}

// typedDump renders v in the typed format of Oracle.dump (decoded as generic JSON).
func typedDump(v any) any {
	switch x := v.(type) {
	case nil:
		return []any{"N"}
	case string:
		return []any{"S", x}
	case bool:
		return []any{"B", x}
	case int32:
		return []any{"I", fmt.Sprint(x)}
	case int64:
		return []any{"L", fmt.Sprint(x)}
	case *big.Int:
		return []any{"BI", x.String()}
	case float64:
		return []any{"D", value.FormatDouble(x)}
	case float32:
		return []any{"X", "java.lang.Float", formatFloat(x)}
	case value.BigDecimal:
		return []any{"BD", x.Unscaled.String(), float64(x.Scale)}
	case []any:
		out := []any{}
		for _, e := range x {
			out = append(out, typedDump(e))
		}
		return []any{"A", out}
	case *value.Object:
		out := []any{}
		for _, k := range x.Keys() {
			e, _ := x.Get(k)
			out = append(out, []any{k, typedDump(e)})
		}
		return []any{"O", out}
	case KeySet:
		out := []any{}
		for _, k := range x {
			out = append(out, []any{"S", k})
		}
		return []any{"SET", out}
	}
	return []any{"X", fmt.Sprintf("%T", v), fmt.Sprint(v)}
}

func decodeGeneric(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return v
}

func errorDump(err error) oracleError {
	return oracleError{Class: ExceptionClass(err), Msg: err.Error()}
}

// TestDifferentialCorpus replays the Java-observed results of testdata/oracle (Jayway JsonPath 2.9.0).
//
// JSONPATH_ORACLE_CORPUS and JSONPATH_ORACLE_RESULTS can name an external corpus.json/results.json pair (produced by
// testdata/oracle/gen.sh) to replay instead of the embedded one.
func TestDifferentialCorpus(t *testing.T) {
	docsJSON, resultsJSON := []byte(corpusDocs), []byte(corpusResults)
	if c, r := os.Getenv("JSONPATH_ORACLE_CORPUS"), os.Getenv("JSONPATH_ORACLE_RESULTS"); c != "" && r != "" {
		var corpus struct {
			Docs json.RawMessage `json:"docs"`
		}
		cb, err := os.ReadFile(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(cb, &corpus); err != nil {
			t.Fatal(err)
		}
		docsJSON = corpus.Docs
		if resultsJSON, err = os.ReadFile(r); err != nil {
			t.Fatal(err)
		}
	}
	var docs map[string]string
	if err := json.Unmarshal(docsJSON, &docs); err != nil {
		t.Fatal(err)
	}
	var res oracleResults
	if err := json.Unmarshal(resultsJSON, &res); err != nil {
		t.Fatal(err)
	}
	for name, dump := range res.Docs {
		doc, err := jsonsmart.Parse(docs[name])
		if err != nil {
			t.Fatalf("doc %s: %v", name, err)
		}
		if got, want := typedDump(doc), decodeGeneric(t, dump); !reflect.DeepEqual(got, want) {
			t.Fatalf("doc %s parsed differently than in Java:\n got %v\nwant %v", name, got, want)
		}
	}
	failures := 0
	for i, c := range res.Cases {
		label := fmt.Sprintf("#%d doc=%s path=%q", i, c.Doc, c.Path)
		fail := func(format string, args ...any) {
			failures++
			if failures <= 60 {
				t.Errorf(label+": "+format, args...)
			}
		}
		p, err := Compile(c.Path)
		if c.CompileError != nil {
			if err == nil {
				fail("compiled to %s, want %+v", p, *c.CompileError)
			} else if got := errorDump(err); got != *c.CompileError {
				fail("compile error\n got %+v\nwant %+v", got, *c.CompileError)
			}
			continue
		}
		if err != nil {
			fail("compile error %s: %v", ExceptionClass(err), err)
			continue
		}
		if p.String() != c.Compile.String || p.IsDefinite() != c.Compile.Definite {
			fail("compiled %s definite=%v, want %s definite=%v", p, p.IsDefinite(), c.Compile.String, c.Compile.Definite)
		}
		for round := 0; round < 2; round++ {
			doc, err := jsonsmart.Parse(docs[c.Doc])
			if err != nil {
				t.Fatalf("doc %s: %v", c.Doc, err)
			}
			got, err := p.Read(doc)
			if c.ReadError != nil {
				if err == nil {
					fail("read %v, want error %+v", typedDump(got), *c.ReadError)
				} else if g := errorDump(err); g != *c.ReadError {
					fail("read error\n got %+v\nwant %+v", g, *c.ReadError)
				}
				continue
			}
			if err != nil {
				fail("read error %s: %q, want %s", ExceptionClass(err), err, c.Read)
				continue
			}
			if g, w := typedDump(got), decodeGeneric(t, c.Read); !reflect.DeepEqual(g, w) {
				gj, _ := json.Marshal(g)
				fail("read\n got %s\nwant %s", gj, c.Read)
			}
		}
	}
	if failures > 0 {
		t.Errorf("%d of %d corpus cases differ from Java", failures, len(res.Cases))
	}
	t.Logf("%d corpus cases compared", len(res.Cases))
}
