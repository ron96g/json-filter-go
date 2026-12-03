#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
"""Lists uncovered statement blocks of merged Go coverage profiles for one package (not its sub-packages).

With --unreachable FILE the set of uncovered blocks (file + source text of the first line) must equal the documented
set exactly; every documented item carries a proof.
"""
import argparse
import json
import re
import sys
from pathlib import Path

LINE = re.compile(r"^(.+):(\d+)\.(\d+),(\d+)\.(\d+) (\d+) (\d+)$")


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("profiles", nargs="+", help="coverage profiles to merge")
    ap.add_argument("--package", required=True, help="import path of the package")
    ap.add_argument("--module-root", default=str(Path(__file__).resolve().parents[1]))
    ap.add_argument("--unreachable")
    args = ap.parse_args()

    blocks = {}
    lines = [l for p in args.profiles for l in Path(p).read_text().splitlines() if not l.startswith("mode:")]
    for line in lines:
        m = LINE.match(line)
        if not m:
            continue
        path, sl, sc, el, ec, stmts, count = m.groups()
        pkg, _, name = path.rpartition("/")
        if pkg != args.package:
            continue
        key = (name, int(sl), int(sc), int(el), int(ec))
        prev = blocks.get(key, (int(stmts), 0))
        blocks[key] = (int(stmts), max(prev[1], int(count)))

    total = sum(s for s, _ in blocks.values())
    covered = sum(s for s, c in blocks.values() if c > 0)
    print(f"  statements {covered}/{total} ({100.0 * covered / total if total else 100:.2f} %)")
    missed = []
    for (name, sl, sc, el, ec), (stmts, count) in sorted(blocks.items()):
        if count == 0:
            src = (Path(args.module_root) / name).read_text().splitlines()[sl - 1].strip()
            missed.append({"file": name, "line": sl, "statements": stmts, "source": src})
            print(f"  MISSED {name}:{sl}-{el} ({stmts} stmts)  {src}")
    if args.unreachable:
        documented = json.loads(Path(args.unreachable).read_text())["items"]
        key = lambda d: (d["file"], d["source"], d["statements"])
        got, doc = sorted(key(m) for m in missed), sorted(key(d) for d in documented)
        if got != doc:
            for k in sorted(set(got) - set(doc)):
                print(f"  UNDOCUMENTED MISS {k}")
            for k in sorted(set(doc) - set(got)):
                print(f"  DOCUMENTED ITEM NOT MISSED (stale proof) {k}")
            return 1
        print(f"  OK: all {len(missed)} missed blocks are documented as unreachable with a proof")
    return 0


if __name__ == "__main__":
    sys.exit(main())
