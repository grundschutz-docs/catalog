import json
import pathlib
import re
import subprocess
import sys
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parents[1] / "halt_key.py"
sys.path.insert(0, str(SCRIPT.parent))

from halt_key import halt_key  # noqa: E402


def key(gruende, grund="the form guard stopped", urteil="halt-form"):
    return halt_key(urteil, grund, gruende)


class NewReason(unittest.TestCase):
    """Different reasons must never share a key: the second one would not be shown."""

    def differ(self, a, b):
        self.assertNotEqual(key(a), key(b))

    def test_code_points(self):
        self.differ("  ! new control.title char=U+2013", "  ! new control.title char=U+2060")

    def test_oscal_version(self):
        self.differ("  ! new catalog.metadata.oscal-version value=1.2.4",
                    "  ! new catalog.metadata.oscal-version value=2.0.0")

    def test_names_with_digits(self):
        self.differ("  ! new file teil1.csv", "  ! new file teil2.csv")

    def test_none_and_some(self):
        self.differ("  ! required control.title: present in 0 of 657",
                    "  ! required control.title: present in 656 of 657")

    def test_additional_reason(self):
        self.differ("  ! new a", "  ! new a\n  ! new b")

    def test_verdict_and_sentence(self):
        self.assertNotEqual(key("x", urteil="halt-form"), key("x", urteil="halt-leser"))
        self.assertNotEqual(key("", grund="mapping blob 111111111111"), key("", grund="mapping blob 222222222222"))


class SameReason(unittest.TestCase):
    """What changes from run to run must not lead to a new comment."""

    def same(self, a, b):
        self.assertEqual(key(a), key(b))

    def test_minutes(self):
        self.assertEqual(key("", grund="a committer date 90 minutes in the future"),
                         key("", grund="a committer date 75 minutes in the future"))

    def test_temporary_paths(self):
        self.same("open /tmp/tmp.aB3/state: no such file", "open /tmp/tmp.Zx9/state: no such file")

    def test_diff_header_of_a_failed_replay(self):
        head = "--- /home/runner/work/catalog/expected-stops\t{}\n+++ /tmp/tmp.{}/stops\t{}\n@@ -1 +1,2 @@\n+abc"
        self.same(head.format("2026-12-27 14:31:28.123456789 +0000", "aB3", "2026-12-27 14:31:59.000000001 +0000"),
                  head.format("2026-12-27 20:02:11.987654321 +0000", "Zx9", "2026-12-27 20:02:40.5 +0000"))

    def test_counts(self):
        self.same("required x: present in 655 of 657", "required x: present in 656 of 658")

    def test_order_and_carriage_returns(self):
        self.same("a\r\nb\r\n", "b\na\n")


class CommandLine(unittest.TestCase):
    def run_script(self, gruende=None):
        with tempfile.TemporaryDirectory() as d:
            urteil, reasons = pathlib.Path(d, "urteil.json"), pathlib.Path(d, "gruende.txt")
            urteil.write_text(json.dumps({"urteil": "halt-form", "grund": "g"}), encoding="utf-8")
            if gruende is not None:
                reasons.write_bytes(gruende)
            r = subprocess.run([sys.executable, str(SCRIPT), str(urteil), str(reasons)], capture_output=True, text=True)
            self.assertEqual(r.returncode, 0, r.stderr)
            return r.stdout

    def test_form_the_workflow_looks_for(self):
        self.assertTrue(re.fullmatch(r"[0-9a-f]{16}\n", self.run_script(b"x")))

    def test_missing_reasons_file_equals_empty(self):
        self.assertEqual(self.run_script(), self.run_script(b""))

    def test_file_cut_inside_a_character(self):
        self.run_script("ü".encode()[:1])


if __name__ == "__main__":
    unittest.main()
