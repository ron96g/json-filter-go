<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# 1. Language-agnostic conformance suite with an adapter protocol

* Status: accepted
* Date: 2026-12-03

## Context

JSON-Filter is to be ported from Java to Go, and possibly expressed language-independently (JSON Schema). We need
one acceptance and compatibility check that applies to *every* candidate and that is itself proven against the
existing Java implementation. Tests written in JUnit or `go test` would be tied to one language and could not be
shared or compared.

## Decision

* Test cases are **data**: JSON files (`conformance/cases`) with a JSON Schema (`spec/schema/case-file.schema.json`).
* Implementations are driven through an **adapter process** speaking JSON lines over stdin/stdout
  (`spec/protocol.md`). Filters and payloads are sent as raw text.
* The **runner** is a single Python file using only the standard library. It shares no code with any adapter.
* Results are compared in a normalized, implementation-independent model (error codes instead of exception
  classes, filter nodes as JSON instead of pretty-printed text). Native texts are kept as non-normative `detail`.
* Coverage is measured on the adapter process (JaCoCo agent, `go build -cover`), so it reflects what the agnostic
  suite exercises — not what language-specific unit tests do.

## Consequences

* Any language can be checked by writing a small adapter; the suite can be extracted into its own repository.
* Adapters must classify native errors; the classification rules are documented and conservative
  (`UNCLASSIFIED` always fails).
* The JVM starts once per run (batch protocol), keeping a full run at a few seconds.
