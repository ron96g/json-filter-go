#!/usr/bin/env sh
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
#
# Builds the Go adapter with coverage instrumentation, runs the conformance suite against it (spec + golden checks)
# and reports which statements of the Go implementation the suite did not execute. Coverage is measured for the
# JSON-Filter port (root package); ported third-party libraries (internal/*) are reported for information and are
# verified by their own differential oracle tests (go test ./...).
# Extra arguments are passed to the runner.
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$ROOT/build/go"
rm -rf "$OUT/cov" && mkdir -p "$OUT/cov"
cd "$ROOT"
go build -cover -coverpkg=./... -o "$OUT/jsonfilter-conformance" ./cmd/jsonfilter-conformance

status=0
GOCOVERDIR="$OUT/cov" python3 "$ROOT/conformance/runner/run.py" --impl go --adapter "$OUT/jsonfilter-conformance" \
  --report "$OUT/conformance-report.json" "$@" || status=$?

go tool covdata textfmt -i "$OUT/cov" -o "$OUT/coverage.out"
# Go-binding API surface (conversion of Go values, accessors) is covered by the binding tests.
go test -run Binding -coverprofile="$OUT/binding.out" . >/dev/null
echo
echo "== coverage of the Go implementation by the conformance suite"
go tool covdata percent -i "$OUT/cov" | sed 's/^/  /'
echo
echo "== JSON-Filter port (root package), suite only"
python3 "$ROOT/scripts/go_coverage.py" "$OUT/coverage.out" --package github.com/ron96g/json-filter-go | head -1
echo
echo "== JSON-Filter port (root package), suite + binding tests: missed blocks must equal docs/proofs/go-unreachable.json"
python3 "$ROOT/scripts/go_coverage.py" "$OUT/coverage.out" "$OUT/binding.out" --package github.com/ron96g/json-filter-go \
  --unreachable "$ROOT/docs/proofs/go-unreachable.json" || status=1
exit $status
