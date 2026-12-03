<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# Proof: the conformance suite covers the Java reference

**Claim.** The conformance suite exercises every reachable instruction and branch of the reference implementation
`telekom/JSON-Filter@ff38a577af6c4ef891789163d55d079a89ec842a`, except Java-binding API surface without
language-agnostic meaning, which is covered by binding tests. Every expectation in the suite holds for the reference.

**Reproduce.** `./scripts/java-baseline.sh` (runs in CI on every push).

## Method

1. `adapters/java` compiles the **unmodified** upstream sources (git submodule) in a separate source set, with the
   dependency versions copied verbatim from upstream's `build.gradle`.
2. The runner sends all 378 requests of the 239 cases to the adapter process, which runs with the JaCoCo agent
   restricted to `de.telekom.jsonfilter.*` (adapter classes excluded).
3. JaCoCo reports coverage of the upstream class files only (report: `build/java/coverage-suite-html`).
4. The binding tests (`adapters/java/src/test/java`) run under Gradle's JaCoCo integration (with `-ea`); both
   execution data files are merged (report: `build/java/coverage-merged-html`).
5. `scripts/jacoco_summary.py --unreachable docs/proofs/java-unreachable.json` lists every missed line/branch and
   **fails unless the set of missed items is exactly the set of documented unreachable items** — an undocumented
   miss or a stale proof breaks the build.

## Result

| Counter     | Suite only        | Suite + binding tests | Missed after merge                   |
|-------------|-------------------|-----------------------|--------------------------------------|
| Instruction | 1425/1460 (97.6 %) | 1454/1460 (99.6 %)   | 6 — all proven unreachable            |
| Branch      | 85/89 (95.5 %)    | 86/89 (96.6 %)        | 3 — all proven unreachable            |
| Line        | 322/331 (97.3 %)  | 330/331 (99.7 %)      | 1 — proven unreachable                |
| Method      | 90/94             | 94/94 (100 %)         | 0                                    |
| Class       | 24/24             | 24/24 (100 %)         | 0                                    |

Spec check: 378/378 requests pass. Golden check (replay against the committed recording): 378/378, i.e. the
reference is deterministic for the suite.

### What only the binding tests cover

| Item | Why it is not part of the agnostic suite |
|------|------------------------------------------|
| `new Validator()` (implicit constructor) | `Validator` is a static utility; instantiating it has no behavior. |
| `OperatorDeserializer(Class<?>, int)` | Constructor overload, equivalent to `OperatorDeserializer(int)` which the suite uses. |
| `EvaluationResult.empty()` | Public factory never used by the library. |
| `EvaluationResult.toString()` incl. its error path | Java string representation (Jackson YAML). |
| evaluated branch of `assert op != null` | Only exists with `-ea`; behavior is identical. |

### What is unreachable

Four items, proven in [java-unreachable.json](java-unreachable.json):

1. `OperatorDeserializer.java:75` — `opPair.getLeft() == null` is impossible: `LogicOperator.instantiate` always
   returns a new instance.
2. `OperatorDeserializer.java:114` — `assert op != null` cannot fail: `ComparisonOperator.instantiate` always
   returns a new instance.
3. `EvaluationResult.java:106` — the implicit `default` of the switch over `LogicOperatorEnum` (two constants, two
   cases).
4. `EvaluationResult.java:120` — `return null`, reachable only through 3.

Hence: **100 % of the reachable code is covered**, and the agnostic suite alone covers all reachable code except
the five Java-only items above.

## Valid and invalid paths

The suite deliberately covers both outcomes for every operation (tags `valid` / `invalid`):

| Operation | valid outcomes | invalid outcomes |
|-----------|----------------|------------------|
| parse | all operators, nesting, YAML/JSON, value types, case-insensitive names | all 8 parser messages, syntax errors, runtime type errors, complexity (both detection points) |
| validate | parsed and constructed trees | invalid path/regex, invalid children, escaping exception |
| evaluate | match and non-match for all 13 operators | `PATH_NOT_FOUND`, `NO_SINGLE_VALUE`, `TYPE_MISMATCH`, `INVALID_PAYLOAD`, `INVALID_PATH`, `INVALID_REGEX`, `NULL_EXPECTED_VALUE` |
| isValidFilter | valid documents | every build error, escaping exceptions, non-object input |
| serialize | canonical forms, number kinds | empty logic operators (no output) |
