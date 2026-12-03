#!/usr/bin/env sh
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
#
# Runs the conformance suite against the JSON Schema experiment (profile "match") and checks that the outcome is
# exactly the documented one (docs/proofs/jsonschema-expected.json).
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT="$ROOT/build/jsonschema"
mkdir -p "$OUT"
(cd "$ROOT/adapters/jsonschema" && npm ci --silent)
python3 "$ROOT/conformance/runner/run.py" --impl jsonschema --adapter "node $ROOT/adapters/jsonschema/adapter.mjs" \
  --profile match --allow-unsupported --report "$OUT/report.json" "$@" >"$OUT/run.log" || true
tail -n 6 "$OUT/run.log"
python3 "$ROOT/scripts/check_expected_results.py" "$OUT/report.json" "$ROOT/docs/proofs/jsonschema-expected.json"
