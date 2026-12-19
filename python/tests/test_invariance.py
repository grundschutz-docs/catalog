"""The three invariances of section 7."""

import json
import unittest

from helpers import StateTestCase, U_R1, cat, req1, stmt


def reorder(obj):
    """Reverse the key order of every object (lists keep their order)."""
    if isinstance(obj, dict):
        return {k: reorder(obj[k]) for k in reversed(list(obj))}
    if isinstance(obj, list):
        return [reorder(v) for v in obj]
    return obj


def diff_fields(a, b):
    return sorted(k for k in set(a) | set(b) if a.get(k) != b.get(k))


class InvarianceTest(StateTestCase):
    def test_reordered_keys_and_white_space(self):
        c = cat()
        _, fa, book_a = self.run_state(raw_catalog=json.dumps(c, separators=(",", ":")), sub="a")
        raw = json.dumps(reorder(c), indent="\t", ensure_ascii=True).replace("\n", "\r\n  ")
        _, fb, book_b = self.run_state(raw_catalog=" \n" + raw + "\n\t ", sub="b")
        self.assertEqual(book_a, book_b)
        self.assertEqual(fa, fb)

    def test_renumbered_requirement(self):
        a, fa, _ = self.run_state(sub="a")
        c = cat()
        r = req1(c)
        r["id"] = "P.1.7"
        for k, p in enumerate(r["params"]):
            p["id"] = "p.1.7-prm%d" % (k + 1)
        s = stmt(r)
        s["prose"] = s["prose"].replace("p.1.1-prm1", "p.1.7-prm1")
        r["controls"][0]["links"] = [{"href": "#P.1.7", "rel": "required"}]
        c0 = cat()
        req1(c0)["controls"][0]["links"] = [{"href": "#P.1.1", "rel": "required"}]
        a, fa, _ = self.run_state(c0, sub="a2")
        b, fb, _ = self.run_state(c, sub="b")
        self.assertEqual(len(a), len(b))
        changed = [(x["uuid"], diff_fields(x, y)) for x, y in zip(a, b) if x != y]
        self.assertEqual(changed, [(U_R1, ["kennung"])])

    def test_renumbered_requirement_uuid_form(self):
        def build(label, pid):
            c = cat()
            r = req1(c)
            r["id"] = "_" + U_R1
            r["props"].append({"name": "label", "value": label})
            r["params"][0]["id"] = pid
            stmt(r)["prose"] = "Text {{ insert: param, %s }}." % pid
            return c
        a, _, _ = self.run_state(build("P.1.1", "_77777777-7777-4777-8777-777777777777"), sub="a")
        b, _, _ = self.run_state(build("P.1.4", "_77777777-7777-4777-8777-777777777777"), sub="b")
        changed = [(x["uuid"], diff_fields(x, y)) for x, y in zip(a, b) if x != y]
        self.assertEqual(changed, [(U_R1, ["kennung"])])

    def test_parameter_label_changed(self):
        a, fa, _ = self.run_state(sub="a")
        c = cat()
        r = req1(c)
        r["params"][1]["label"] = "einer neuen Frist"
        s = stmt(r)
        for p in s["props"]:
            if p["name"] == "result_specification":
                p["value"] = "binnen {{einer neuen Frist}}"
        b, fb, _ = self.run_state(c, sub="b")
        changed = [(x["uuid"], diff_fields(x, y)) for x, y in zip(a, b) if x != y]
        self.assertEqual(changed, [(U_R1, ["parameter"])])
        x = [e for e in a if e.get("uuid") == U_R1][0]
        y = [e for e in b if e.get("uuid") == U_R1][0]
        self.assertEqual(x["parameter"][0], y["parameter"][0])
        self.assertEqual(x["parameter"][1]["alt"], y["parameter"][1]["alt"])
        self.assertEqual(x["texte"], y["texte"])
        self.assertEqual(x["bindung"], y["bindung"])

    def test_parameter_label_changed_in_statement_changes_ersatz(self):
        a, _, _ = self.run_state(sub="a")
        c = cat()
        req1(c)["params"][0]["label"] = "einer Norm"
        for p in stmt(req1(c))["props"]:
            if p["name"] == "result":
                p["value"] = "Regeln nach {{einer Norm}}"
        b, _, _ = self.run_state(c, sub="b")
        changed = [(x["uuid"], diff_fields(x, y)) for x, y in zip(a, b) if x != y]
        self.assertEqual(changed, [(U_R1, ["ersatz", "parameter"])])


if __name__ == "__main__":
    unittest.main()
