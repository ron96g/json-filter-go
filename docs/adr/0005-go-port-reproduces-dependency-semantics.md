<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# 5. Go port: port the dependencies' behavior, verify each with an oracle

* Status: accepted
* Date: 2026-12-03

## Context

Large parts of JSON-Filter's observable behavior come from its Java dependencies, not from JSON-Filter's own code:
Jayway JsonPath (path syntax, definite/indefinite semantics, filters, functions), json-smart (permissive payload
parsing and number typing), `java.util.regex` (regex dialect), Jackson (filter document typing, YAML 1.1) and Java's
`equals`/`compareTo` (typed equality and ordering). Off-the-shelf Go libraries implement different semantics (RFC 9535
JsonPath, RE2, YAML 1.2, `encoding/json`), each of which changes results of the conformance suite.

## Decision

* The Go port consists of the JSON-Filter core (root package, a line-by-line port of `de.telekom.jsonfilter`) and
  internal ports of the relevant dependency behavior: `internal/jsonpath`, `internal/jsonsmart`,
  `internal/javaregex` (a translator of Java patterns to the backtracking engine regexp2), `internal/filterdoc`
  (Jackson tree reading incl. SnakeYAML's YAML 1.1 resolver on top of go.yaml.in/yaml/v3) and `internal/value`
  (typed values with Java semantics).
* Every dependency port is verified by an embedded **oracle corpus** recorded from the original Java library; the
  generators are kept with the tests (`testdata/`) so the corpora can be regenerated.
* The core is verified by the conformance suite (spec + golden) with coverage measured through the suite, and by a
  randomized **differential test** against the Java reference.
* Behavior where the reference throws unchecked exceptions is mapped to regular results (deviation D1); everything
  else is reproduced, quirks included.

## Consequences

* Users get the same results in Go as in Java, including number typing and Java regex syntax.
* The internal packages are larger than the core; they are not exported, so their API can change freely.
* Upgrading a dependency version in the reference requires regenerating the corresponding oracle and the golden
  record; differences then show up as test failures.
