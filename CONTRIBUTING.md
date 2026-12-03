<!--
SPDX-FileCopyrightText: 2026 Deutsche Telekom AG

SPDX-License-Identifier: CC0-1.0
-->

# Contributing

## Workflow

1. Open an issue describing the change.
2. Work on a branch named `<type>/<short-topic>` (e.g. `feat/go-port`, `fix/runner-diff`).
3. Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `test:`, `docs:`, `ci:`, `chore:`).
4. Open a pull request referencing the issue. CI must be green before merging.

## Rules for the conformance suite

* Write a case's expectations **before** running it against the reference. If the reference disagrees, investigate,
  correct the case and add a row to [docs/findings.md](docs/findings.md).
* After changing cases, re-record the golden file with the reference (`./scripts/java-baseline.sh --record-golden`)
  and commit it together with the cases.
* Never edit `conformance/golden/reference.json` by hand.
* A deviation of a non-reference implementation needs a reason and must be listed in the deviations section of the
  implementation's documentation.
* Coverage proofs (`docs/proofs/*-unreachable.json`) must match the measured misses exactly; CI enforces this.

## Licensing

Every file needs SPDX headers or an entry in [REUSE.toml](REUSE.toml); check with `reuse lint`.
