#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
"""Summarizes a JaCoCo XML report and lists every missed line / branch with its source text.

With --unreachable FILE the script additionally verifies that the set of missed items is
*exactly* the set of items documented as unreachable (each with a written proof). Exit code 1
if a missed item is undocumented or a documented item is actually covered.
"""
import argparse
import json
import sys
import xml.etree.ElementTree as ET
from pathlib import Path


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("report")
    ap.add_argument("sources")
    ap.add_argument("--unreachable", help="JSON file with documented unreachable items")
    args = ap.parse_args()

    root = ET.parse(args.report).getroot()
    totals = {c.get("type"): (int(c.get("missed")), int(c.get("covered"))) for c in root.findall("counter")}
    for t in ("INSTRUCTION", "BRANCH", "LINE", "METHOD", "CLASS"):
        m, c = totals.get(t, (0, 0))
        pct = 100.0 * c / (m + c) if m + c else 100.0
        print(f"  {t:<12} {c:>5}/{m + c:<5} {pct:6.2f}%  (missed {m})")

    missed = []
    for pkg in root.findall("package"):
        for sf in pkg.findall("sourcefile"):
            path = f"{pkg.get('name')}/{sf.get('name')}"
            src = (Path(args.sources) / path).read_text(encoding="utf-8").splitlines()
            for line in sf.findall("line"):
                mi, mb = int(line.get("mi")), int(line.get("mb"))
                if mi or mb:
                    nr = int(line.get("nr"))
                    missed.append({"file": path, "line": nr, "missedInstructions": mi, "missedBranches": mb,
                                   "source": src[nr - 1].strip()})
    for m in missed:
        print(f"  MISSED {m['file']}:{m['line']} mi={m['missedInstructions']} mb={m['missedBranches']}  {m['source']}")

    if args.unreachable:
        documented = json.loads(Path(args.unreachable).read_text(encoding="utf-8"))["items"]
        key = lambda d: (d["file"], d["line"], d["missedInstructions"], d["missedBranches"])
        got, doc = {key(m) for m in missed}, {key(d) for d in documented}
        for k in sorted(got - doc):
            print(f"  UNDOCUMENTED MISS {k}")
        for k in sorted(doc - got):
            print(f"  DOCUMENTED ITEM NOT MISSED (stale proof) {k}")
        if got != doc:
            return 1
        print(f"  OK: all {len(missed)} missed items are documented as unreachable with a proof")
    return 0


if __name__ == "__main__":
    sys.exit(main())
