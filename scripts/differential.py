#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
"""Differential testing: random filters and payloads are sent to two adapters and their normalized responses must be
identical (apart from non-normative 'detail' texts and documented deviations).

    python3 scripts/differential.py --reference "<java adapter>" --candidate "<go adapter>" --seed 1 -n 5000

Only the Python standard library is used. The generator is seeded, so failures are reproducible.
"""
from __future__ import annotations

import argparse
import random
import sys
from decimal import Decimal
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "conformance" / "runner"))
import run  # noqa: E402

D = Decimal
OPS = ["eq", "ne", "rx", "lt", "le", "gt", "ge", "in", "nin", "ct", "nct"]
KEYS = ["a", "b", "type", "arr", "x", "y", "n", "s"]
PATHS = ["$.a", "$.b", "$.n", "$.s", "$.b.c", "$..type", "$..n", "$.arr", "$.arr[*]", "$.arr[0]", "$.arr[1]", "$.arr[-1]",
         "$.arr[0:2]", "$.arr[0,1]", "$['a']", "$[\"s\"]", "a", "@.n", "$", "$.*", "$..*", "$.arr[*].n", "$.arr[?(@.n > 1)].s",
         "$.arr[?(@.type == 'A')].n", "$.arr[?(@.s =~ /a.*/i)]", "$.arr[?(@.n)]", "$.arr.length()", "$.arr.sum()", "$.arr.max()",
         "$.missing", "$.a.b.c", "$['a','b']", "$.", "$[", "$..", "", "  $.a", "$.a  ", "$.arr[?(@.n ==)]", "$.arr[x]"]
STRINGS = ["", "a", "A", "abc", "type", "x y", "\u00e4", "\U0001F600", "\uffff", "1", "true", "a\nb", "Z", "aa"]
REGEXES = ["a.*", ".*", "[a-z]+", "(?i)abc", "a|b", "\\d+", "^a$", "[", "*a", "(a", "a{2}", "\\p{L}+", "(?<x>a)\\k<x>", "a*+a"]
NUMBERS = [0, 1, -1, 2, 5, 2147483647, 2147483648, -2147483649, 9223372036854775808, D("0.0"), D("-0.0"), D("1.0"), D("1.5"),
           D("2.5"), D("1e2"), D("0.1"), D("3.14159265358979323846")]


def scalar(r: random.Random):
    k = r.random()
    if k < 0.35:
        return r.choice(STRINGS)
    if k < 0.75:
        return r.choice(NUMBERS)
    if k < 0.9:
        return r.choice([True, False])
    return None


def payload_value(r: random.Random, depth: int):
    k = r.random()
    if depth >= 3 or k < 0.5:
        return scalar(r)
    if k < 0.75:
        return [payload_value(r, depth + 1) for _ in range(r.randint(0, 3))]
    return {r.choice(KEYS): payload_value(r, depth + 1) for _ in range(r.randint(0, 4))}


def payload(r: random.Random) -> str:
    k = r.random()
    if k < 0.03:
        return r.choice(["", "   ", "null", "{a: 1}", "{'a': 'x'}", "[1,]", "{\"a\": 1} x", "{\"a\": 01}", "}{", "\"x\"", "[1]"])
    doc = {key: payload_value(r, 1) for key in r.sample(KEYS, r.randint(1, len(KEYS)))}
    if r.random() < 0.5:
        doc["arr"] = [{"n": r.choice(NUMBERS), "s": r.choice(STRINGS), "type": r.choice(["A", "B"])} for _ in range(r.randint(0, 3))]
    return run.dump_json(doc)


def expected(r: random.Random, op: str):
    k = r.random()
    if op in ("in", "nin") and k < 0.85:
        return [scalar(r) if r.random() < 0.9 else [scalar(r)] for _ in range(r.randint(0, 3))]
    if op == "rx" and k < 0.8:
        return r.choice(REGEXES)
    if k < 0.04:
        return {"o": 1}
    if k < 0.1:
        return [scalar(r) for _ in range(r.randint(0, 2))]
    return scalar(r)


def operator(r: random.Random, depth: int):
    if depth < 3 and r.random() < 0.3:
        name = r.choice(["and", "or"])
        kids = [operator(r, depth + 1) for _ in range(r.randint(0, 3))]
        if r.random() < 0.05:
            return {name: {f"k{i}": kid for i, kid in enumerate(kids)}}
        return {casing(r, name): kids}
    op = r.choice(OPS)
    body = {"field": r.choice(PATHS), "value": expected(r, op)}
    k = r.random()
    if k < 0.03:
        del body["field"]
    elif k < 0.06:
        del body["value"]
    elif k < 0.08:
        body["field"] = r.choice([1, None, True])
    elif k < 0.1:
        body["extra"] = 1
    node = {casing(r, op): body}
    if r.random() < 0.03:
        node = {r.choice(["foo", "equal", "exists"]): body}
    return node


def casing(r: random.Random, name: str) -> str:
    return name.upper() if r.random() < 0.05 else name


def request(r: random.Random, i: int) -> dict:
    tree = operator(r, 0)
    req: dict = {"id": f"fuzz-{i}", "ops": ["serialize", "validate", "evaluate"], "payload": payload(r)}
    if r.random() < 0.1:
        req["construct"] = tree
        return req
    if r.random() < 0.2:
        req["maxComplexity"] = r.randint(-1, 6)
    req["filter"] = {"format": "yaml" if r.random() < 0.2 else "json", "text": run.dump_json(tree)}
    req["ops"].append("isValidFilter")
    return req


def deviation_d1(resp: dict) -> dict:
    """Maps the reference's escaped unchecked exceptions to the regular invalid result (docs/deviations.md D1)."""
    out = dict(resp)
    for sec in ("validate", "isValidFilter"):
        v = out.get(sec)
        if isinstance(v, dict) and v.get("escaped"):
            mapped = {"valid": False, "error": {"code": v["error"]["code"]}}
            if sec == "validate":
                mapped["operator"] = "regex"
            out[sec] = mapped
    return out


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--reference", required=True)
    ap.add_argument("--candidate", required=True)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("-n", type=int, default=2000)
    ap.add_argument("--show", type=int, default=10, help="number of differences to print")
    args = ap.parse_args()

    r = random.Random(args.seed)
    requests = [request(r, i) for i in range(args.n)]
    ref_impl, ref = run.run_adapter(args.reference, requests, None)
    cand_impl, cand = run.run_adapter(args.candidate, requests, None)
    differences = 0
    unclassified = 0
    for req, a, b in zip(requests, ref, cand):
        if run.unclassified(a) or "adapterError" in a or "adapterError" in b:
            # requests the protocol cannot express for one implementation (e.g. object values in construct)
            unclassified += 1
            continue
        diffs = run.full_diff(run.strip_non_normative(deviation_d1(a)), run.strip_non_normative(b))
        if diffs:
            differences += 1
            if differences <= args.show:
                print(f"DIFF {req['id']}: {run.dump_json(req)}")
                for d in diffs[:8]:
                    print(f"    {d}")
    print(f"reference : {run.dump_json(ref_impl)}")
    print(f"candidate : {run.dump_json(cand_impl)}")
    print(f"seed={args.seed} requests={args.n} differences={differences} skipped={unclassified}")
    return 1 if differences else 0


if __name__ == "__main__":
    sys.exit(main())
