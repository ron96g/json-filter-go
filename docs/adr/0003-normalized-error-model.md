<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# 3. Normalized error model

* Status: accepted
* Date: 2026-12-03

## Context

The reference reports problems as text: exception messages of Jackson, Jayway JsonPath, `java.util.regex` and the JVM
(`class java.lang.Integer cannot be cast to class java.lang.String …`). Requiring other implementations to reproduce
these texts would force them to emulate the JVM; ignoring errors would hide incompatibilities.

## Decision

Errors are compared as `{code, message, operator, node}`:

* `code` classifies the failure (see `spec/protocol.md`).
* `message` is compared only where JSON-Filter itself defines the text (parser messages, complexity, single-value
  messages, cause descriptions).
* `node` is the offending filter node as JSON (parsed back from the reference's pretty-printed text).
* `detail` carries native texts and is never compared.

## Consequences

* Implementations are free in wording of third-party errors but must agree on *what* failed, *where*, and on every
  message that JSON-Filter defines.
* The Java adapter needs classification logic; it only assigns a code when re-executing the failing step yields an
  identical message, otherwise `UNCLASSIFIED` (which fails the run).
