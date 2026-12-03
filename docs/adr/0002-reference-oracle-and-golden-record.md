<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: Apache-2.0
-->

# 2. Pinned reference, oracle-confirmed expectations and a golden record

* Status: accepted
* Date: 2026-12-03

## Context

"Compatible with the Java implementation" must be decidable and reproducible. Hand-written expectations alone
can be wrong or incomplete; recorded outputs alone prove nothing about intent.

## Decision

* The reference is `telekom/JSON-Filter` at `ff38a577af6c4ef891789163d55d079a89ec842a`, included as a git submodule
  and compiled unmodified with upstream's dependency versions.
* Each case carries hand-written **expectations** (deep subset of the response), authored before execution. All must
  hold for the reference; disagreements are investigated and logged in `docs/findings.md`.
* The full normalized reference output is the **golden record** (`conformance/golden/reference.json`), bound to the
  exact suite content by SHA-256. Other implementations must reproduce it (except `detail`).
* Deviations are allowed only per case and per implementation, with a mandatory reason.
* Reachable-code coverage of the reference must be 100 %; residual misses must match a list of written proofs.

## Consequences

* Changing a case requires re-recording the golden file with the reference (`--record-golden`), which re-confirms
  all expectations at the same time.
* Upgrading the reference means bumping the submodule and re-recording; the diff of the golden file shows every
  behavior change.
