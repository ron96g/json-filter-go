<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# Proof: the Go port is compatible with the reference

**Claim.** The Go implementation (`github.com/ron96g/json-filter-go`) behaves like the reference implementation
`telekom/JSON-Filter@ff38a57` for every request of the conformance suite — except the documented deviations
([deviations.md](../deviations.md)) — and the suite exercises every reachable statement of the port.

**Reproduce.**

```sh
./scripts/go-conformance.sh                                 # suite (spec + golden) + coverage proof
go test -race ./...                                         # oracle tests of the ported libraries + binding tests
./scripts/differential.py --reference scripts/java-adapter.sh \
    --candidate build/go/jsonfilter-conformance --seed 1 -n 5000   # random differential test vs. Java
```

All three run in CI.

## 1. Conformance

| | Result |
|---|---|
| Requests | 387 (245 cases) |
| Spec claims + golden record of the reference | **378 pass** |
| Documented deviations (all D1: the reference throws, Go returns an invalid result with the same code) | 9 |
| Failures | 0 |

The golden check compares the **complete** normalized response (build, serialization, validation, evaluation tree,
isValidFilter) with the reference's recording; only native error texts (`detail`) are excluded.

## 2. Coverage of the port by the suite

Coverage is measured on the instrumented adapter binary (`go build -cover`) while the runner executes the suite.

| Package | Role | Suite only | Suite + binding tests |
|---|---|---:|---:|
| `jsonfilter` (root) | port of telekom/JSON-Filter | 316/394 (80.2 %) | **393/394 (99.75 %)** |

The one remaining statement is proven unreachable in [go-unreachable.json](go-unreachable.json) (a defensive branch:
every build error is a `*ParseError`). `scripts/go_coverage.py` fails if the set of missed blocks differs from the
documented set. The binding tests (`binding_test.go`) cover only Go API surface without agnostic meaning: conversion
of Go native values to the Java types, accessors, error helpers and the map-based `IsValidFilterOperator`.

So: **100 % of the reachable statements of the port are covered**, and every statement reachable through the
language-agnostic interface is covered by the agnostic suite.

## 3. The ported libraries

The reference relies on four Java libraries whose behavior is part of JSON-Filter's observable behavior. They were
ported and each port is verified by a **differential oracle**: inputs were run through the original Java library,
the results embedded as test data, and the Go tests require identical results.

| Package | Port of | Oracle corpus | Differences | Unit coverage |
|---|---|---|---:|---:|
| `internal/jsonpath` | Jayway JsonPath 2.9.0 | 6 760 path/document pairs (+ ~97 000 extra fuzz cases during development) | 0 | 93 % |
| `internal/jsonsmart` | json-smart 2.5.1 (permissive parser) | 973 inputs (+ 180 000 random inputs during development) | 0 | 100 % |
| `internal/javaregex` | `java.util.regex` (OpenJDK 21) | 14 195 pattern/input pairs | 0 (2 features rejected, D2) | 86 % |
| `internal/filterdoc` | Jackson 2.17 JSON/YAML (SnakeYAML 2.2) tree reading | 283 documents | 0 (1 case, D3) | 93 % |
| `internal/value` | Java `equals`/`compareTo`, `Double.toString`, `BigDecimal` | JDK-verified tables | 0 | — |

The suite exercises these packages only as far as JSON-Filter uses them (see `go tool covdata percent` in the script
output); their own completeness is established by the oracles.

## 4. Differential testing

`scripts/differential.py` generates random filters (all operators, logic trees, object-valued children, wrong value
types, missing fields, invalid and exotic JsonPaths, regexes, complexity limits, YAML format, programmatic
construction) and random payloads (typed numbers, unicode, nested structures, non-standard JSON), sends them to both
adapters and compares the complete normalized responses.

| Run | Requests | Differences |
|---|---:|---:|
| seeds 1–20 × 5 000 | 100 000 | **0** |
| CI: seeds 1–3 × 5 000 | 15 000 | 0 (enforced) |

About 0.7 % of the generated requests are skipped because they cannot be expressed as API calls in either language:
programmatic construction with an object as expected value or with a non-existent operator name (both adapters
reject them).

The differential test found two incompatibilities that the suite had not covered (both fixed and turned into
conformance cases): `in`/`nin` operators with a `null` list (`construct.null-value-in`) and the propagation of
exceptions through logic operators during validation (`construct.escaping-child`).
