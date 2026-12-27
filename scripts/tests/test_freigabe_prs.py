import datetime
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parents[1] / "freigabe-prs.sh"
WAITS, NO_PR, CONFLICT = ("Freigabe wartet", "Freigabe: Zweig ohne offenen Pull Request",
                          "Freigabe: Pull Request mit Konflikt")

# Stands in for gh: answers lists from state.json through the real jq, writes down everything else.
GH = """#!{python}
import json, os, subprocess, sys
a = sys.argv[1:]
state = json.load(open(os.environ["FAKE"] + "/state.json"))
def opt(name):
    return a[a.index(name) + 1] if name in a else None
if a[:2] in (["pr", "list"], ["issue", "list"]):
    rows = state[a[0]]
    if opt("--head"):
        rows = [r for r in rows if r["headRefName"] == opt("--head")]
    if opt("--search"):
        rows = [r for r in rows if '"' + r["title"] + '" in:title' == opt("--search")]
    sys.exit(subprocess.run(["jq", "-r", opt("--jq")], input=json.dumps(rows), text=True).returncode)
with open(os.environ["FAKE"] + "/calls", "a") as f:
    f.write(json.dumps(a) + "\\n")
"""


def pr(number, branch, days=0, mergeable="MERGEABLE"):
    created = datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(days=days)
    return {"number": number, "headRefName": branch, "mergeable": mergeable,
            "createdAt": created.strftime("%Y-%m-%dT%H:%M:%SZ")}


@unittest.skipUnless(shutil.which("jq"), "needs jq")
class LookAfter(unittest.TestCase):
    def run_script(self, *args, prs=(), issues=()):
        with tempfile.TemporaryDirectory() as d:
            gh = pathlib.Path(d, "gh")
            gh.write_text(GH.replace("{python}", sys.executable), encoding="utf-8")
            gh.chmod(0o755)
            pathlib.Path(d, "state.json").write_text(json.dumps(
                {"pr": list(prs), "issue": [{"number": 90 + i, "title": t} for i, t in enumerate(issues)]}))
            env = dict(os.environ, FAKE=d, GH_REPO="o/r", PATH=d + os.pathsep + os.environ["PATH"])
            r = subprocess.run(["sh", str(SCRIPT), *args], capture_output=True, text=True, env=env)
            self.assertEqual(r.returncode, 0, r.stderr)
            calls = pathlib.Path(d, "calls")
            return [json.loads(x) for x in calls.read_text().splitlines()] if calls.exists() else []

    def created(self, calls):
        return [c[c.index("--title") + 1] for c in calls if c[:2] == ["issue", "create"]]

    def closed(self, calls):
        return [c[2] for c in calls if c[:2] == ["issue", "close"]]

    def test_waiting_pull_request_needs_nothing(self):
        self.assertEqual(self.run_script("offen", "freigabe/b", prs=[pr(1, "freigabe/b", 6)]), [])

    def test_oldest_waits_too_long(self):
        prs = [pr(2, "freigabe/b"), pr(1, "freigabe/a", 8), pr(3, "feat/x", 30)]
        self.assertEqual(self.created(self.run_script("offen", "freigabe/b", prs=prs)), [WAITS])

    def test_other_pull_requests_do_not_count(self):
        prs = [pr(2, "freigabe/b"), pr(3, "feat/x", 30)]
        self.assertEqual(self.run_script("offen", "freigabe/b", prs=prs), [])

    def test_conflict(self):
        prs = [pr(2, "freigabe/b", mergeable="CONFLICTING")]
        self.assertEqual(self.created(self.run_script("offen", "freigabe/b", prs=prs)), [CONFLICT])
        self.assertEqual(self.run_script("offen", "freigabe/b", prs=prs, issues=[CONFLICT]), [])

    def test_conflict_unknown_changes_nothing(self):
        prs = [pr(2, "freigabe/b", mergeable="UNKNOWN")]
        self.assertEqual(self.run_script("offen", "freigabe/b", prs=prs, issues=[CONFLICT]), [])

    def test_conflict_over(self):
        self.assertEqual(self.closed(self.run_script("offen", "freigabe/b", prs=[pr(2, "freigabe/b")], issues=[CONFLICT])), ["90"])

    def test_branch_without_pull_request(self):
        prs = [pr(1, "freigabe/a")]
        self.assertEqual(self.created(self.run_script("offen", "freigabe/b", prs=prs)), [NO_PR])
        self.assertEqual(self.closed(self.run_script("offen", "freigabe/a", prs=prs, issues=[NO_PR])), ["90"])

    def test_new_one_is_named_in_the_older_ones_only(self):
        prs = [pr(1, "freigabe/a"), pr(2, "freigabe/b"), pr(3, "feat/x")]
        calls = self.run_script("neu", "freigabe/b", "https://example.org/2", prs=prs)
        self.assertEqual([c[1] for c in calls], ["repos/o/r/issues/1/comments"])
        self.assertIn("https://example.org/2", " ".join(calls[0]))

    def test_released_closes_every_issue(self):
        calls = self.run_script("nichts", issues=[WAITS, NO_PR, CONFLICT, "Something else"])
        self.assertEqual(self.closed(calls), ["90", "91", "92"])

    def test_usage(self):
        for args in ([], ["offen"], ["neu", "freigabe/b"], ["x"]):
            self.assertEqual(subprocess.run(["sh", str(SCRIPT), *args], capture_output=True).returncode, 2)


if __name__ == "__main__":
    unittest.main()
