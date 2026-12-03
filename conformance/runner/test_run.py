# SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
#
# SPDX-License-Identifier: Apache-2.0
"""Self-tests of the conformance runner (python3 -m unittest discover conformance/runner)."""

import json
import sys
import tempfile
import textwrap
import unittest
from decimal import Decimal
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import run  # noqa: E402


class StrictJsonTest(unittest.TestCase):
    def test_numbers_and_booleans_are_distinct(self):
        one, one_d, true = run.load_json("[1, 1.0, true]")
        self.assertFalse(run.same(one, one_d))
        self.assertFalse(run.same(one, true))
        self.assertFalse(run.same(Decimal("0"), False))
        self.assertTrue(run.same(run.load_json("1.0"), run.load_json("1.00")))

    def test_dump_keeps_number_kind_and_key_order(self):
        doc = run.load_json('{"b": 1.0, "a": 1, "c": [1e2, "x"], "d": null, "e": false}')
        self.assertEqual(run.dump_json(doc), '{"b": 1.0, "a": 1, "c": [1E+2, "x"], "d": null, "e": false}')
        self.assertTrue(run.same(run.load_json(run.dump_json(doc)), doc))

    def test_dump_rejects_floats(self):
        with self.assertRaises(TypeError):
            run.dump_json(1.5)


class DiffTest(unittest.TestCase):
    def test_subset(self):
        actual = run.load_json('{"a": {"b": 1, "c": [1, {"d": 2, "e": 3}]}, "x": "y"}')
        self.assertEqual(run.subset_diff(run.load_json('{"a": {"c": [1, {"d": 2}]}}'), actual), [])
        self.assertTrue(run.subset_diff(run.load_json('{"a": {"c": [1]}}'), actual), "array length must match")
        self.assertTrue(run.subset_diff(run.load_json('{"a": {"b": 1.0}}'), actual), "number kind must match")
        self.assertTrue(run.subset_diff(run.load_json('{"z": null}'), actual), "missing key")
        self.assertTrue(run.subset_diff(run.load_json('{"x": {}}'), actual), "object vs scalar")

    def test_full_diff_and_non_normative(self):
        a = run.load_json('{"e": {"code": "X", "detail": "java text"}}')
        b = run.load_json('{"e": {"code": "X", "detail": "go text"}}')
        self.assertTrue(run.full_diff(a, b))
        self.assertEqual(run.full_diff(run.strip_non_normative(a), run.strip_non_normative(b)), [])
        self.assertTrue(run.full_diff(run.load_json('{"a": 1}'), run.load_json('{"a": 1, "b": 2}')), "extra key")


class CheckTest(unittest.TestCase):
    CASE = run.load_json("""{
      "id": "c", "filter": {"eq": {"field": "$.a", "value": 1}},
      "expect": {"build": {"ok": true}},
      "payloads": [{"name": "p", "payload": {"a": 1}, "expect": {"match": true},
        "deviations": [{"impl": "other", "sections": ["evaluate"], "expect": {"evaluate": {"match": false}}, "reason": "r"}]}]
    }""")

    def response(self, match):
        return {"id": "c#p", "build": {"ok": True}, "evaluate": {"match": match, "exception": {"detail": "native"}}}

    def test_pass_fail_and_deviation(self):
        req, case, payload = run.to_requests(self.CASE)[0]
        golden = {"c#p": {"id": "c#p", "build": {"ok": True}, "evaluate": {"match": True, "exception": {"detail": "other text"}}}}
        self.assertEqual(run.check(req, case, payload, self.response(True), golden, "x", "full")[0], "pass")
        status, problems, _ = run.check(req, case, payload, self.response(False), golden, "x", "full")
        self.assertEqual(status, "fail")
        self.assertTrue(any(p.startswith("spec") for p in problems))
        self.assertTrue(any(p.startswith("golden") for p in problems))
        status, problems, reasons = run.check(req, case, payload, self.response(False), golden, "other", "full")
        self.assertEqual((status, problems, reasons), ("deviation", [], ["r"]))

    def test_match_profile_ignores_other_fields(self):
        req, case, payload = run.to_requests(self.CASE)[0]
        resp = {"id": "c#p", "build": {"ok": True, "x": 1}, "evaluate": {"match": True}}
        golden = {"c#p": {"id": "c#p", "build": {"ok": True}, "evaluate": {"match": True, "operatorName": "equal"}}}
        self.assertEqual(run.check(req, case, payload, resp, golden, "x", "match")[0], "pass")
        self.assertEqual(run.check(req, case, payload, resp, golden, "x", "full")[0], "fail")

    def test_partially_unsupported(self):
        req, case, payload = run.to_requests(self.CASE)[0]
        golden = {"c#p": {"id": "c#p", "build": {"ok": True}, "evaluate": {"match": True}}}
        resp = {"id": "c#p", "build": {"ok": True}, "evaluate": {"unsupported": "why"}}
        self.assertEqual(run.check(req, case, payload, resp, golden, "x", "match"), ("unsupported", ["why"], []))
        resp = {"id": "c#p", "build": {"ok": False}, "evaluate": {"unsupported": "why"}}
        self.assertEqual(run.check(req, case, payload, resp, golden, "x", "match")[0], "fail", "build is still checked")

    def test_unclassified_is_always_a_failure(self):
        req, case, payload = run.to_requests(self.CASE)[0]
        resp = {"id": "c#p", "build": {"ok": True}, "evaluate": {"match": True, "exception": {"code": "UNCLASSIFIED"}}}
        self.assertEqual(run.check(req, case, payload, resp, None, "x", "full")[0], "fail")

    def test_adapter_error_and_unsupported(self):
        req, case, payload = run.to_requests(self.CASE)[0]
        self.assertEqual(run.check(req, case, payload, {"id": "c#p", "adapterError": "boom"}, None, "x", "full")[0], "error")
        self.assertEqual(run.check(req, case, payload, {"id": "c#p", "unsupported": "n/a"}, None, "x", "full")[0], "unsupported")


class CaseLoadingTest(unittest.TestCase):
    def load(self, cases):
        with tempfile.TemporaryDirectory() as d:
            Path(d, "a.json").write_text(json.dumps({"cases": cases}))
            return run.load_cases(Path(d))

    def test_rejects_invalid_cases(self):
        good = {"id": "a", "filter": {}}
        self.assertEqual(len(self.load([good])[0]), 1)
        for bad in ([good, good],
                    [{"id": "a", "filter": {}, "unknown": 1}],
                    [{"id": "a"}],
                    [{"id": "a", "filter": {}, "filterText": ""}],
                    [{"id": "a", "filter": {}, "format": "yaml"}],
                    [{"id": "a", "filter": {}, "expect": {"evaluate": {}}}],
                    [{"id": "a", "filter": {}, "payloads": [{"name": "p"}]}],
                    [{"id": "a", "filter": {}, "deviations": [{"impl": "go"}]}]):
            with self.assertRaises(run.CaseError, msg=bad):
                self.load(bad)

    def test_suite_hash_changes_with_content(self):
        self.assertNotEqual(self.load([{"id": "a", "filter": {}}])[1], self.load([{"id": "b", "filter": {}}])[1])


class EndToEndTest(unittest.TestCase):
    def test_fake_adapter(self):
        with tempfile.TemporaryDirectory() as d:
            cases = Path(d, "cases")
            cases.mkdir()
            Path(cases, "a.json").write_text(json.dumps({"cases": [
                {"id": "x", "filter": {"eq": {"field": "$.a", "value": 1}},
                 "payloads": [{"name": "p", "payload": {"a": 1}, "expect": {"match": True}}]}]}))
            adapter = Path(d, "adapter.py")
            adapter.write_text(textwrap.dedent("""
                import json, sys
                for line in sys.stdin:
                    req = json.loads(line)
                    if req.get("hello"):
                        print(json.dumps({"id": req["id"], "implementation": {"name": "fake"}}))
                    else:
                        print(json.dumps({"id": req["id"], "build": {"ok": True}, "evaluate": {"match": MATCH}}))
            """))
            cmd = f'"{sys.executable}" "{adapter}"'
            adapter.write_text(adapter.read_text().replace("MATCH", "True"))
            golden = Path(d, "golden.json")
            base = ["--impl", "fake", "--adapter", cmd, "--cases", str(cases), "--golden", str(golden)]
            self.assertEqual(run.main(base + ["--record-golden"]), 0)
            self.assertEqual(run.main(base), 0)
            adapter.write_text(adapter.read_text().replace("True}}", "False}}"))
            self.assertEqual(run.main(base), 1)
            Path(cases, "a.json").write_text(Path(cases, "a.json").read_text().replace('"x"', '"y"'))
            self.assertEqual(run.main(base), 2, "golden from another suite version is rejected")


if __name__ == "__main__":
    unittest.main()
