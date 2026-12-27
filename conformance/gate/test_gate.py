#!/usr/bin/env python3
"""Runs the gate's script (scripts/freigabe-vorschlag.sh) on BSI states made up for this test.

Each case puts one commit on top of the BSI commit released last, in a throwaway copy of the BSI
clone, and runs the script in a throwaway clone of this repository. Nothing depends on what the BSI
published since, so a new released state does not break the cases. Neither repository is changed.

The replay, the differential test and the mutations harness take minutes and run in CI on their
own. One case, the content change, runs them for real. In the cases named "stub" they are replaced
by small stand-ins, which also lets them fail on demand.

Usage: python3.15 conformance/gate/test_gate.py <BSI clone>
Needs go, and tests the tracked files as they are in the working tree, committed or not.
"""
import concurrent.futures
import json
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import time
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
BSI = None  # the BSI clone, set at the end from the argument
FOLDER = "conformance/states/freigabe"
STATES = "conformance/states"
CATALOG = "control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json"
MAPPING = "control_layer/Mappings/IT-GS2023-zu-GSpp/ITGS-to-GS++-mapping_collection.json"
PERSON = "A Person <person@example.org>"
BOT = "grundschutz-docs-freigabe[bot] <371425278+grundschutz-docs-freigabe[bot]@users.noreply.github.com>"
# No setting of the machine, and no ACCEPT_HALT, reaches the script unless a case sets it.
ENV = {k: v for k, v in os.environ.items() if not k.startswith("GIT_") and k != "ACCEPT_HALT"}
ENV |= {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1", "PYTHONDONTWRITEBYTECODE": "1",
        "PYTHON": sys.executable}

# Stand-ins for one of the programs the script calls; {tool} is the real one.
REJECTS = """#!/bin/sh
echo "stub: rejected" >&2; exit 1
"""
DISAGREES = """#!/bin/sh
"{tool}" "$@" || exit
while [ "$1" != -out ]; do shift; done
echo "{{}}" >> "$2"
"""
FAILS_AT = """#!/bin/sh
case "$* " in "%s "*) echo "stub: $1 failed"; exit %d ;; esac
exec "{tool}" "$@"
"""
STUB_REPLAY = """#!/bin/sh
case " ${STUB_FAIL:-} " in *" replay "*) echo "stub: replay failed"; exit 1 ;; esac
"""
STUB_DIFFERENTIAL = """import os, sys
if "differential" in os.environ.get("STUB_FAIL", "").split():
    print("stub: differential failed"); sys.exit(1)
"""
STUB_MUTATIONS = """import os, pathlib, sys
name, work = ("mapping", sys.argv[3]) if sys.argv[1] == "--mapping" else ("mutations", sys.argv[2])
if name in os.environ.get("STUB_FAIL", "").split():
    pathlib.Path(work).mkdir(parents=True)
    (pathlib.Path(work) / "outcomes.tsv").write_text(name + " outcomes\\n")
    print("stub: " + name + " failed"); sys.exit(1)
"""


def git(repo, *args, env=None, data=None):
    p = subprocess.run(["git", "-C", str(repo), *args], input=data, capture_output=True, env=ENV | (env or {}))
    if p.returncode:
        raise RuntimeError(f"git {args}: {p.stderr.decode()}")
    return p.stdout.decode("utf-8", "surrogateescape").rstrip("\n")


def controls(node):
    """Every requirement of the catalog, also the nested ones."""
    for c in node.get("controls", []):
        yield c
        yield from controls(c)
    for g in node.get("groups", []):
        yield from controls(g)


# The changes. Each takes the parsed catalog and mapping file of the released state and edits them.
def new_text(catalog, mapping):
    """Content only: a longer guidance text and another relationship."""
    guidance = [p for c in controls(catalog["catalog"]) for p in c["parts"] if p["name"] == "guidance" and p.get("prose")]
    guidance[-1]["prose"] += " " + guidance[-1]["prose"]
    entries = mapping["mapping-collection"]["mappings"][0]["maps"]
    next(e for e in entries if e["relationship"] == "subset-of")["relationship"] = "equal-to"


def new_catalog_field(catalog, mapping):
    next(controls(catalog["catalog"]))["gate-test-field"] = "new"


def new_mapping_field(catalog, mapping):
    mapping["mapping-collection"]["mappings"][0]["maps"][0]["gate-test-field"] = "new"


def new_fields(catalog, mapping):
    new_catalog_field(catalog, mapping)
    new_mapping_field(catalog, mapping)


def new_file(catalog, mapping):
    """A namespace file the released state does not have; bsi_state adds it."""
    return {"documentation/namespaces/gate_test.csv": "Begriff,Definition\r\nA,B\r\n"}


def target_gone(catalog, mapping):
    """The requirement a mapping points to is taken out; the mapping file stays as it is."""
    target = mapping["mapping-collection"]["mappings"][0]["maps"][0]["targets"][0]
    uuid = next(p["value"] for p in target["props"] if p["name"] == "alt-identifier")

    def remove(node):
        kept = [c for c in node.get("controls", [])
                if not any(p["name"] == "alt-identifier" and p["value"] == uuid for p in c.get("props", []))]
        found = len(kept) != len(node.get("controls", []))
        if found:
            node["controls"] = kept
            if not kept:
                del node["controls"]
        return found or any(remove(n) for n in node.get("controls", []) + node.get("groups", []))

    if not remove(catalog["catalog"]):
        raise RuntimeError("the target of the first mapping is not in the catalog")


class World:
    """The throwaway repositories and what every case left behind."""

    def __init__(self, tmp):
        self.tmp = tmp
        self.tools = tmp / "tools"
        for tool in ("freigabe", "formguard", "factbook"):
            subprocess.run(["go", "build", "-o", str(self.tools / tool), f"./cmd/{tool}"], cwd=ROOT, check=True)
        # "origin": main is the commit checked out here plus the changes of tracked files.
        self.origin = tmp / "origin.git"
        git(ROOT, "clone", "-q", "--bare", "--shared", str(ROOT), str(self.origin))
        work = {"GIT_DIR": str(self.origin), "GIT_WORK_TREE": str(ROOT), "GIT_INDEX_FILE": str(tmp / "index")}
        git(ROOT, "read-tree", "HEAD", env=work)
        git(ROOT, "add", "-u", env=work)
        self.main = self.commit(self.origin, git(ROOT, "write-tree", env=work), git(self.origin, "rev-parse", "HEAD"))
        git(self.origin, "update-ref", "refs/heads/main", self.main)
        git(self.origin, "symbolic-ref", "HEAD", "refs/heads/main")
        self.bsi = tmp / "bsi.git"
        git(ROOT, "clone", "-q", "--bare", "--shared", str(BSI), str(self.bsi))
        self.released = json.loads((ROOT / FOLDER / "freigabe.json").read_text())["bsi_commit"]

    @staticmethod
    def commit(repo, tree, *parents, hours=0):
        when = f"{int(time.time()) - hours * 3600} +0000"
        who = {f"GIT_{r}_{k}": v for r in ("AUTHOR", "COMMITTER")
               for k, v in (("NAME", "Gate Test"), ("EMAIL", "test@example.org"), ("DATE", when))}
        return git(repo, "commit-tree", tree, *[a for p in parents for a in ("-p", p)], "-m", "gate test", env=who)

    def bsi_state(self, name, change, hours, orphan):
        """A branch of the BSI copy: the released commit plus one with the change. Returns that commit."""
        files = {}
        if change:
            catalog, mapping = (json.loads((ROOT / FOLDER / p).read_text()) for p in (CATALOG, MAPPING))
            before = json.dumps(catalog), json.dumps(mapping)
            files |= change(catalog, mapping) or {}
            for path, value, old in ((CATALOG, catalog, before[0]), (MAPPING, mapping, before[1])):
                if json.dumps(value) != old:
                    files[path] = json.dumps(value, ensure_ascii=False, indent=2) + "\n"
        else:
            files["gate-test.txt"] = "not an input\n"
        index = {"GIT_INDEX_FILE": str(self.tmp / f"bsi-index-{name}")}
        git(self.bsi, "read-tree", self.released, env=index)
        for path, text in files.items():
            blob = git(self.bsi, "hash-object", "-w", "--stdin", data=text.encode())
            git(self.bsi, "update-index", "--add", "--cacheinfo", f"100644,{blob},{path}", env=index)
        tree = git(self.bsi, "write-tree", env=index)
        commit = self.commit(self.bsi, tree, *([] if orphan else [self.released]), hours=hours)
        git(self.bsi, "update-ref", f"refs/heads/{name}", commit)
        return commit

    def run(self, name, change=None, hours=2, orphan=False, stub=False, fail="", accept="", offered=False,
            replace=None, spoil=None):
        """Runs the script on one BSI state. accept: "this" state or "other"; replace: stand-ins for
        programs, by name; spoil: called with the result just before the run."""
        r = Result()
        r.world, r.name = self, name
        r.bsi = self.bsi_state(name, change, hours, orphan)
        origin = self.origin
        if offered:
            origin = self.tmp / f"{name}-origin.git"
            git(self.origin, "clone", "-q", "--bare", "--shared", str(self.origin), str(origin))
            git(origin, "update-ref", f"refs/heads/freigabe/{r.bsi[:12]}", self.main)
        r.repo, r.out = self.tmp / name, self.tmp / f"{name}-out"
        git(self.origin, "clone", "-q", "--shared", "-b", "main", str(origin), str(r.repo))
        person, email = PERSON[:-1].split(" <")
        git(r.repo, "config", "user.name", person)
        git(r.repo, "config", "user.email", email)
        if stub:
            for path, text in (("replay-states.sh", STUB_REPLAY), ("differential.py", STUB_DIFFERENTIAL),
                               ("mutations.py", STUB_MUTATIONS)):
                (r.repo / "scripts" / path).write_text(text)
            git(r.repo, "commit", "-q", "-a", "-m", "stubs")
        r.start = git(r.repo, "rev-parse", "HEAD")
        programs = {t: str(self.tools / t) for t in ("freigabe", "formguard", "factbook")}
        programs["factbook-py"] = str(r.repo / "python/factbook-py")
        for program, text in (replace or {}).items():
            path = self.tmp / f"{name}-{program}"
            path.write_text(text.format(tool=programs[program]))
            path.chmod(0o755)
            programs[program] = str(path)
        if spoil:
            spoil(r)
        env = ENV | {"STUB_FAIL": fail}
        if accept:
            env["ACCEPT_HALT"] = r.bsi if accept == "this" else self.released
        p = subprocess.run(["sh", "scripts/freigabe-vorschlag.sh", str(self.bsi), name, str(r.out),
                            *programs.values()],
                           cwd=r.repo, env=env, stdin=subprocess.DEVNULL, capture_output=True, text=True)
        r.code, r.log = p.returncode, p.stdout + p.stderr
        r.verdict = json.loads(r.text("urteil.json") or "{}")
        r.after = git(r.repo, "rev-parse", "HEAD"), git(r.repo, "status", "--porcelain")
        return r


class Result:
    def text(self, name):
        path = self.out / name
        return path.read_text() if path.exists() else None

    def files(self):
        return sorted(p.name for p in self.out.iterdir())

    def release(self):
        """The release commit, taken from the bundle the way the job "melden" does it."""
        git(self.repo, "bundle", "verify", "-q", str(self.out / "freigabe.bundle"))
        git(self.repo, "fetch", "-q", str(self.out / "freigabe.bundle"), "HEAD")
        return git(self.repo, "rev-parse", "FETCH_HEAD")

    def added(self, name):
        """Lines the release adds to a file in conformance/states."""
        before, after = (git(self.repo, "show", f"{c}:{STATES}/{name}").splitlines() for c in (self.start, self.release()))
        assert after[:len(before)] == before, f"{name}: earlier lines changed"
        return after[len(before):]


def used_out(r):
    r.out.mkdir()
    (r.out / "old").write_text("from an earlier run\n")


def unsaved_work(r):
    (r.repo / "README.md").write_text("unsaved\n")


def no_origin(r):
    git(r.repo, "remote", "set-url", "origin", str(r.repo) + "-missing")


CASES = {
    "quiet": {},
    "fresh": dict(change=new_text, hours=0),
    "rewritten": dict(change=new_text, orphan=True),
    "offered": dict(change=new_text, offered=True),
    "content": dict(change=new_text),
    "form": dict(change=new_catalog_field),
    "mapping-form": dict(change=new_mapping_field),
    "both-forms": dict(change=new_fields),
    "target-gone": dict(change=target_gone),
    "new-file": dict(change=new_file),
    "used-out": dict(change=new_text, spoil=used_out),
    "unsaved-work": dict(change=new_text, spoil=unsaved_work),
    "no-origin": dict(change=new_text, spoil=no_origin),
    "reader-rejects": dict(change=new_text, stub=True, replace={"factbook-py": REJECTS}),
    "go-reader-rejects": dict(change=new_text, stub=True, replace={"factbook": REJECTS}),
    "readers-disagree": dict(change=new_text, stub=True, replace={"factbook-py": DISAGREES}),
    "erzeugen-fails": dict(change=new_text, stub=True, replace={"freigabe": FAILS_AT % ("erzeugen", 1)}),
    "pruefen-fails": dict(change=new_text, stub=True, replace={"freigabe": FAILS_AT % ("pruefen", 1)}),
    # Exit 2 is an error of the guard, not a halt a person may accept.
    "guard-breaks": dict(change=new_text, stub=True, accept="this", replace={"formguard": FAILS_AT % ("check -catalog", 2)}),
    "guard-breaks-mapping": dict(change=new_text, stub=True, accept="this",
                                 replace={"formguard": FAILS_AT % ("check -mapping", 2)}),
    "bericht-fails": dict(change=new_text, stub=True, replace={"freigabe": FAILS_AT % ("bericht", 1)}),
    "accept-other": dict(change=new_catalog_field, accept="other"),
    "accept-stub": dict(change=new_fields, accept="this", stub=True),
    "accept-moved-stub": dict(change=new_catalog_field, accept="this", stub=True, fail="mutations mapping"),
    "accept-replay-stub": dict(change=new_catalog_field, accept="this", stub=True, fail="replay"),
    "replay-stub": dict(change=new_text, stub=True, fail="replay"),
    "differential-stub": dict(change=new_text, stub=True, fail="differential"),
    "mutations-stub": dict(change=new_text, stub=True, fail="mutations"),
    "mapping-stub": dict(change=new_text, stub=True, fail="mapping"),
}


class Gate(unittest.TestCase):
    maxDiff = None

    @classmethod
    def setUpClass(cls):
        tmp = tempfile.TemporaryDirectory(prefix="gate-")
        cls.addClassCleanup(tmp.cleanup)
        world = World(pathlib.Path(tmp.name).resolve())
        with concurrent.futures.ThreadPoolExecutor(min(4, os.cpu_count() or 1)) as pool:
            # The slow case first, so that the others run beside it.
            order = sorted(CASES, key=lambda n: n != "content")
            jobs = {n: pool.submit(world.run, n, **CASES[n]) for n in order}
            cls.results = {n: j.result() for n, j in jobs.items()}

    def result(self, name, verdict, code=0):
        r = self.results[name]
        self.assertEqual((r.code, r.verdict.get("urteil")), (code, verdict), f"{name}: {r.verdict}\n{r.log}\n{r.text('gruende.txt')}")
        return r

    def halt(self, name, verdict, *reasons):
        r = self.result(name, verdict)
        self.assertEqual(r.files(), ["gruende.txt", "urteil.json"])
        self.assertEqual(r.verdict["commit"], r.bsi)
        for text in reasons:
            self.assertIn(text, r.verdict["grund"] + "\n" + r.text("gruende.txt"))
        return r

    def test_every_case_leaves_the_repository_as_it_was(self):
        for name, r in self.results.items():
            with self.subTest(name):
                self.assertEqual(r.after, (r.start, " M README.md" if name == "unsaved-work" else ""), r.log)

    def test_refuses_to_start(self):
        for name, text in (("used-out", "is not empty"), ("unsaved-work", "working tree is not clean")):
            with self.subTest(name):
                r = self.results[name]
                self.assertEqual((r.code, r.verdict), (2, {}), r.log)
                self.assertIn(text, r.log)

    def test_origin_does_not_answer(self):
        """Not the same as "no such branch": the state may have been offered already."""
        r = self.result("no-origin", "halt-fehler")
        self.assertIn("ls-remote", r.verdict["grund"])

    def test_nothing_new(self):
        self.assertEqual(self.result("quiet", "nichts").files(), ["urteil.json"])

    def test_settle_time_not_over(self):
        self.assertEqual(self.result("fresh", "warten").files(), ["urteil.json"])

    def test_rewritten_history(self):
        self.assertEqual(self.result("rewritten", "halt-historie").files(), ["urteil.json"])

    def test_offered_before(self):
        r = self.result("offered", "offen")
        self.assertEqual(r.files(), ["urteil.json"])
        self.assertIn(f"freigabe/{r.bsi[:12]}", r.verdict["grund"])

    def test_new_form_of_the_catalog(self):
        r = self.halt("form", "halt-form", "gate-test-field")
        self.assertNotIn("Mapping file:", r.text("gruende.txt"))

    def test_new_form_of_the_mapping_file(self):
        self.halt("mapping-form", "halt-mapping", "gate-test-field", "which the BSI changed", "quiet about the catalog")

    def test_both_forms_are_named_in_one_halt(self):
        r = self.halt("both-forms", "halt-mapping", "stopped at the catalog as well")
        mapping, catalog = r.text("gruende.txt").split("Catalog and namespace files:")
        self.assertIn("gate-test-field", mapping)
        self.assertIn("gate-test-field", catalog)

    def test_target_taken_out_of_the_catalog(self):
        self.halt("target-gone", "halt-mapping", "did not change, but it no longer fits the catalog")

    def test_content_change_becomes_a_release(self):
        """The whole way with the real checks, up to what the job "melden" pushes."""
        r = self.result("content", "freigabe")
        self.assertEqual(r.files(), ["basis", "body.md", "freigabe.bundle", "kommentar.md", "urteil.json"])
        self.assertEqual(r.text("basis").strip(), r.start)
        commit = r.release()
        self.assertEqual(git(r.repo, "rev-list", "--parents", "-n", "1", commit).split()[1:], [r.start])
        self.assertEqual(git(r.repo, "log", "-1", "--format=%an <%ae>|%cn <%ce>", commit), f"{BOT}|{BOT}")
        subject, body = git(r.repo, "log", "-1", "--format=%s%n%b", commit).split("\n", 1)
        self.assertRegex(subject, r"^chore\(freigabe\): release the BSI state of \d{4}-\d\d-\d\d$")
        self.assertIn(r.bsi, body)
        self.assertNotIn("by hand", body)
        # "melden" refuses every path outside its list; the list is read from the workflow itself.
        workflow = (ROOT / ".github/workflows/freigabe.yml").read_text()
        allowed = re.findall(r"-e '(\^conformance/states/[^']+)'", workflow)
        self.assertGreaterEqual(len(allowed), 4)
        for path in git(r.repo, "diff", "--no-renames", "--name-only", r.start, commit).splitlines():
            self.assertTrue(any(re.search(a, path) for a in allowed), f"melden would refuse {path}")
        # Byte for byte what the BSI has, the carriage returns of its CSV files included.
        released = json.loads(git(r.repo, "show", f"{commit}:{FOLDER}/freigabe.json"))
        self.assertEqual(released["bsi_commit"], r.bsi)
        paths = [p for p in git(r.repo, "ls-tree", "-r", "--name-only", "-z", commit, f"{FOLDER}/").split("\0")
                 if p and p != f"{FOLDER}/freigabe.json"]
        self.assertGreater(len(paths), 2)
        for p in paths:
            self.assertEqual(git(r.repo, "rev-parse", f"{commit}:{p}"),
                             git(r.world.bsi, "rev-parse", f"{r.bsi}:{p.removeprefix(FOLDER + '/')}"), p)
        vector, = r.added("factbook-vectors")
        self.assertEqual(vector.split()[:2], [r.bsi, released["fb1"]])

    def test_new_file_halts_and_does_not_stay_behind(self):
        self.halt("new-file", "halt-form", "gate_test")

    def test_the_readers_must_agree(self):
        self.halt("reader-rejects", "halt-leser", "the Python reader rejected the state", "stub: rejected")
        self.halt("go-reader-rejects", "halt-leser", "the Go reader rejected the state", "stub: rejected")
        r = self.result("readers-disagree", "halt-leser")
        self.assertIn("different fact books", r.verdict["grund"])

    def test_accepting_another_state_is_refused(self):
        r = self.results["accept-other"]
        self.assertEqual(r.code, 2, r.log)
        self.assertIn("the newest state is " + r.bsi, r.log)
        self.assertEqual(r.files(), ["urteil.json"])

    def test_accepted_by_hand(self):
        r = self.result("accept-stub", "freigabe")
        self.assertEqual(r.files(), ["basis", "body.md", "freigabe.bundle", "gruende.txt", "kommentar.md", "urteil.json"])
        self.assertIn("accepted by hand: halt-mapping halt-form", r.verdict["grund"])
        self.assertIn("TODO", r.text("body.md"))
        self.assertIn("Mapping file:", r.text("gruende.txt"))
        self.assertIn("Catalog and namespace files:", r.text("gruende.txt"))
        commit = r.release()
        self.assertEqual(git(r.repo, "log", "-1", "--format=%an <%ae>|%cn <%ce>", commit), f"{PERSON}|{PERSON}")
        self.assertIn("Accepted by hand: halt-mapping halt-form.", git(r.repo, "log", "-1", "--format=%b", commit))
        self.assertEqual(r.added("expected-stops"), [r.bsi])
        self.assertEqual(r.added("expected-mapping-stops"), [r.bsi])
        for name in ("accepted-form.json", "accepted-mapping-form.json"):
            self.assertIn("gate-test-field", git(r.repo, "show", f"{commit}:{STATES}/{name}"), name)

    def test_accepted_by_hand_keeps_moved_outcomes_for_review(self):
        r = self.result("accept-moved-stub", "freigabe")
        for name in ("mutations.txt", "mapping-mutations.txt"):
            self.assertIn("stub:", r.text(name) or "", name)
            self.assertIn(f"/{name}", r.log)
        self.assertEqual(r.text("outcomes.tsv"), "mutations outcomes\n")
        self.assertEqual(r.text("mapping-outcomes.tsv"), "mapping outcomes\n")
        self.assertEqual(r.added("expected-stops"), [r.bsi])
        self.assertEqual(r.added("expected-mapping-stops"), [])

    def test_accepted_by_hand_still_halts_at_every_other_check(self):
        r = self.result("accept-replay-stub", "halt-nachlauf")
        self.assertNotIn("freigabe.bundle", r.files())

    def test_failing_checks_halt(self):
        for name, verdict, text in (("erzeugen-fails", "halt-erzeugen", "stub: erzeugen failed"),
                                    ("pruefen-fails", "halt-pruefen", "stub: pruefen failed"),
                                    ("bericht-fails", "halt-fehler", "stub: bericht failed"),
                                    ("guard-breaks", "halt-form", "the form guard failed (exit 2)"),
                                    ("guard-breaks-mapping", "halt-fehler", "failed on the mapping file (exit 2)"),
                                    ("replay-stub", "halt-nachlauf", "stub: replay failed"),
                                    ("differential-stub", "halt-leser", "stub: differential failed"),
                                    ("mutations-stub", "halt-pruefstand", "stub: mutations failed"),
                                    ("mapping-stub", "halt-pruefstand", "stub: mapping failed")):
            with self.subTest(name):
                self.halt(name, verdict, text)


if __name__ == "__main__":
    if len(sys.argv) < 2 or not (pathlib.Path(sys.argv[1]) / ".git").exists() or not shutil.which("go"):
        sys.exit("usage: test_gate.py <BSI clone> [unittest options]; needs go")
    BSI = pathlib.Path(sys.argv.pop(1)).resolve()
    unittest.main()
