"""Attacks on reader/read_freigabe.py: every case must be refused, with the reason it names."""

import hashlib
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import read_freigabe as rf  # noqa: E402

REPO = Path(__file__).resolve().parents[2]
CAT = rf.CATALOG_PATH
MAP = rf.MAPPING_PATH
TAGS = "documentation/namespaces/tags.csv"


def entry(path, data):
    return {"pfad": path, "groesse": len(data), "blob": "a" * 40, "sha256": hashlib.sha256(data).hexdigest()}


class Fixture:
    """A released state in a temporary folder, built field by field so that each test changes one thing."""

    def __init__(self, tmp):
        self.dir = Path(tmp) / "state"
        self.files = {CAT: b'{"catalog":{}}', MAP: b'{"mapping":1}', TAGS: b"Tag\r\nx\r\n"}
        self.meta = {
            "format": 1, "bsi_repository": rf.BSI_REPOSITORY, "bsi_commit": "b" * 40,
            "bsi_datum": "2026-12-18T09:16:16+01:00", "fb1": "fb1:" + "c" * 64, "ruhefrist_stunden": 12,
            "ruhefrist_erfuellt": True, "abgeloest_durch": None, "abgeloest_nach_minuten": None,
            "urheber": "Bundesamt für Sicherheit in der Informationstechnik (BSI)", "lizenz": "CC-BY-SA-4.0",
            "lizenz_url": "https://creativecommons.org/licenses/by-sa/4.0/", "veraendert": False,
            "dateien": [entry(p, b) for p, b in sorted(self.files.items())],
        }

    def write(self, raw=None):
        for p, b in self.files.items():
            full = self.dir / p
            full.parent.mkdir(parents=True, exist_ok=True)
            full.write_bytes(b)
        raw = raw if raw is not None else (json.dumps(self.meta, indent=2, ensure_ascii=False) + "\n").encode()
        (self.dir / "freigabe.json").write_bytes(raw)
        return raw


class ReaderTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.fx = Fixture(self.tmp.name)

    def refused(self, contains, need=(CAT, TAGS), raw=None):
        self.fx.write(raw) if raw is not None or not (self.fx.dir / "freigabe.json").exists() else None
        with self.assertRaises(rf.Refused) as cm:
            rf.read_state(str(self.fx.dir), list(need))
        self.assertIn(contains, str(cm.exception))

    def test_accepts_and_returns_only_the_need(self):
        raw = self.fx.write()
        st = rf.read_state(str(self.fx.dir), [CAT, TAGS])
        self.assertEqual(set(st.dateien), {CAT, TAGS})
        self.assertEqual(st.dateien[TAGS], b"Tag\r\nx\r\n")  # carriage returns kept, bytes as stored
        self.assertEqual(st.kennung, "fg1:" + hashlib.sha256(raw).hexdigest())
        self.assertFalse(st.veraendert)

    def test_a_file_not_requested_is_not_read(self):
        self.fx.write()
        (self.fx.dir / MAP).write_bytes(b"changed, but nobody asked")
        rf.read_state(str(self.fx.dir), [CAT, TAGS])

    def test_changed_byte_same_size(self):
        self.fx.write()
        (self.fx.dir / TAGS).write_bytes(b"Tag\r\ny\r\n")
        self.refused("SHA-256 differs")

    def test_size_differs(self):
        self.fx.write()
        (self.fx.dir / TAGS).write_bytes(b"Tag\r\nx\r\nmore")
        self.refused("bytes, freigabe.json says")

    def test_requested_but_not_released(self):
        self.fx.write()
        self.refused("not in this released state", need=(CAT, "documentation/namespaces/new.csv"))

    def test_link_to_a_file_outside(self):
        self.fx.write()
        outside = Path(self.tmp.name) / "outside.csv"
        outside.write_bytes(b"Tag\r\nx\r\n")  # same bytes: only the link itself is wrong
        (self.fx.dir / TAGS).unlink()
        os.symlink(outside, self.fx.dir / TAGS)
        self.refused("cannot be opened as a regular file")

    def test_link_in_a_parent_directory(self):
        self.fx.write()
        ns = self.fx.dir / "documentation" / "namespaces"
        moved = Path(self.tmp.name) / "elsewhere"
        ns.rename(moved)
        os.symlink(moved, ns)
        self.refused("cannot be opened as a regular file")

    def test_fifo_does_not_hang(self):
        self.fx.write()
        (self.fx.dir / TAGS).unlink()
        os.mkfifo(self.fx.dir / TAGS)
        self.refused("not a regular file")

    def test_directory_instead_of_file(self):
        self.fx.write()
        (self.fx.dir / TAGS).unlink()
        (self.fx.dir / TAGS).mkdir()
        self.refused("not a regular file")

    def test_freigabe_json_is_a_fifo(self):
        self.fx.write()
        (self.fx.dir / "freigabe.json").unlink()
        os.mkfifo(self.fx.dir / "freigabe.json")
        self.refused("freigabe.json is not a regular file")

    def test_freigabe_json_is_a_link(self):
        raw = self.fx.write()
        target = Path(self.tmp.name) / "f.json"
        target.write_bytes(raw)
        (self.fx.dir / "freigabe.json").unlink()
        os.symlink(target, self.fx.dir / "freigabe.json")
        self.refused("freigabe.json cannot be opened")

    def meta_refused(self, change, contains):
        change(self.fx.meta)
        self.fx.write()
        self.refused(contains)

    def test_path_traversal(self):
        def go(m):
            m["dateien"][2]["pfad"] = "documentation/namespaces/../../../etc/passwd"
        self.meta_refused(go, "not an input path")

    def test_absolute_path(self):
        def go(m):
            m["dateien"][2]["pfad"] = "/etc/passwd"
        self.meta_refused(go, "not an input path")

    def test_listed_twice(self):
        self.meta_refused(lambda m: m["dateien"].append(dict(m["dateien"][2])), "twice")

    def test_unknown_field(self):
        self.meta_refused(lambda m: m.update(neu=1), "unknown fields")

    def test_missing_field(self):
        self.meta_refused(lambda m: m.pop("lizenz"), "missing fields")

    def test_changed_copy(self):
        self.meta_refused(lambda m: m.update(veraendert=True), "unchanged copies")

    def test_other_format(self):
        self.meta_refused(lambda m: m.update(format=2), "format 2")

    def test_boolean_as_number(self):
        self.meta_refused(lambda m: m.update(format=True), "boolean")

    def test_other_repository(self):
        self.meta_refused(lambda m: m.update(bsi_repository="https://github.com/someone/fork"), "bsi_repository is")

    def test_size_beyond_limit(self):
        def go(m):
            m["dateien"][2]["groesse"] = rf.MAX_OTHER_BYTES + 1
        self.meta_refused(go, "outside 0 to")

    def test_other_license(self):
        self.meta_refused(lambda m: m.update(lizenz="proprietary"), "lizenz is")

    def test_other_author(self):
        self.meta_refused(lambda m: m.update(urheber="Someone else"), "urheber is")

    def test_lone_surrogate(self):
        raw = self.fx.write()  # JSON may hold a lone surrogate as an escape; UTF-8 cannot
        self.refused("urheber is", raw=raw.replace("Bundesamt".encode(), b"\\ud800"))

    def test_line_separator_in_a_string(self):
        self.meta_refused(lambda m: m.update(urheber="BSI\u2028"), "urheber is")

    def test_date_not_rfc3339(self):
        self.meta_refused(lambda m: m.update(bsi_datum="18.12.2026"), "RFC 3339")

    def test_settle_hours_do_not_match_the_date(self):
        self.meta_refused(lambda m: m.update(ruhefrist_stunden=1), "calls for 12")

    def test_settle_hours_after_the_change(self):
        def go(m):
            m.update(bsi_datum="2026-12-21T00:30:00+01:00")  # 23:30 UTC: still 12 hours
        change = go
        change(self.fx.meta)
        raw = self.fx.write()
        rf.read_state(str(self.fx.dir), [CAT])
        self.fx.meta.update(bsi_datum="2026-12-21T01:30:00+01:00")
        self.fx.write()
        self.refused("calls for 1")

    def test_superseded_fields(self):
        self.meta_refused(lambda m: m.update(abgeloest_nach_minuten=-5), "must be null")

    def test_superseded_out_of_range(self):
        self.meta_refused(lambda m: m.update(ruhefrist_erfuellt=False, abgeloest_durch="d" * 40,
                                             abgeloest_nach_minuten=12 * 60), "is wrong")

    def test_out_of_order(self):
        self.meta_refused(lambda m: m["dateien"].reverse(), "out of order")

    def test_without_catalog(self):
        self.meta_refused(lambda m: m.update(dateien=[d for d in m["dateien"] if d["pfad"] != CAT]), "exactly one catalog")

    def test_bad_commit_form(self):
        self.meta_refused(lambda m: m.update(bsi_commit="B" * 40), "wrong form")

    def test_bad_blob_form(self):
        def go(m):
            m["dateien"][0]["blob"] = "x"
        self.meta_refused(go, "wrong form")

    def test_too_many_files(self):
        def go(m):
            m["dateien"] = [entry(CAT, b"x"), entry(MAP, b"x")] + [
                entry(f"documentation/namespaces/f{i:03d}.csv", b"x") for i in range(rf.MAX_FILES - 1)]
        self.meta_refused(go, "expected 1 to")

    def test_huge_integer(self):
        raw = self.fx.write()
        # Refused either way: by the JSON parser (Python 3.11 and later limit integer digits) or by the field rule.
        self.refused("", raw=raw.replace(b'"ruhefrist_stunden": 12', b'"ruhefrist_stunden": ' + b"9" * 5000))

    def test_deep_nesting(self):
        self.fx.write()
        self.refused("not acceptable JSON", raw=b"[" * 200000)

    def test_socket(self):
        import socket
        self.fx.write()
        (self.fx.dir / TAGS).unlink()
        short = Path(tempfile.mkdtemp(dir="/tmp"))
        self.addCleanup(lambda: __import__("shutil").rmtree(short, ignore_errors=True))
        s = socket.socket(socket.AF_UNIX)
        self.addCleanup(s.close)
        s.bind(str(short / "s"))
        os.rename(short / "s", self.fx.dir / TAGS)
        self.refused("regular file")

    def test_a_long_namespace_name_is_valid(self):
        self.assertTrue(rf.valid_path("documentation/namespaces/" + "a" * 230 + ".csv"))

    def test_duplicate_key(self):
        raw = self.fx.write()
        self.refused("twice", raw=raw.replace(b'"format": 1,', b'"format": 1, "format": 1,'))

    def test_nan(self):
        raw = self.fx.write()
        self.refused("not JSON", raw=raw.replace(b'"abgeloest_nach_minuten": null', b'"abgeloest_nach_minuten": NaN'))

    def test_byte_order_mark(self):
        raw = self.fx.write()
        self.refused("byte order mark", raw=b"\xef\xbb\xbf" + raw)

    def test_line_endings_converted(self):
        raw = self.fx.write()
        self.refused("byte form", raw=raw.replace(b"\n", b"\r\n"))

    def test_json_written_anew(self):
        self.fx.write()
        self.refused("byte form", raw=json.dumps(self.fx.meta).encode())

    def test_fields_in_another_order(self):
        m = dict(reversed(list(self.fx.meta.items())))
        self.fx.write()
        self.refused("byte form", raw=(json.dumps(m, indent=2, ensure_ascii=False) + "\n").encode())

    def test_unicode_escaped(self):
        self.fx.write()
        self.refused("byte form", raw=(json.dumps(self.fx.meta, indent=2) + "\n").encode())

    def test_too_large(self):
        self.fx.write()
        self.refused("larger than", raw=b" " * (rf.MAX_FREIGABE_BYTES + 1))


class CanonicalTest(unittest.TestCase):
    def test_like_go(self):
        """Go's encoder (catalog's writer) escapes U+2028 and U+2029 even without HTML escaping, and writes <, >, &
        and other non-ASCII characters as they are (checked against encoding/json in review)."""
        f = Fixture(tempfile.gettempdir()).meta
        f["urheber"] = "a\u2028b\u2029c <&> ü"
        out = rf.canonical(f).decode("utf-8")
        self.assertIn('"urheber": "a\\u2028b\\u2029c <&> ü"', out)


class NeedTest(unittest.TestCase):
    def need(self, obj, raw=None):
        with tempfile.NamedTemporaryFile("wb", suffix=".json", delete=False) as f:
            f.write(raw if raw is not None else json.dumps(obj).encode())
        self.addCleanup(os.unlink, f.name)
        return f.name

    def base(self):
        return {"format": 1, "dateien": [CAT, TAGS]}

    def assertNeedRefused(self, obj, contains, raw=None):
        with self.assertRaises(rf.Refused) as cm:
            rf.read_need(self.need(obj, raw))
        self.assertIn(contains, str(cm.exception))

    def test_accepts(self):
        self.assertEqual(rf.read_need(self.need(self.base())), [CAT, TAGS])

    def test_pattern_is_not_a_path(self):
        n = self.base()
        n["dateien"] = [CAT, "documentation/namespaces/*"]
        self.assertNeedRefused(n, "not an input path")

    def test_unsorted(self):
        n = self.base()
        n["dateien"] = [TAGS, CAT]
        self.assertNeedRefused(n, "unique and sorted")

    def test_twice(self):
        n = self.base()
        n["dateien"] = [CAT, CAT]
        self.assertNeedRefused(n, "unique and sorted")

    def test_source_is_not_part_of_the_need(self):
        n = self.base()
        n["quelle"] = "https://github.com/grundschutz-docs/catalog"
        self.assertNeedRefused(n, "unknown fields")

    def test_other_format(self):
        n = self.base()
        n["format"] = 2
        self.assertNeedRefused(n, "format 2")

    def test_too_large(self):
        self.assertNeedRefused(None, "larger than", raw=b" " * (rf.MAX_NEED_BYTES + 1))

    def test_deep_nesting(self):
        self.assertNeedRefused(None, "not acceptable JSON", raw=b"[" * 60000)

    def test_link(self):
        target = self.need(self.base())
        link = target + ".link"
        os.symlink(target, link)
        self.addCleanup(os.unlink, link)
        with self.assertRaises(rf.Refused):
            rf.read_need(link)

    def test_fifo(self):
        d = tempfile.mkdtemp()
        self.addCleanup(lambda: __import__("shutil").rmtree(d))
        os.mkfifo(os.path.join(d, "need.json"))
        with self.assertRaises(rf.Refused) as cm:
            rf.read_need(os.path.join(d, "need.json"))
        self.assertIn("regular file", str(cm.exception))

    def test_empty(self):
        n = self.base()
        n["dateien"] = []
        self.assertNeedRefused(n, "expected 1 to")

    def test_unknown_field(self):
        n = self.base()
        n["muster"] = "*"
        self.assertNeedRefused(n, "unknown fields")


class RealStateTest(unittest.TestCase):
    """The released state in this repository, with every listed file requested."""

    def test_every_recorded_state_is_canonical(self):
        """Every freigabe.json in the history, as the Go code wrote it, is in the byte form the reader requires."""
        try:
            log = subprocess.run(["git", "-C", str(REPO), "log", "--format=%H", "--", "conformance/states/freigabe/freigabe.json"],
                                 capture_output=True, text=True, check=True).stdout.split()
        except (OSError, subprocess.CalledProcessError):
            self.skipTest("no Git history")
        if len(log) < 2:
            self.skipTest("shallow clone")
        for c in log:
            raw = subprocess.run(["git", "-C", str(REPO), "show", f"{c}:conformance/states/freigabe/freigabe.json"],
                                 capture_output=True, check=True).stdout
            f = json.loads(raw)
            rf.check_freigabe(f)
            self.assertEqual(rf.canonical(f), raw, c)

    def test_real_state(self):
        folder = REPO / "conformance" / "states" / "freigabe"
        raw = (folder / "freigabe.json").read_bytes()
        paths = sorted(d["pfad"] for d in json.loads(raw)["dateien"])
        st = rf.read_state(str(folder), paths)
        self.assertEqual(st.kennung, "fg1:" + hashlib.sha256(raw).hexdigest())
        self.assertEqual(len(st.dateien), len(paths))

    def test_command_line(self):
        r = subprocess.run([sys.executable, "-I", str(REPO / "reader" / "read_freigabe.py")], capture_output=True)
        self.assertEqual(r.returncode, 2)


if __name__ == "__main__":
    unittest.main()
