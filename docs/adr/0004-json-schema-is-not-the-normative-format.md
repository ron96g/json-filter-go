<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# 4. JSON Schema is not the normative, language-agnostic format

* Status: accepted
* Date: 2026-12-03

## Context

Instead of porting JSON-Filter to every language, filters could be expressed as JSON Schema and evaluated by any
JSON Schema validator. The experiment in [docs/jsonschema-feasibility.md](../jsonschema-feasibility.md) ran the
conformance suite against a filter-to-schema compiler.

## Decision

* JSON Schema is **not** used to define or execute filter semantics. 74.9 % of the suite's requests agree, but
  number identity, member order, counting over object members, position-from-end, aggregates and cross-instance
  comparisons are provably inexpressible.
* The conformance suite stays the language-agnostic definition; the Go port implements it.
* `spec/schema/filter.schema.json` is kept as an *approximate* syntax schema for tooling.
* The JSON Schema experiment stays in CI with a pinned expected outcome, so improvements and regressions are visible.

## Consequences

* A native implementation per language is needed (Go first).
* A compile-to-JSON-Schema export can be added later for the expressible subset, with the documented differences.
