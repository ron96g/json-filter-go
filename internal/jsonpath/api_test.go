// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import (
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/ron96g/json-filter-go/internal/jsonsmart"
)

func mustParse(t *testing.T, s string) any {
	t.Helper()
	v, err := jsonsmart.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestErrorHierarchy(t *testing.T) {
	tests := []struct {
		err                                       error
		class                                     string
		isPathNotFound, isInvalidPath, isJsonPath bool
	}{
		{&PathNotFoundError{Message: "m"}, ClassPathNotFoundException, true, true, true},
		{&InvalidPathError{Message: "m"}, ClassInvalidPathException, false, true, true},
		{&JsonPathError{Message: "m"}, ClassJsonPathException, false, false, true},
		{&InvalidJsonError{Message: "m"}, ClassInvalidJsonException, false, false, true},
		{&InvalidModificationError{Message: "m"}, ClassInvalidModificationException, false, false, true},
		{&JavaError{Class: ClassIllegalArgumentException, Message: "m"}, ClassIllegalArgumentException, false, false, false},
		{errors.New("m"), "", false, false, false},
	}
	for _, tt := range tests {
		if got := ExceptionClass(tt.err); got != tt.class {
			t.Errorf("ExceptionClass(%T) = %q, want %q", tt.err, got, tt.class)
		}
		if tt.err.Error() != "m" {
			t.Errorf("%T.Error() = %q", tt.err, tt.err.Error())
		}
		if IsPathNotFound(tt.err) != tt.isPathNotFound || IsInvalidPath(tt.err) != tt.isInvalidPath ||
			IsJsonPathException(tt.err) != tt.isJsonPath {
			t.Errorf("%T: predicates = %v %v %v", tt.err, IsPathNotFound(tt.err), IsInvalidPath(tt.err), IsJsonPathException(tt.err))
		}
	}
	var ipe *InvalidPathError
	if !errors.As(&PathNotFoundError{Message: "x"}, &ipe) || ipe.Message != "x" {
		t.Error("errors.As(PathNotFoundError, *InvalidPathError) failed")
	}
}

func TestCompileAndReadAPI(t *testing.T) {
	if _, err := Compile("$[x]"); !IsInvalidPath(err) {
		t.Fatalf("Compile($[x]) error = %v", err)
	} else if _, ok := err.(*InvalidPathError); !ok {
		t.Fatalf("Compile error type %T, want *InvalidPathError", err)
	}

	p, err := Compile("a.b")
	if err != nil || p.String() != "$['a']['b']" || !p.IsDefinite() || p.IsFunctionPath() {
		t.Fatalf("Compile(a.b) = %v, %v", p, err)
	}
	doc := mustParse(t, `{"a":{"b":[1,2],"c":3}}`)
	if v, err := p.Read(doc); err != nil || !reflect.DeepEqual(v, []any{int32(1), int32(2)}) {
		t.Fatalf("Read = %#v, %v", v, err)
	}
	if _, err := p.Read(nil); ExceptionClass(err) != ClassIllegalArgumentException || err.Error() != "root can not be null" {
		t.Fatalf("Read(nil) error = %v", err)
	}
	missing, _ := Compile("$.a.x")
	if _, err := missing.Read(doc); !IsPathNotFound(err) {
		t.Fatalf("Read missing error = %v", err)
	}

	keys, _ := Compile("$.a.keys()")
	if v, err := keys.Read(doc); err != nil || !reflect.DeepEqual(v, KeySet{"b", "c"}) {
		t.Fatalf("keys() = %#v, %v", v, err)
	}

	scan, _ := Compile("$..b")
	if v, err := scan.Read(doc); err != nil || !reflect.DeepEqual(v, []any{[]any{int32(1), int32(2)}}) {
		t.Fatalf("$..b = %#v, %v", v, err)
	}
}

// TestAppendDoesNotModifyDocument documents the one intentional deviation: Java's append() modifies the document.
func TestAppendDoesNotModifyDocument(t *testing.T) {
	doc := mustParse(t, `{"a":[1]}`)
	p, _ := Compile("$.a.append(2)")
	v, err := p.Read(doc)
	if err != nil || !reflect.DeepEqual(v, []any{int32(1), int32(2)}) {
		t.Fatalf("append = %#v, %v", v, err)
	}
	if a, _ := doc.(interface{ Get(string) (any, bool) }).Get("a"); !reflect.DeepEqual(a, []any{int32(1)}) {
		t.Fatalf("document modified: %#v", a)
	}
}

// TestConcurrentReads checks that paths whose evaluation mutates compiled state (deep scan, function parameters,
// length()) can be shared between goroutines and give the same result on every Read.
func TestConcurrentReads(t *testing.T) {
	doc := mustParse(t, `{"a":[{"b":1,"c":[1,2]},[{"b":2}],{"b":3}],"n":[1,2,3]}`)
	paths := []string{"$..[0].b", "$.length($.a)", "$.a[*].c.sum($.n[*])", "$.a[*].length($.n)", "$.a[?(@.c.sum() == 3)].b", "$.n[?(@ > $.n.avg())]"}
	for _, s := range paths {
		p, err := Compile(s)
		if err != nil {
			t.Fatal(err)
		}
		want, wantErr := p.Read(doc)
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 20; j++ {
					got, err := p.Read(doc)
					if !reflect.DeepEqual(got, want) || (err == nil) != (wantErr == nil) {
						t.Errorf("%s: got %#v, %v; want %#v, %v", s, got, err, want, wantErr)
						return
					}
				}
			}()
		}
		wg.Wait()
	}
}
