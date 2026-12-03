<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# Deviations of the Go port from the reference

The Go port reproduces the reference implementation (`telekom/JSON-Filter@ff38a57`) exactly — including its
quirks — except for the deviations below. Each one is deliberate, documented here, and pinned by tests, so that a
change in either direction is noticed.

| Id | Area | Reference (Java) | Go port | Pinned by |
|----|------|------------------|---------|-----------|
| D1 | unchecked exceptions | throws | returns an invalid result with the same error code | conformance deviations, differential test |
| D2 | regex `\N{…}`, `\X` | supported | rejected at compile time | `internal/javaregex` oracle test |
| D3 | YAML alias to an undefined anchor | anchor name as string | syntax error | `internal/filterdoc` oracle test |
| D4 | JSON float literals > 1000 characters | Jackson limit (position-dependent) | accepted | — |
| D5 | JsonPath `append()` | mutates the payload document | does not mutate | `internal/jsonpath` oracle test |

## D1 Escaped unchecked exceptions

<a name="d1-escaped-unchecked-exceptions"></a>
For a few inputs the reference does not return a result but lets an unchecked exception escape:

* `isValidFilterOperator` with an `rx` value that is not a string, or an `in`/`nin` value that is not an array
  (`ClassCastException`),
* `Operator.validate()` of an `rx` operator built through the API with a non-string (`ClassCastException`) or
  `null` (`NullPointerException`) value — the exception also propagates through enclosing `and`/`or` operators.

Throwing is a programming error in the reference, not a contract. Go does not panic: it returns
`ValidationResult{Valid: false}` with the code the reference's exception maps to (`RUNTIME_TYPE_ERROR` /
`NULL_EXPECTED_VALUE`) and, like the propagating exception, passes it through logic operators unchanged.
Parsing is not affected: in both implementations such filters fail with `RUNTIME_TYPE_ERROR`.

Cases: `validation.regex-not-string`, `validation.regex-array`, `validation.in-not-list`, `validation.nin-not-list`,
`construct.regex-not-string`, `construct.null-value-rx`, `construct.escaping-child`.

## D2 Java regex features needing large Unicode tables

`\N{CHARACTER NAME}` and the grapheme cluster matcher `\X` require the Unicode character name list and grapheme
break properties, which the Go standard library does not provide. Patterns using them are **rejected** (fail closed:
the filter does not parse) instead of being matched differently. All other `java.util.regex` syntax and semantics are
reproduced; see `internal/javaregex/testdata/java-oracle.json` (14 195 pattern/input pairs, identical results and
error messages).

## D3 YAML aliases to undefined anchors

Jackson does not resolve YAML aliases: `*name` becomes the string `"name"`. The Go YAML library resolves aliases
while building its node tree and rejects aliases whose anchor is not defined. Aliases to *defined* anchors behave like
the reference (they become the anchor name). Using aliases in filter documents has no meaningful use.

## D4 Very long float literals in JSON filters

Jackson limits numbers to 1000 characters; for floating point literals the effective limit depends on how the parser
buffered the input (root value vs. nested value). The Go port applies the limit to integers exactly and accepts long
float literals.

## D5 JsonPath `append()`

Jayway's `append()` path function adds to the array inside the payload document. Go returns a new array and leaves
the document unchanged. Evaluating a JSON-Filter operator parses the payload anew for every evaluation in the
reference, so the mutation is not observable through JSON-Filter; the Go JsonPath port nevertheless emulates its effect
on later parameter evaluation within one read (see `internal/jsonpath`).

## API differences (not behavior)

* `IsValidFilterOperator(map[string]any)`: Go maps are unordered, so keys are processed in sorted order. Use
  `IsValidFilter`/`IsValidFilterYAML` with the document text when key order matters (first-key semantics).
* `Parse` returns `(nil, nil)` for a JSON `null` document, mirroring the reference's `null` operator.
* `EvaluationResult.String()`/`toString()` (Jackson YAML representation) has no Go counterpart; use `Serialize` for
  operators.
