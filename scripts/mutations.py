#!/usr/bin/env python3
"""Attacks the form guard with changes to a real BSI state and finds its blind spots.

Every mutation in the attack list changes one thing in a copy of a real state. Three
independent checks can notice a change: the form guard stops, the readers reject the
state, or the fact book records a new contradiction (`widersprueche`). A change that
passes all three and still changes the fact book is silent. For a change of form that
is a blind spot: the guard let a new form through and it reached the data unnoticed.

Verdict per mutation, by its class:
  form     ok unless silent (blind spot)
  content  ok when the fact book changes; "review" when it does not (the content may not
           be part of the fact book, or a reader ignores it)
  unclear  never fails, listed for a person to decide
  any      the readers disagree with each other: always a failure

A failure listed in the known file (one "id<TAB>reason" per line) is reported but does
not fail the run. A listed id that no longer fails does: the list may only shrink.

The outcome of every mutation must match the expected file, one "id<TAB>guard<TAB>readers"
per line, in either direction, until a person has looked at it. The guard column holds the
exit ("quiet", "stop", "error") and a short hash of the reasons it gave, so a rule that stops
firing shows even when other rules still stop the state. Counts, UUIDs and identifiers in the
reasons are replaced before hashing (fingerprint()), so a new state of the same form keeps it. The actual outcomes are written to
WORK/outcomes.tsv, ready to replace the expected file after review.

"marked" needs a new contradiction on every entry of the fact book that changed; an entry
that changed without one, or disappeared, makes the change silent. A reader or guard that
crashes (Go "panic:", Python "error: internal:") fails the run instead of counting as a
rejection.

Usage: mutations.py STATE WORK ACCEPTED GUARD KNOWN EXPECTED ATTACKS READER READER
  STATE      directory with catalog.json and ns/ of one BSI state the guard accepts
  WORK       scratch directory (emptied)
  ACCEPTED   accepted shape for the guard (conformance/states/accepted-form.json)
  GUARD      form guard command, called as GUARD check -catalog F -namespaces D -accepted A
  KNOWN      file with known failures
  EXPECTED   file with the expected outcome of every mutation
  ATTACKS    Python file that defines MUTATIONS (see conformance/mutations/README.md)
  READER     fact book reader command, called with -catalog F -namespaces D -out F
Exit codes: 0 as expected; 1 a new failure, a crash, a stale known entry or an outcome other
than expected; 2 usage or setup error, including a mutation that raises or changes nothing.
"""
import copy
import hashlib
import importlib.util
import json
import os
import pathlib
import re
import shlex
import shutil
import subprocess
import sys

sys.dont_write_bytecode = True
if len(sys.argv) != 10:
    print(__doc__.split("Usage:")[1].split("\n")[0].strip(), file=sys.stderr)
    sys.exit(2)
STATE, WORK, ACCEPTED, GUARD_CMD, KNOWN, EXPECTED, ATTACKS = sys.argv[1:8]
GUARD = shlex.split(GUARD_CMD)
READERS = [shlex.split(r) for r in sys.argv[8:10]]
HEADER = "# Expected outcome of every mutation in attacks.py, in its order: id<TAB>guard<TAB>readers (README.md)."
MARKER = ".mutations-work"
ID = re.compile(r"[a-z0-9][a-z0-9-]*\Z")
CRASH = (b"panic:", b"error: internal:")


def setup_error(msg):
    print(f"mutations: {msg}", file=sys.stderr)
    sys.exit(2)


def load_attacks(path):
    spec = importlib.util.spec_from_file_location("attacks", path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    if not mod.MUTATIONS:
        setup_error(f"{path} defines no mutations")
    ids = [m["id"] for m in mod.MUTATIONS]
    if len(ids) != len(set(ids)):
        setup_error(f"duplicate mutation ids in {path}")
    for m in mod.MUTATIONS:
        if not ID.match(m["id"]):
            setup_error(f"mutation id {m['id']!r} is not lower-case kebab-case")
        if m["cls"] not in ("form", "content", "unclear"):
            setup_error(f"{m['id']}: class must be form, content or unclear, not {m['cls']!r}")
    return mod.MUTATIONS


def serialize(d):
    return json.dumps(d, ensure_ascii=False, indent=2).encode("utf-8")


def entries(book):
    return {(e.get("art"), e.get("uuid")): e for e in map(json.loads, book.splitlines())}


def judge(base, book):
    """unchanged, marked (every changed entry carries a new contradiction) or silent."""
    b, m = entries(base), entries(book)
    changed = [k for k in b.keys() | m.keys() if b.get(k) != m.get(k)]
    if not changed:
        return "unchanged"
    for k in changed:
        if k not in m:
            return "silent"
        before = set(b[k].get("widersprueche") or []) if k in b else set()
        if not set(m[k].get("widersprueche") or []) - before:
            return "silent"
    return "marked"


def run(cmd):
    try:
        return subprocess.run(cmd, capture_output=True)
    except OSError as e:
        setup_error(f"cannot run {cmd[0]}: {e}")


# What a reason says about the content of the base state, not about the rule that fired: counts,
# UUIDs and readable identifiers. They are replaced before hashing, and repeated lines are counted
# once, so that a new released state with the same form leaves the fingerprints alone, while a rule
# that starts or stops firing still changes them (README.md, "Expected outcomes").
NORMALIZE = [
    (re.compile(r"present in 0 of [0-9]+"), "present in none"),
    (re.compile(r"present in [0-9]+ of [0-9]+"), "present in some"),
    (re.compile(r"occurs [0-9]+ times"), "occurs <n> times"),
    (re.compile(r"_?[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"), "<uuid>"),
    (re.compile(r"\b[A-Z]+(?:\.[0-9]+)+\b"), "<id>"),
]


def fingerprint(reasons):
    lines = set()
    for r in reasons:
        for pattern, repl in NORMALIZE:
            r = pattern.sub(repl, r)
        lines.add(r)
    return hashlib.sha256("\n".join(sorted(lines)).encode()).hexdigest()[:8]


def run_state(d):
    g = run(GUARD + ["check", "-catalog", f"{d}/catalog.json", "-namespaces", f"{d}/ns", "-accepted", ACCEPTED])
    out = g.stdout + g.stderr
    crashed = any(c in out for c in CRASH)
    if g.returncode == 0:
        guard, reasons = "quiet", []
    else:
        text = out.decode("utf-8", "replace").splitlines()
        reasons = [l.strip() for l in text if l.strip().startswith("!")] if g.returncode == 1 else text
        kind = "stop" if g.returncode == 1 else "error"
        guard = f"{kind}:{fingerprint(reasons)}"
    books = []
    for i, r in enumerate(READERS):
        path = f"{d}/book{i}.jsonl"
        res = run(r + ["-catalog", f"{d}/catalog.json", "-namespaces", f"{d}/ns", "-out", path])
        crashed = crashed or any(c in res.stdout + res.stderr for c in CRASH)
        books.append(pathlib.Path(path).read_bytes() if res.returncode == 0 else None)
    return guard, reasons, books, crashed


def tree(d):
    """Every path below d/ns with its bytes; directories as None."""
    root = pathlib.Path(d, "ns")
    return {str(p.relative_to(root)): (p.read_bytes() if p.is_file() else None) for p in sorted(root.rglob("*"))}


def fresh_work():
    w = pathlib.Path(WORK)
    if w.exists() and any(w.iterdir()) and not (w / MARKER).exists():
        setup_error(f"{WORK} is not empty and was not made by this script; refusing to delete it")
    shutil.rmtree(w, ignore_errors=True)
    w.mkdir(parents=True)
    (w / MARKER).touch()


def main():
    mutations = load_attacks(ATTACKS)
    if not os.path.isfile(KNOWN) or not os.path.isfile(EXPECTED):
        setup_error(f"{KNOWN} and {EXPECTED} must exist")
    known = {}
    for line in open(KNOWN, encoding="utf-8"):
        line = line.rstrip("\n")
        if line and not line.startswith("#"):
            mid, _, why = line.partition("\t")
            if not why.strip():
                setup_error(f"{KNOWN}: {mid} has no reason")
            known[mid] = why
    unknown = sorted(set(known) - {m["id"] for m in mutations})
    if unknown:
        setup_error(f"{KNOWN} names mutations that do not exist: {', '.join(unknown)}")

    fresh_work()
    cat0 = json.loads(pathlib.Path(STATE, "catalog.json").read_bytes())
    base_dir = os.path.join(WORK, "_base")
    os.makedirs(base_dir)
    pathlib.Path(base_dir, "catalog.json").write_bytes(serialize(cat0))
    shutil.copytree(os.path.join(STATE, "ns"), os.path.join(base_dir, "ns"))
    guard, reasons, books, crashed = run_state(base_dir)
    if guard != "quiet" or crashed or None in books or books[0] != books[1]:
        setup_error(f"the base state is not accepted quietly by guard and readers ({guard} {reasons[:1]})")
    base_book, base_ns = books[0], tree(base_dir)

    failures, stale, rows, why = 0, 0, [], {}
    for m in mutations:
        d = os.path.join(WORK, "m", m["id"])
        os.makedirs(d)
        shutil.copytree(os.path.join(STATE, "ns"), os.path.join(d, "ns"))
        doc = copy.deepcopy(cat0)
        try:
            raw = m["fn"](doc, pathlib.Path(d, "ns"))
            data = serialize(doc)
            if raw is not None:
                data = raw(data)
        except Exception as e:
            setup_error(f"{m['id']}: the mutation raised {type(e).__name__}: {e}")
        pathlib.Path(d, "catalog.json").write_bytes(data)
        if data == serialize(cat0) and tree(d) == base_ns:
            setup_error(f"{m['id']}: the mutation changed nothing")
        guard, reasons, books, crashed = run_state(d)
        why[m["id"]] = reasons
        if books[0] is None and books[1] is None:
            readers = "rejected"
        elif None in books or books[0] != books[1]:
            readers = "disagree"
        else:
            readers = judge(base_book, books[0])

        if crashed:
            verdict = "FAIL crash"
        elif readers == "disagree":
            verdict = "FAIL readers disagree"
        elif m["cls"] == "form" and guard == "quiet" and readers == "silent":
            verdict = "FAIL blind spot"
        elif m["cls"] == "content" and readers == "unchanged":
            verdict = "review"
        elif m["cls"] == "unclear":
            verdict = "decide"
        else:
            verdict = "ok"
        if verdict.startswith("FAIL") and verdict != "FAIL crash" and m["id"] in known:
            verdict = "known " + verdict[5:]
        elif verdict.startswith("FAIL"):
            failures += 1
        elif m["id"] in known:
            verdict = "STALE known entry, no longer fails"
            stale += 1
        rows.append((m["id"], m["cls"], guard, readers, verdict, reasons[0][:100] if reasons else ""))

    w = [max(len(r[i]) for r in rows) for i in range(5)]
    for r in rows:
        print("  ".join(r[i].ljust(w[i]) for i in range(5)) + ("  " + r[5] if r[5] else ""))
    counts = {}
    for r in rows:
        counts[r[4]] = counts.get(r[4], 0) + 1
    print("mutations: " + ", ".join(f"{n} {v}" for v, n in sorted(counts.items())))

    actual = [f"{r[0]}\t{r[2]}\t{r[3]}" for r in rows]
    pathlib.Path(WORK, "outcomes.tsv").write_text(HEADER + "\n" + "\n".join(actual) + "\n", encoding="utf-8")
    expected = [line.rstrip("\n") for line in open(EXPECTED, encoding="utf-8")
                if line.strip() and not line.startswith("#")]
    changed = []
    for e, a in zip(expected, actual):
        if e != a:
            changed.append(f"  expected {e!r}, got {a!r}")
            changed += [f"      {x}" for x in why.get(a.split("\t")[0], [])[:8]]
    if len(expected) != len(actual):
        changed.append(f"  expected {len(expected)} outcomes, got {len(actual)}")
    if changed:
        print(f"mutations: outcomes differ from {EXPECTED}:")
        print("\n".join(changed))
        print(f"mutations: after review, copy {WORK}/outcomes.tsv over {EXPECTED}")
    sys.exit(1 if failures or stale or changed else 0)


main()
