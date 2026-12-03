<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# Findings

Expectations in the conformance suite were written from reading the reference sources *before* executing them. This
log records every expectation that the reference implementation did **not** confirm and how it was resolved. It
shows that the suite was confirmed by the oracle rather than copied from it.

Out of 378 requests, 10 initial expectations were wrong:

| # | Case | Expected | Reference behavior | Resolution |
|---|------|----------|--------------------|------------|
| 1 | `values.yaml-scalar-kinds` | YAML `.inf`, `-.Inf`, `.nan` parse as double infinity/NaN | Jackson YAML 2.17 rejects them: `Malformed numeric value '.inf'` | Moved to `values.yaml-special-float-*` expecting `SYNTAX_ERROR` |
| 2 | `values.yaml-scalar-kinds` | `yes`, `no`, `on` stay strings | YAML 1.1 booleans: `yes`→`true`, `no`→`false`, `on`→`true` (also `off`→`false`) | Expectation corrected; relevant for ports using YAML 1.2 parsers |
| 3 | `values.binary-in-array` | `INVALID_ARRAY_ITEM` | `SYNTAX_ERROR` — **case authoring error**: the shortened base64 text lacked padding | Case now uses the complete upstream fixture |
| 4 | `validation.path-leading-whitespace` | surrounding whitespace in `field` is trimmed | Leading whitespace: `$.` is prefixed before trimming → `INVALID_PATH` (`Could not parse token starting at position 2`); trailing whitespace is trimmed | Split into leading/trailing cases |
| 5 | `numbers.high-precision` | a long decimal payload literal parses as double | json-smart returns `BigDecimal` for float literals longer than 18 characters; never equal to a filter double, ordering → `TYPE_MISMATCH` | Expectation corrected; boundary cases `numbers.decimal-literal-length` added |
| 6 | `payload.invalid#whitespace` | `INVALID_PAYLOAD` | json-smart reads blank input as a string → `PATH_NOT_FOUND` | Expectation corrected, tagged implementation-defined |
| 7 | `payload.scalars#null-document` | `PATH_NOT_FOUND` | Jayway raises `json can not be null` → `INVALID_PAYLOAD` | Expectation corrected |
| 8 | `payload.lenient#trailing-garbage` | `INVALID_PAYLOAD` | json-smart (permissive) ignores trailing content | Expectation corrected, implementation-defined |
| 9 | `payload.lenient#leading-zero` | `INVALID_PAYLOAD` | json-smart (permissive) accepts `01` as `1` | Expectation corrected, implementation-defined |
| 10 | `construct.null-value-gt` | exception text `null` | JDK 21 "helpful NullPointerException" text (`Cannot read field "value" because "anotherInteger" is null`) | Java adapter classification extended (`NULL_EXPECTED_VALUE`) |

## Behavior worth knowing (confirmed as predicted)

These were predicted from the source and confirmed; they are part of the contract (see [SPEC](../spec/SPEC.md)):

* Only the first key of an operator object counts; later keys are ignored.
* `and`/`or` iterate over object *values*; scalars/null mean "no children"; an empty `and` always matches.
* Empty logic operators vanish on serialization, so a round trip can change a filter's meaning.
* A `null` filter document parses to "no filter" without error.
* `rx` with a non-string value and `in`/`nin` with a non-array value escape the parser (and `Validator`) as unchecked
  `ClassCastException`s.
* Equality is typed (`1` ≠ `1.0`, `0.0` ≠ `-0.0`); ordering across numeric types (int32 vs int64!) fails.
* String ordering uses UTF-16 code units; booleans are ordered; `-0.0 < 0.0`.
* `eq` treats a one-element array as its element; arrays are flattened exactly one level.
* `ne`, `nin` and `nct` do **not** match when the field is missing (definite path) — the lookup raises.
* `EvaluationResult.toString()` of an empty logic operator returns `invalid EvaluationResult`.
