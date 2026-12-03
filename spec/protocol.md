<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# Adapter protocol

The conformance suite talks to an implementation exclusively through an **adapter**: an executable that reads
requests from `stdin` and writes responses to `stdout`, one JSON document per line (UTF-8, `\n` separated).
The runner (`conformance/runner/run.py`) and the adapters share no code.

```
run.py ── JSON lines ──▶ adapter (java | go | jsonschema | …) ──▶ implementation under test
       ◀── JSON lines ──
```

Rules:

* Request lines contain only ASCII (the runner escapes all other characters), so no line terminator other than
  `\n` (e.g. U+2028) can occur. Adapters should still split on `\n` only.
* Exactly one response line per request line, in the same order, echoing `id`.
* Anything that is not a protocol message (logging, warnings) must go to `stderr`.
* The adapter must not crash on a request; unexpected adapter failures are reported as
  `{"id": …, "adapterError": "<text>"}` and count as errors.
* An adapter that cannot answer a request (partial implementations, e.g. the JSON Schema experiment) answers
  `{"id": …, "unsupported": "<reason>"}`.

## Handshake

The first request is always `{"id": "$hello", "hello": true}`. The response describes the implementation:

```json
{"id": "$hello", "implementation": {"name": "…", "language": "…", "…": "…"}}
```

## Request

| Field           | Type                                        | Meaning                                                                                                                                                  |
|-----------------|---------------------------------------------|----------------------------------------------------------------------------------------------------------------------------------------------------------|
| `id`            | string                                      | Request id (`<case id>` or `<case id>#<payload name>`).                                                                                                  |
| `filter`        | `{"format": "json"\|"yaml", "text": string}` | Build the filter by **parsing** this document (the deserializer path).                                                                                   |
| `construct`     | JSON value                                  | Alternative to `filter`: build the filter through the **programmatic API** (no parse-time validation). Same shape as a filter document; first key = operator. |
| `maxComplexity` | integer                                     | Optional complexity limit for parsing (default 42).                                                                                                      |
| `ops`           | array of strings                            | Operations to run after building: `serialize`, `validate`, `evaluate`, `isValidFilter`.                                                                  |
| `payload`       | string                                      | Raw payload document for `evaluate` (passed to the implementation verbatim).                                                                             |

The filter/payload are passed as **raw text** so that key order, number spelling and non-standard documents reach
the implementation unchanged.

## Response

```json
{
  "id": "…",
  "build":         {"ok": true} | {"ok": true, "null": true} | {"ok": false, "error": Error},
  "serialize":     {"ok": true, "value": JSON} | {"ok": true, "empty": true} | {"ok": false, "error": Error},
  "validate":      {"valid": true} | {"valid": false, "operator": string, "error": Error} | {"valid": null, "escaped": true, "error": Error},
  "evaluate":      Node,
  "isValidFilter": {"valid": true} | {"valid": false, "error": Error} | {"valid": null, "escaped": true, "error": Error} | {"skipped": string}
}
```

* `build` is always present. Operations after a failed build (or a `null` filter) are omitted.
* `serialize` — the canonical form produced by the serializer, as JSON. `empty` means the serializer produced no
  output at all (empty logic operators).
* `validate` — the result of validating the built operator tree (`Operator.validate()`).
  `operator` is the descriptive operator name (`"equal"`, `"and"`, …).
* `isValidFilter` — the result of the stand-alone validity check on the filter document (`Validator.isValidFilterOperator`).
  `skipped` if the document is not an object.
* `escaped: true` — the reference implementation threw an unchecked exception instead of returning a result.

### Evaluation result node

```json
{
  "operatorName": "equal",
  "match": false,
  "causeDescription": "Actual value did not equal expected value." | "" | null,
  "exception": null | Error,
  "operator": JSON | "<empty>" | null,
  "childOperators": [Node, …] | null
}
```

If the evaluation of a comparison failed with an exception, `causeDescription` is `null` and `exception` carries the
normalized error (the native cause text is kept in `exception.detail`). `operator` is the serialized operator of the
node, `"<empty>"` if the serializer produced no output and `null` if the result carries no operator.

### Error

```json
{"code": "…", "message": "…", "operator": "…", "node": JSON, "detail": "…"}
```

| Field      | Normative | Meaning                                                                                       |
|------------|-----------|-----------------------------------------------------------------------------------------------|
| `code`     | yes       | Error classification, see below.                                                              |
| `message`  | yes       | Library-defined message text (only present when the text is defined by JSON-Filter itself).  |
| `operator` | yes       | Descriptive name of the operator whose validation failed.                                     |
| `node`     | yes       | The filter node the error refers to, as JSON.                                                 |
| `detail`   | **no**    | Native text of the underlying exception. Recorded for audit, never compared.                  |

### Error codes

| Code                   | Where                         | Meaning                                                                                     |
|------------------------|-------------------------------|---------------------------------------------------------------------------------------------|
| `SYNTAX_ERROR`         | build                         | The filter document is not well-formed JSON/YAML.                                           |
| `NO_OPERATOR`          | build                         | An operator node has no keys (empty object, array, scalar).                                 |
| `UNKNOWN_OPERATOR`     | build                         | The first key of an operator node is not an operator.                                       |
| `MISSING_FIELD`        | build                         | A comparison operator has no `field`.                                                       |
| `MISSING_VALUE`        | build                         | A comparison operator has no `value`.                                                       |
| `INVALID_VALUE_TYPE`   | build                         | `value` is null, an object or a YAML binary.                                                |
| `INVALID_ARRAY_ITEM`   | build                         | An array `value` contains a null, object or binary item (at any depth).                     |
| `INVALID_PATH`         | build, validate, evaluate     | `field` is not a valid JSON path.                                                           |
| `INVALID_REGEX`        | build, validate, evaluate     | The `rx` value is not a valid regular expression.                                           |
| `COMPLEXITY_EXCEEDED`  | build                         | The filter has more operators than allowed.                                                 |
| `RUNTIME_TYPE_ERROR`   | build, validate, isValidFilter | The value has a type the operator cannot handle (`rx` with a non-string, `in`/`nin` with a non-array). |
| `CHILDREN_INVALID`     | validate                      | A logic operator has at least one invalid child.                                            |
| `NO_SINGLE_VALUE`      | evaluate                      | An operator requiring one actual value found 0 or ≥ 2.                                      |
| `PATH_NOT_FOUND`       | evaluate                      | A definite JSON path does not exist in the payload.                                         |
| `INVALID_PAYLOAD`      | evaluate                      | The payload cannot be read as a document.                                                   |
| `TYPE_MISMATCH`        | evaluate                      | The actual and expected value cannot be compared (e.g. int vs. double, number vs. string). |
| `NULL_EXPECTED_VALUE`  | evaluate                      | A programmatically built operator has a `null` expected value.                              |
| `JSONPATH_ERROR`       | evaluate                      | Any other JsonPath evaluation error (e.g. a path function applied to unsuitable values).    |
| `SERIALIZATION_ERROR`  | serialize                     | The serializer failed.                                                                      |
| `UNCLASSIFIED`         | any                           | The adapter could not classify the error. Never expected; always a failure.                 |

## How the Java adapter classifies errors

The reference implementation reports errors as text only. `adapters/java` maps them without changing behavior:

* Parser errors: the `OperatorParsingException` text (`Error: <message>\nNode:\n<pretty JSON>`) is split; the node is
  parsed back into JSON; the message is matched against the eight message templates of `OperatorDeserializer`.
  `ObjectMapper.readValue(String)` wraps the exception (without cause) as `Unexpected IOException (of type …)`; the
  prefix is removed.
* Validation errors: the operator's path (and, for `rx`, the regex) is compiled again; the error is `INVALID_PATH`
  or `INVALID_REGEX` only if the re-compilation fails with *exactly* the reported message.
* Evaluation errors: `NO_SINGLE_VALUE` is matched by its message template. Otherwise the JsonPath lookup (and for
  `rx` the regex compilation) is executed again and the exception class is mapped, again only if its message is
  identical to the reported one. `ClassCastException` texts become `TYPE_MISMATCH`.
* Anything else becomes `UNCLASSIFIED`, which always fails the suite.
