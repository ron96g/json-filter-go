<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# JSON-Filter behavior specification

This document specifies the observable behavior of JSON-Filter as implemented by the reference implementation
[`telekom/JSON-Filter`](https://github.com/telekom/JSON-Filter) at commit
`ff38a577af6c4ef891789163d55d079a89ec842a` (pinned as `upstream/JSON-Filter`).

**Every rule below is backed by conformance cases** (ids in brackets, see `conformance/cases`). The cases are
checked against the reference implementation in CI; this document can therefore not silently drift from the
reference. Behavior marked *quirk* is surprising but is the reference behavior and part of the contract.
Behavior marked *implementation-defined* is recorded but not required (see [deviations](#deviations)).

Terminology follows the [protocol](protocol.md): *build* (parse or construct), *serialize*, *validate*,
*evaluate*, *isValidFilter*; error codes are listed there.

## 1. Filter documents

1.1 A filter is a tree of **operator nodes**. An operator node is a JSON/YAML object whose **first key** names the
operator. Further keys are ignored [`structure.first-key-wins`]; if the first key is not an operator the node is
rejected even if a later key is one [`structure.first-key-unknown`]. *quirk*

1.2 Operator names are matched after Unicode upper-casing, i.e. case-insensitively [`structure.operator-names-case-insensitive`],
including Unicode mappings such as `ı` (U+0131) → `I` [`structure.operator-name-dotless-i`]. Only these names exist:

| Name  | Kind       | Descriptive name (`operatorName`) |
|-------|------------|-----------------------------------|
| `and` | logic      | `and`                             |
| `or`  | logic      | `or`                              |
| `eq`  | comparison | `equal`                           |
| `ne`  | comparison | `not equal`                       |
| `rx`  | comparison | `regex`                           |
| `lt`  | comparison | `less than`                       |
| `le`  | comparison | `less or equal`                   |
| `gt`  | comparison | `greater than`                    |
| `ge`  | comparison | `greater or equal`                |
| `in`  | comparison | `in`                              |
| `nin` | comparison | `nin`                             |
| `ct`  | comparison | `contains`                        |
| `nct` | comparison | `not contains`                    |

Descriptive names are not accepted as operator names [`structure.enum-name-is-not-operator`].

1.3 Unknown first key → `UNKNOWN_OPERATOR`, message `Operator <NAME> is no valid operator` with the upper-cased
name, node = the operator node [`structure.unknown-operator*`].

1.4 A node without keys (empty object, array, scalar) → `NO_OPERATOR`, message `Could not find field name`
[`structure.empty-object`, `structure.child-*`, `structure.root-array`, `structure.root-string`].

1.5 A document that is JSON `null` builds **no filter and no error** (`build.null`) [`structure.root-null`]. *quirk*

1.6 Malformed JSON/YAML → `SYNTAX_ERROR` [`structure.*-syntax-error`]. Content after the first JSON document is
ignored [`structure.json-trailing-content`]. *quirk*

1.7 YAML documents are supported, including flow style [`structure.yaml-flow-style`]. Plain scalars are typed with
YAML 1.1 rules as implemented by Jackson 2.17 [`values.yaml-scalar-kinds`]:
`true/false/yes/no/on/off` are booleans; `0x1F` (hex), `017` (octal) and `1_000` are integers; `0o17`, `~x` and
timestamps are strings; `~`/empty are null. `.inf`/`.nan` are rejected as `SYNTAX_ERROR`
[`values.yaml-special-float-*`]. `!!binary` scalars have type `BINARY` [`values.binary-*`].

## 2. Logic operators

2.1 `and`/`or` take an array of operator nodes. *quirk*: the value is iterated as a JSON container — an object's
**values** become children [`structure.logic-with-object*`]; a scalar or `null` yields **no** children
[`structure.logic-with-string`, `structure.logic-with-null`].

2.2 An `and` without children always matches; an `or` without children never matches [`structure.and-empty`,
`structure.or-empty`].

## 3. Comparison operators

3.1 The body must contain `field` (checked first) and `value`, otherwise `MISSING_FIELD` / `MISSING_VALUE` with the
messages `Mandatory field "field" not set` / `Mandatory field "value" not set` and node = the whole operator node
[`values.missing-*`, `values.body-is-*`]. Additional keys are ignored [`values.extra-keys-ignored`].

3.2 `value` may be a string, number, boolean or an array (nested arrays allowed) of those
[`values.upstream-validTypeTest`, `values.nested-array-valid`]. `null`/object/binary → `INVALID_VALUE_TYPE` with
message `Cannot use value of type <NULL|OBJECT|BINARY>` and node = the value [`values.null-value`,
`values.object-value`, `values.binary-value`]. An array containing such an item at any depth →
`INVALID_ARRAY_ITEM`, message `Invalid type in array`, node = the outermost array [`values.*-in-array`,
`values.nested-array`].

3.3 Value typing (JSON filters, Jackson): integers fitting 32 bit → *int32*, 64 bit → *int64*, larger →
*bigint*; numbers with fraction or exponent → *double* (IEEE 754; out of range → infinity)
[`values.json-number-kinds`]. Serialization writes doubles with a fraction (`1.0`), infinities as the strings
`"Infinity"`/`"-Infinity"`.

3.4 `field` is a Jayway JsonPath (2.9.0). It is validated at build time; an invalid path →
`INVALID_PATH`, message `Operator of type <descriptive name> was created, but is not valid`, node = the operator body
[`validation.path-*`]. A non-string `field` counts as a missing path → `INVALID_PATH` [`values.field-is-*`].
Paths not starting with `$` or `@` get an implicit `$.` prefix [`validation.path-without-root`]; leading whitespace
therefore makes a path invalid while trailing whitespace is trimmed [`validation.path-leading-whitespace`,
`validation.path-trailing-whitespace`]. *quirk*

3.5 For `rx` the path is validated first, then the regex (Java `java.util.regex` dialect); an invalid regex →
`INVALID_REGEX` [`validation.regex-*`]. A non-string regex → `RUNTIME_TYPE_ERROR` [`validation.regex-not-string`,
`validation.regex-array`].

3.6 `in`/`nin` require an array value; anything else → `RUNTIME_TYPE_ERROR` [`validation.in-not-list`,
`validation.nin-not-list`]. Empty arrays are allowed [`validation.in-empty-list`].

## 4. Complexity

4.1 The complexity of a filter is its number of operator nodes (logic and comparison, empty logic operators count
1). The default limit is 42; a configurable limit may be passed [`complexity.*`].

4.2 The check happens (a) when entering a node whose preceding operators already exceed the limit — the node is
reported, and it is reported before its own validity is checked [`complexity.default-45-mid-parse`,
`complexity.checked-before-operator-validity`]; (b) after parsing the whole tree — the root is reported
[`complexity.default-43-final-check`]. Errors in children found before (a) triggers take precedence
[`complexity.invalid-child-before-limit`]. Message: `Complexity of the filter exceeds the allowed complexity of <limit>`.

## 5. Serialization

5.1 Operators serialize as `{"<lower-case name>": {"field": …, "value": …}}` and `{"and"|"or": [ … ]}`
[`structure.all-operators`, `structure.operator-names-case-insensitive`].

5.2 *quirk*: a logic operator **without children serializes to nothing**. As a child it disappears from its parent's
array; as the root the output is empty [`structure.and-empty`, `structure.nested-empty-logic-serialization`].
Round-tripping such a filter changes its meaning.

## 6. Evaluation

6.1 Evaluation never fails; it returns a result tree (see protocol). Every child of a logic operator is evaluated
(no short circuit) [`logic.and#both-fail`].

6.2 **Logic results**: a matching `and`/`or` has `causeDescription` `""`, carries its operator and **no children**.
A failing one has the cause `Not all child-operators matched.` / `No child-operator matched.`, **no operator** and
all child results [`logic.*`].

6.3 **Comparison results**: success → cause `""`. Failure → the operator specific cause:

| Operator | Cause on failure                                             |
|----------|--------------------------------------------------------------|
| `eq`     | `Actual value did not equal expected value.`                 |
| `ne`     | `Actual value was equal to unexpected value.`                |
| `rx`     | `Actual value did not match regex.`                          |
| `lt`     | `Actual value was not less than expected value` (no period)  |
| `le`     | `Actual value was not less or equal than expected value.`    |
| `gt`     | `Actual value was not greater than expected value.`          |
| `ge`     | `Actual value was not greater or equal to expected value.`   |
| `in`     | `Actual value was not in expected values.`                   |
| `nin`    | `Actual value was in expected values.`                       |
| `ct`     | `Actual value did not contain expected value.`               |
| `nct`    | `Actual value did contain expected value.`                   |

On an exception the result does not match and carries the exception (cause text
`An exception occurred during the evaluation: \n<text>`).

6.4 **Actual values.** The path is evaluated against the payload with Jayway JsonPath defaults. The resulting
*actual values* are:

* a comparable scalar (string, number, boolean) → that value;
* an array (a definite path to an array or the result list of an indefinite path) → its elements, with array
  elements flattened **one** level, keeping only comparable scalars [`eq.string#*-array*`, `ct.array#nested`,
  `ct.array#double-nested`, `path.nested-arrays-flattened`];
* `null` or an object → no values [`eq.string#null`, `eq.string#object`, `path.object-value`].

A definite path that does not exist raises `PATH_NOT_FOUND` [`eq.string#missing`, `path.property-on-*`,
`path.missing-*`, `path.index-out-of-bounds`]; an indefinite path (deep scan, wildcard, filter, slice, union)
without results yields no values [`ct.deep-scan#not-found`, `path.filter-no-match`].

6.5 **Single-value operators** (`eq`, `ne`, `rx`, `lt`, `le`, `gt`, `ge`, `in`, `nin`) require exactly one actual
value, otherwise `NO_SINGLE_VALUE` with message
`The evaluation of "<field>" did not return a single value. Expected 1 value, got <n>.`. The value is resolved
even when the result would not depend on it (`in` with `[]`) [`in.empty#missing-still-raises`].

6.6 **Equality** is typed: values are equal only if they have the same type and value. Types are *string*,
*boolean*, *int32*, *int64*, *bigint*, *double*, *bigdecimal*. Hence `1` ≠ `1.0` ≠ `"1"` ≠ `true`
[`eq.int`, `eq.double`, `in.typed`, `ct.typed`], `0.0` ≠ `-0.0` [`numbers.negative-zero-equality`]. An array
`value` never equals an actual value [`eq.array-value`, `ct.array-value`, `in.nested-list`].

* `eq`: actual = value. `ne`: actual ≠ value (a type mismatch matches) [`ne.*`].
* `in`: actual equals one of the values; `nin`: none [`in.*`, `nin.*`].
* `ct`: any actual value equals the value (zero values: no match); `nct`: none (zero values: match)
  [`ct.*`, `nct.*`]. Exceptions (e.g. a missing definite path) make **both** fail [`nct.array#missing`]. *quirk*

6.7 **Ordering** (`lt`, `le`, `gt`, `ge`) requires actual and value to be of the *same* type, otherwise
`TYPE_MISMATCH` (int32 vs. int64, int vs. double, number vs. string, array values) [`order.*`]. Strings compare by
UTF-16 code units [`order.string-utf16`], booleans `false < true` [`order.bool`], doubles by
`Double.compareTo` (`-0.0 < 0.0`) [`order.zero-sign`].

6.8 **Regex** (`rx`): the actual value must be a string (else `TYPE_MISMATCH`) and must match the **whole** pattern
in the Java regex dialect: possessive quantifiers, atomic groups, look-around, back references, `\Q…\E`,
class intersections, `\p{Alpha}`, `\p{javaLowerCase}`, `\h`, inline flags; `.` excludes `\n \r \u0085 \u2028
\u2029`; `\d` and `\w` are ASCII-only and `(?i)` folds ASCII only unless `(?u)` is given [`rx.*`].

6.9 **Payload numbers** (json-smart, permissive): integers are typed by value like filter values; a number with
fraction/exponent is a *double* if its literal has at most 18 characters, otherwise a *bigdecimal*
[`numbers.decimal-literal-length`, `numbers.high-precision`]. Hence long decimal literals never equal a filter
value. *quirk*

6.10 **Payload documents.** A `null` document, empty or invalid text → `INVALID_PAYLOAD`
[`payload.invalid`, `payload.scalars#null-document`], also when json-smart fails with a number format error
[`payload.number-format`]. Non-object documents are valid documents [`payload.scalars`, `path.root-array-*`].

6.11 **Path functions** that cannot compute a value (e.g. `sum()` of an empty array, `avg()` of strings) →
`JSONPATH_ERROR` [`path.function-error`].

## 7. Programmatic construction

7.1 Operators built through the programmatic API are not validated. `validate` reports invalid paths/regexes
(`INVALID_PATH`, `INVALID_REGEX`) and, for logic operators, `CHILDREN_INVALID` with message
`One or more children are not valid` [`construct.*`]. Evaluating such operators yields the corresponding
exception. Validating an `rx` with a non-string regex throws (`escaped`) [`construct.regex-not-string`].
A `null` expected value never equals anything and makes `ct`/`nct`/ordering/`rx` raise `NULL_EXPECTED_VALUE`
[`construct.null-value-*`]. `in`/`nin` accept a `null` list; evaluating them raises `NULL_EXPECTED_VALUE` even
before the field is resolved [`construct.null-value-in`].

7.2 `validate` stops at the first invalid child [`construct.short-circuit-validation`]. An exception thrown while
validating a child (non-string or `null` regex) propagates through all enclosing logic operators (`escaped`)
[`construct.escaping-child`, `construct.null-value-rx`]. *quirk*

## 8. isValidFilter

8.1 `isValidFilter(document)` is valid iff building the document succeeds; the error is the build error. Errors that
escape the parser as unchecked exceptions (`RUNTIME_TYPE_ERROR`) escape `isValidFilter` as well (`escaped`)
[`validation.regex-not-string`, `validation.in-not-list`]. *quirk*

## Deviations

<a name="deviations"></a>
Implementations other than the reference may deviate only where a case lists a deviation for them, with a reason.
The deviations of the Go port are described in [docs/deviations.md](../docs/deviations.md).
Cases tagged `implementation-defined` cover non-standard payload JSON accepted by json-smart's permissive parser
(single quotes, unquoted keys, trailing commas/garbage, leading zeros, blank input) [`payload.lenient`,
`payload.invalid#whitespace`].
