#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
"""Checks a runner report against a documented list of expected non-passing results.

Every request missing from the list must pass; every listed request must have exactly the listed status. Prints a
summary per category. Exit code 1 on any difference (new failures as well as unexpected improvements).
"""
import argparse
import collections
import json
import sys
from pathlib import Path


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("report")
    ap.add_argument("expected")
    args = ap.parse_args()
    report = json.loads(Path(args.report).read_text(encoding="utf-8"))
    expected = json.loads(Path(args.expected).read_text(encoding="utf-8"))
    listed = {i["id"]: i for i in expected["items"]}
    problems = []
    categories = collections.Counter()
    for res in report["results"]:
        exp = listed.pop(res["id"], None)
        want = exp["status"] if exp else "pass"
        if res["status"] != want:
            problems.append(f"{res['id']}: expected {want}, got {res['status']} {res['problems'][:1]}")
        categories[(res["status"], exp["category"] if exp else "-")] += 1
    problems.extend(f"{i}: listed but not part of the report" for i in listed)
    total = sum(categories.values())
    print(f"{'status':<12} {'category':<32} {'requests':>8}")
    for (status, category), n in sorted(categories.items()):
        print(f"{status:<12} {category:<32} {n:>8}  ({100.0 * n / total:5.1f} %)")
    for p in problems:
        print("MISMATCH " + p)
    if problems:
        return 1
    print(f"OK: outcome of all {total} requests matches {args.expected}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
