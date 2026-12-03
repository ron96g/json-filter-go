// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package jsonpath

import "errors"

// Java class names of the exceptions raised by Jayway JsonPath and the JDK.
const (
	ClassJsonPathException            = "com.jayway.jsonpath.JsonPathException"
	ClassInvalidPathException         = "com.jayway.jsonpath.InvalidPathException"
	ClassPathNotFoundException        = "com.jayway.jsonpath.PathNotFoundException"
	ClassInvalidJsonException         = "com.jayway.jsonpath.InvalidJsonException"
	ClassInvalidModificationException = "com.jayway.jsonpath.InvalidModificationException"

	ClassIllegalArgumentException        = "java.lang.IllegalArgumentException"
	ClassIllegalStateException           = "java.lang.IllegalStateException"
	ClassNullPointerException            = "java.lang.NullPointerException"
	ClassNumberFormatException           = "java.lang.NumberFormatException"
	ClassIndexOutOfBoundsException       = "java.lang.IndexOutOfBoundsException"
	ClassStringIndexOutOfBoundsException = "java.lang.StringIndexOutOfBoundsException"
	ClassPatternSyntaxException          = "java.util.regex.PatternSyntaxException"
	ClassUnsupportedOperationException   = "java.lang.UnsupportedOperationException"
	classParseException                  = "net.minidev.json.parser.ParseException"
	classLinkedKeySet                    = "java.util.LinkedHashMap$LinkedKeySet"
	classJSONArray                       = "net.minidev.json.JSONArray"
	classLinkedHashMap                   = "java.util.LinkedHashMap"
	classJsonSmartJsonProvider           = "com.jayway.jsonpath.spi.json.JsonSmartJsonProvider"
)

// JsonPathError mirrors com.jayway.jsonpath.JsonPathException (the base of all JsonPath exceptions).
type JsonPathError struct {
	Message string
}

func (e *JsonPathError) Error() string { return e.Message }

// InvalidPathError mirrors com.jayway.jsonpath.InvalidPathException (extends JsonPathException).
type InvalidPathError struct {
	Message string
}

func (e *InvalidPathError) Error() string { return e.Message }

// As lets errors.As(err, **JsonPathError) succeed (InvalidPathException extends JsonPathException).
func (e *InvalidPathError) As(target any) bool {
	if t, ok := target.(**JsonPathError); ok {
		*t = &JsonPathError{Message: e.Message}
		return true
	}
	return false
}

// PathNotFoundError mirrors com.jayway.jsonpath.PathNotFoundException (extends InvalidPathException).
type PathNotFoundError struct {
	Message string
}

func (e *PathNotFoundError) Error() string { return e.Message }

// As lets errors.As(err, **InvalidPathError) and errors.As(err, **JsonPathError) succeed.
func (e *PathNotFoundError) As(target any) bool {
	switch t := target.(type) {
	case **InvalidPathError:
		*t = &InvalidPathError{Message: e.Message}
		return true
	case **JsonPathError:
		*t = &JsonPathError{Message: e.Message}
		return true
	}
	return false
}

// InvalidJsonError mirrors com.jayway.jsonpath.InvalidJsonException (extends JsonPathException).
type InvalidJsonError struct {
	Message string
}

func (e *InvalidJsonError) Error() string { return e.Message }

// As lets errors.As(err, **JsonPathError) succeed.
func (e *InvalidJsonError) As(target any) bool {
	if t, ok := target.(**JsonPathError); ok {
		*t = &JsonPathError{Message: e.Message}
		return true
	}
	return false
}

// InvalidModificationError mirrors com.jayway.jsonpath.InvalidModificationException (extends JsonPathException).
// It is not raised by Read but completes the exception hierarchy.
type InvalidModificationError struct {
	Message string
}

func (e *InvalidModificationError) Error() string { return e.Message }

// As lets errors.As(err, **JsonPathError) succeed.
func (e *InvalidModificationError) As(target any) bool {
	if t, ok := target.(**JsonPathError); ok {
		*t = &JsonPathError{Message: e.Message}
		return true
	}
	return false
}

// JavaError is a JDK runtime exception that escapes Jayway JsonPath unwrapped (e.g. java.lang.IllegalArgumentException
// for a null root document, java.lang.NullPointerException, java.lang.IndexOutOfBoundsException from functions).
type JavaError struct {
	Class   string
	Message string
}

func (e *JavaError) Error() string { return e.Message }

// ExceptionClass returns the fully qualified Java class name of the exception err stands for ("" for foreign errors).
func ExceptionClass(err error) string {
	switch e := err.(type) {
	case *JsonPathError:
		return ClassJsonPathException
	case *InvalidPathError:
		return ClassInvalidPathException
	case *PathNotFoundError:
		return ClassPathNotFoundException
	case *InvalidJsonError:
		return ClassInvalidJsonException
	case *InvalidModificationError:
		return ClassInvalidModificationException
	case *JavaError:
		return e.Class
	}
	return ""
}

// IsPathNotFound reports whether err is a PathNotFoundException.
func IsPathNotFound(err error) bool {
	var e *PathNotFoundError
	return errors.As(err, &e)
}

// IsInvalidPath reports whether err is an InvalidPathException (including PathNotFoundException).
func IsInvalidPath(err error) bool {
	var e *InvalidPathError
	return errors.As(err, &e)
}

// IsJsonPathException reports whether err is any JsonPathException (including all subclasses).
func IsJsonPathException(err error) bool {
	var e *JsonPathError
	return errors.As(err, &e)
}

// javaToStringErr mirrors Throwable.toString(): "<class>: <message>".
func javaToStringErr(err error) string {
	return ExceptionClass(err) + ": " + err.Error()
}

// thrown carries a Java exception through panics so the port can keep Java's throw/catch structure.
type thrown struct {
	err error
}

func throw(err error) {
	panic(thrown{err})
}

// try runs fn and returns the Java exception it threw (nil if none). Other panics are propagated.
func try(fn func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			t, ok := r.(thrown)
			if !ok {
				panic(r)
			}
			err = t.err
		}
	}()
	fn()
	return nil
}

func invalidPath(msg string) error  { return &InvalidPathError{Message: msg} }
func pathNotFound(msg string) error { return &PathNotFoundError{Message: msg} }
func jsonPathErr(msg string) error  { return &JsonPathError{Message: msg} }
func javaErr(class, msg string) error {
	return &JavaError{Class: class, Message: msg}
}

func isInvalidPathErr(err error) bool {
	switch err.(type) {
	case *InvalidPathError, *PathNotFoundError:
		return true
	}
	return false
}

func isPathNotFoundErr(err error) bool {
	_, ok := err.(*PathNotFoundError)
	return ok
}
