#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
"""Implementation-agnostic conformance runner for JSON-Filter.

The runner knows nothing about any implementation. It
  1. loads the case files (conformance/cases/*.json),
  2. turns them into protocol requests (spec/protocol.md),
  3. pipes them as JSON lines into an adapter process (any language),
  4. checks every response against
       a) the hand-written expectations of the case ("spec check") and
       b) the recorded golden responses of the reference implementation ("golden check"),
  5. prints a summary and optionally writes a machine readable report.

Only the Python standard library is used.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import subprocess
import sys
from decimal import Decimal
from pathlib import Path
from typing import Any

SECTIONS = ("build", "serialize", "validate", "evaluate", "isValidFilter")
CASE_KEYS = {
    "id", "title", "tags", "filter", "filterText", "format", "construct", "maxComplexity",
    "expect", "payloads", "deviations", "notes",
}
PAYLOAD_KEYS = {"name", "title", "payload", "payloadText", "expect", "deviations", "notes"}
DEVIATION_KEYS = {"impl", "sections", "expect", "reason", "doc"}
NON_NORMATIVE_KEYS = {"detail"}


# --------------------------------------------------------------------------- JSON helpers

def load_json(text: str) -> Any:
    """Parses JSON keeping integers and decimals apart (1 != 1.0) and key order intact."""
    return json.loads(text, parse_float=Decimal, parse_constant=Decimal)


def dump_json(value: Any, indent: int | None = None, _level: int = 0, ascii: bool = False) -> str:
    """Serializes JSON, preserving the lexical kind of numbers (ints stay ints, decimals stay decimals).

    With ascii=True every non-ASCII character is escaped (used for protocol lines).
    """
    if value is None:
        return "null"
    if value is True:
        return "true"
    if value is False:
        return "false"
    if isinstance(value, int):
        return str(value)
    if isinstance(value, Decimal):
        text = str(value)
        if value.is_finite() and "." not in text and "E" not in text.upper():
            text += ".0"
        return text
    if isinstance(value, float):
        raise TypeError("floats are not allowed, use Decimal")
    if isinstance(value, str):
        return json.dumps(value, ensure_ascii=ascii)
    if isinstance(value, (list, dict)):
        if not value:
            return "[]" if isinstance(value, list) else "{}"
        if isinstance(value, list):
            items = [dump_json(v, indent, _level + 1, ascii) for v in value]
            open_, close = "[", "]"
        else:
            items = [json.dumps(k, ensure_ascii=ascii) + ": " + dump_json(v, indent, _level + 1, ascii)
                     for k, v in value.items()]
            open_, close = "{", "}"
        if indent is None:
            return open_ + ", ".join(items) + close
        pad = " " * (indent * (_level + 1))
        return open_ + "\n" + ",\n".join(pad + i for i in items) + "\n" + " " * (indent * _level) + close
    raise TypeError(f"unsupported type {type(value)}")


def same(a: Any, b: Any) -> bool:
    """Strict JSON equality: types must match exactly (bool != int, int != decimal)."""
    if type(a) is not type(b):
        return False
    if isinstance(a, dict):
        return a.keys() == b.keys() and all(same(a[k], b[k]) for k in a)
    if isinstance(a, list):
        return len(a) == len(b) and all(same(x, y) for x, y in zip(a, b))
    return a == b


def subset_diff(expected: Any, actual: Any, path: str = "$") -> list[str]:
    """Returns the differences if `expected` is not a (deep) subset of `actual`.

    Objects: every expected key must be present and match. Arrays: same length, element-wise subset.
    Scalars: strict equality.
    """
    if isinstance(expected, dict):
        if not isinstance(actual, dict):
            return [f"{path}: expected object, got {dump_json(actual)}"]
        diffs = []
        for k, v in expected.items():
            if k not in actual:
                diffs.append(f"{path}.{k}: missing (expected {dump_json(v)})")
            else:
                diffs.extend(subset_diff(v, actual[k], f"{path}.{k}"))
        return diffs
    if isinstance(expected, list):
        if not isinstance(actual, list) or len(actual) != len(expected):
            return [f"{path}: expected {dump_json(expected)}, got {dump_json(actual)}"]
        diffs = []
        for i, (e, a) in enumerate(zip(expected, actual)):
            diffs.extend(subset_diff(e, a, f"{path}[{i}]"))
        return diffs
    if not same(expected, actual):
        return [f"{path}: expected {dump_json(expected)}, got {dump_json(actual)}"]
    return []


def unclassified(value: Any) -> bool:
    """True if an error anywhere in the value carries the code UNCLASSIFIED (never acceptable)."""
    if isinstance(value, dict):
        return value.get("code") == "UNCLASSIFIED" or any(unclassified(v) for v in value.values())
    if isinstance(value, list):
        return any(unclassified(v) for v in value)
    return False


def strip_non_normative(value: Any) -> Any:
    if isinstance(value, dict):
        return {k: strip_non_normative(v) for k, v in value.items() if k not in NON_NORMATIVE_KEYS}
    if isinstance(value, list):
        return [strip_non_normative(v) for v in value]
    return value


def full_diff(expected: Any, actual: Any, path: str = "$") -> list[str]:
    """Exact structural comparison (used for golden checks)."""
    if isinstance(expected, dict) and isinstance(actual, dict):
        diffs = []
        for k in sorted(expected.keys() | actual.keys()):
            if k not in actual:
                diffs.append(f"{path}.{k}: missing (expected {dump_json(expected[k])})")
            elif k not in expected:
                diffs.append(f"{path}.{k}: unexpected {dump_json(actual[k])}")
            else:
                diffs.extend(full_diff(expected[k], actual[k], f"{path}.{k}"))
        return diffs
    if isinstance(expected, list) and isinstance(actual, list) and len(expected) == len(actual):
        diffs = []
        for i, (e, a) in enumerate(zip(expected, actual)):
            diffs.extend(full_diff(e, a, f"{path}[{i}]"))
        return diffs
    if not same(expected, actual):
        return [f"{path}: expected {dump_json(expected)}, got {dump_json(actual)}"]
    return []


# --------------------------------------------------------------------------- cases

class CaseError(Exception):
    pass


def load_cases(case_dir: Path) -> tuple[list[dict], str]:
    files = sorted(case_dir.glob("*.json"))
    if not files:
        raise CaseError(f"no case files in {case_dir}")
    digest = hashlib.sha256()
    cases: list[dict] = []
    seen: set[str] = set()
    for f in files:
        raw = f.read_bytes()
        digest.update(f.name.encode() + b"\0" + raw + b"\0")
        doc = load_json(raw.decode("utf-8"))
        if not isinstance(doc, dict) or not isinstance(doc.get("cases"), list):
            raise CaseError(f"{f.name}: expected an object with a 'cases' array")
        for case in doc["cases"]:
            validate_case(case, f.name)
            if case["id"] in seen:
                raise CaseError(f"{f.name}: duplicate case id {case['id']}")
            seen.add(case["id"])
            case["_file"] = f.name
            cases.append(case)
    return cases, digest.hexdigest()


def validate_case(case: Any, file: str) -> None:
    where = f"{file}: {case.get('id') if isinstance(case, dict) else case!r}"
    if not isinstance(case, dict) or not isinstance(case.get("id"), str):
        raise CaseError(f"{where}: every case needs a string 'id'")
    unknown = set(case) - CASE_KEYS
    if unknown:
        raise CaseError(f"{where}: unknown keys {sorted(unknown)}")
    sources = [k for k in ("filter", "filterText", "construct") if k in case]
    if len(sources) != 1:
        raise CaseError(f"{where}: exactly one of filter/filterText/construct is required")
    if case.get("format", "json") not in ("json", "yaml"):
        raise CaseError(f"{where}: format must be json or yaml")
    if "format" in case and "filterText" not in case:
        raise CaseError(f"{where}: format only applies to filterText")
    for sec in case.get("expect", {}):
        if sec not in SECTIONS or sec == "evaluate":
            raise CaseError(f"{where}: invalid case-level expect section {sec!r} (evaluate goes into payloads)")
    names = set()
    for p in case.get("payloads", []):
        unknown = set(p) - PAYLOAD_KEYS
        if unknown:
            raise CaseError(f"{where}: unknown payload keys {sorted(unknown)}")
        if not isinstance(p.get("name"), str) or p["name"] in names:
            raise CaseError(f"{where}: payloads need unique string names")
        names.add(p["name"])
        if ("payload" in p) == ("payloadText" in p):
            raise CaseError(f"{where}/{p['name']}: exactly one of payload/payloadText is required")
    for d in all_deviations(case):
        unknown = set(d) - DEVIATION_KEYS
        if unknown or not isinstance(d.get("impl"), str) or not d.get("reason"):
            raise CaseError(f"{where}: deviations need impl and reason, got {sorted(d)}")
        for sec in d.get("sections", []):
            if sec not in SECTIONS:
                raise CaseError(f"{where}: invalid deviation section {sec!r}")


def all_deviations(case: dict) -> list[dict]:
    result = list(case.get("deviations", []))
    for p in case.get("payloads", []):
        result.extend(p.get("deviations", []))
    return result


def to_requests(case: dict) -> list[tuple[dict, dict, dict | None]]:
    """Expands a case into (request, case, payload) tuples."""
    base: dict[str, Any] = {}
    if "construct" in case:
        base["construct"] = case["construct"]
    elif "filter" in case:
        base["filter"] = {"format": "json", "text": dump_json(case["filter"])}
    else:
        base["filter"] = {"format": case.get("format", "json"), "text": case["filterText"]}
    if "maxComplexity" in case:
        base["maxComplexity"] = case["maxComplexity"]
    ops = ["serialize", "validate"]
    if "filter" in base:
        ops.append("isValidFilter")

    payloads = case.get("payloads", [])
    if not payloads:
        return [({"id": case["id"], **base, "ops": ops}, case, None)]
    result = []
    for p in payloads:
        text = p["payloadText"] if "payloadText" in p else dump_json(p["payload"])
        req = {"id": f"{case['id']}#{p['name']}", **base, "ops": ops + ["evaluate"], "payload": text}
        result.append((req, case, p))
    return result


# --------------------------------------------------------------------------- adapter

def run_adapter(command: str, requests: list[dict], cwd: str | None) -> tuple[dict, list[dict]]:
    hello = {"id": "$hello", "hello": True}
    lines = [dump_json(hello, ascii=True)] + [dump_json(r, ascii=True) for r in requests]
    proc = subprocess.run(
        command,
        input=("\n".join(lines) + "\n").encode("utf-8"),
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        cwd=cwd,
        shell=True,
    )
    if proc.returncode != 0:
        sys.stderr.write(proc.stderr.decode("utf-8", "replace"))
        raise RuntimeError(f"adapter exited with {proc.returncode}")
    out = [load_json(line) for line in proc.stdout.decode("utf-8").split("\n") if line.strip()]
    if len(out) != len(lines):
        sys.stderr.write(proc.stderr.decode("utf-8", "replace"))
        raise RuntimeError(f"adapter returned {len(out)} responses for {len(lines)} requests")
    info = out[0]
    if info.get("id") != "$hello":
        raise RuntimeError("adapter did not answer the hello request first")
    for req, resp in zip(requests, out[1:]):
        if resp.get("id") != req["id"]:
            raise RuntimeError(f"response order mismatch: {req['id']} vs {resp.get('id')}")
    return info.get("implementation", {}), out[1:]


# --------------------------------------------------------------------------- checks

def project(response: dict, profile: str) -> dict:
    """Reduces a response to the fields compared under a profile."""
    if profile == "full":
        return response
    result: dict[str, Any] = {}
    if isinstance(response.get("build"), dict) and "ok" in response["build"]:
        result["build"] = {"ok": response["build"]["ok"]}
    if isinstance(response.get("evaluate"), dict) and "match" in response["evaluate"]:
        result["evaluate"] = {"match": response["evaluate"]["match"]}
    return result


def check(req: dict, case: dict, payload: dict | None, resp: dict, golden: dict | None,
          impl: str, profile: str) -> tuple[str, list[str], list[str]]:
    """Returns (status, problems, reasons of applied deviations)."""
    if "adapterError" in resp:
        return "error", [f"adapter error: {resp['adapterError']}"], []
    if "unsupported" in resp:
        return "unsupported", [str(resp["unsupported"])], []
    partial = None
    if isinstance(resp.get("evaluate"), dict) and "unsupported" in resp["evaluate"]:
        # The adapter answered the build but cannot evaluate: check everything else, then report unsupported.
        partial = str(resp["evaluate"]["unsupported"])
        resp = {k: v for k, v in resp.items() if k != "evaluate"}

    expect: dict[str, Any] = dict(case.get("expect", {}))
    if payload is not None and "expect" in payload and partial is None:
        expect["evaluate"] = payload["expect"]
    deviations = [d for d in case.get("deviations", []) + (payload or {}).get("deviations", [])
                  if d["impl"] == impl]
    skip_golden: set[str] = set()
    for d in deviations:
        skip_golden.update(d.get("sections", []))
        expect.update(d.get("expect", {}))
    if partial is not None:
        expect.pop("evaluate", None)

    actual = project({k: v for k, v in resp.items() if k != "id"}, profile)
    problems = ["spec " + p for p in subset_diff(project(expect, profile), actual)]
    if unclassified(resp):
        problems.append("response contains an UNCLASSIFIED error (the adapter could not classify it)")

    if golden is not None:
        recorded = golden.get(req["id"])
        if recorded is None:
            problems.append("golden: no recorded response")
        else:
            g = project(strip_non_normative({k: v for k, v in recorded.items()
                                             if k != "id" and not (partial is not None and k == "evaluate")}), profile)
            a = strip_non_normative(actual)
            for sec in sorted(set(g) | set(a)):
                if sec in skip_golden:
                    continue
                problems.extend(f"golden {sec}{p[1:]}" for p in full_diff(g.get(sec), a.get(sec)))
    if problems:
        return "fail", problems, [d["reason"] for d in deviations]
    if partial is not None:
        return "unsupported", [partial], []
    return ("deviation" if deviations else "pass"), problems, [d["reason"] for d in deviations]


# --------------------------------------------------------------------------- main

def main(argv: list[str] | None = None) -> int:
    root = Path(__file__).resolve().parents[2]
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--impl", required=True, help="implementation name used to select deviations")
    ap.add_argument("--adapter", required=True, help="shell command that starts the adapter")
    ap.add_argument("--cwd", default=None, help="working directory for the adapter")
    ap.add_argument("--cases", default=str(root / "conformance" / "cases"))
    ap.add_argument("--golden", default=str(root / "conformance" / "golden" / "reference.json"))
    ap.add_argument("--no-golden", action="store_true", help="skip golden checks")
    ap.add_argument("--record-golden", action="store_true",
                    help="write the adapter responses as the new golden file (reference implementation only)")
    ap.add_argument("--profile", choices=("full", "match"), default="full",
                    help="'match' only compares build.ok and evaluate.match (for partial implementations)")
    ap.add_argument("--allow-unsupported", action="store_true")
    ap.add_argument("--report", help="write a JSON report to this file")
    ap.add_argument("-k", dest="select", help="only run cases whose id contains this text")
    ap.add_argument("-v", "--verbose", action="store_true")
    ap.add_argument("--show", action="store_true", help="print the full response of failing requests")
    args = ap.parse_args(argv)

    cases, suite_hash = load_cases(Path(args.cases))
    if args.select:
        cases = [c for c in cases if args.select in c["id"]]
    triples = [t for c in cases for t in to_requests(c)]
    requests = [t[0] for t in triples]

    implementation, responses = run_adapter(args.adapter, requests, args.cwd)

    golden_path = Path(args.golden)
    golden = None
    golden_hash = None
    if args.record_golden:
        if args.select:
            raise SystemExit("--record-golden cannot be combined with -k")
        doc = {
            "implementation": implementation,
            "suiteSha256": suite_hash,
            "responses": {r["id"]: r for r in responses},
        }
        golden_path.parent.mkdir(parents=True, exist_ok=True)
        golden_path.write_text(dump_json(doc, indent=1) + "\n", encoding="utf-8")
        golden = doc["responses"]
        golden_hash = hashlib.sha256(golden_path.read_bytes()).hexdigest()
        print(f"recorded {len(responses)} golden responses to {golden_path}")
    elif not args.no_golden:
        raw = golden_path.read_bytes()
        golden_hash = hashlib.sha256(raw).hexdigest()
        gdoc = load_json(raw.decode("utf-8"))
        if gdoc.get("suiteSha256") != suite_hash:
            print(f"ERROR: golden file belongs to suite {gdoc.get('suiteSha256')}, current suite is {suite_hash}")
            print("       re-record it with the reference implementation (--record-golden)")
            return 2
        golden = gdoc["responses"]

    counts = {"pass": 0, "deviation": 0, "unsupported": 0, "fail": 0, "error": 0}
    results = []
    for (req, case, payload), resp in zip(triples, responses):
        status, problems, reasons = check(req, case, payload, resp, golden, args.impl, args.profile)
        counts[status] += 1
        results.append({"id": req["id"], "file": case["_file"], "status": status,
                        "problems": problems, "deviations": reasons, "tags": case.get("tags", [])})
        if status in ("fail", "error") or (args.verbose and status != "pass"):
            print(f"[{status.upper()}] {req['id']} ({case['_file']})")
            for p in problems:
                print(f"    {p}")
            for r in reasons:
                print(f"    deviation: {r}")
            if args.show and status in ("fail", "error"):
                print("    response: " + dump_json(resp))

    total = len(results)
    print()
    print(f"implementation : {dump_json(implementation)}")
    print(f"suite sha256   : {suite_hash} ({len(cases)} cases, {total} requests)")
    if golden_hash:
        print(f"golden sha256  : {golden_hash}")
    print(f"profile        : {args.profile}")
    print("result         : " + ", ".join(f"{k}={v}" for k, v in counts.items()))

    if args.report:
        report = {
            "impl": args.impl,
            "implementation": implementation,
            "profile": args.profile,
            "suiteSha256": suite_hash,
            "goldenSha256": golden_hash,
            "counts": counts,
            "results": results,
        }
        Path(args.report).parent.mkdir(parents=True, exist_ok=True)
        Path(args.report).write_text(dump_json(report, indent=1) + "\n", encoding="utf-8")

    failed = counts["fail"] + counts["error"] + (0 if args.allow_unsupported else counts["unsupported"])
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
