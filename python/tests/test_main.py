import io
import os
import subprocess
import sys
import unittest
from unittest import mock

from factbook import __main__ as entry
from factbook.errors import MESSAGE_MAX

from helpers import StateTestCase, cat, req1

PY = sys.executable
PYTHONPATH = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


class MainTest(StateTestCase):
    def run_main(self, *args):
        env = dict(os.environ, PYTHONPATH=PYTHONPATH)
        return subprocess.run([PY, "-m", "factbook", *args], capture_output=True, env=env)

    def test_success_stdout_and_fb1(self):
        cat_path, ns = self.write_state()
        p = self.run_main("-catalog", cat_path, "-namespaces", ns)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertTrue(p.stdout.endswith(b"\n"))
        self.assertRegex(p.stderr.decode(), r"^fb1:[0-9a-f]{64}\n$")

    def test_out_file(self):
        cat_path, ns = self.write_state()
        out = os.path.join(self.dir, "fb.jsonl")
        p = self.run_main("-catalog", cat_path, "-namespaces", ns, "-out", out)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertEqual(p.stdout, b"")
        q = self.run_main("-catalog", cat_path, "-namespaces", ns)
        with open(out, "rb") as f:
            self.assertEqual(f.read(), q.stdout)

    def test_error_writes_nothing(self):
        c = cat()
        req1(c)["links"].append({"href": "#nope", "rel": "related"})
        cat_path, ns = self.write_state(c)
        out = os.path.join(self.dir, "fb.jsonl")
        with open(out, "wb") as f:
            f.write(b"old")
        p = self.run_main("-catalog", cat_path, "-namespaces", ns, "-out", out)
        self.assertEqual(p.returncode, 2)
        self.assertEqual(p.stdout, b"")
        with open(out, "rb") as f:
            self.assertEqual(f.read(), b"old")
        self.assertEqual(sorted(os.listdir(self.dir)), ["fb.jsonl", "s"])
        p = self.run_main("-catalog", cat_path, "-namespaces", ns)
        self.assertEqual(p.returncode, 2)
        self.assertEqual(p.stdout, b"")
        self.assertTrue(p.stderr.startswith(b"error: "))

    def test_error_message_escaped_and_capped(self):
        c = cat()
        req1(c)["links"].append({"href": "#\x1b[31m‮" + "x" * 5000, "rel": "related"})
        cat_path, ns = self.write_state(c)
        p = self.run_main("-catalog", cat_path, "-namespaces", ns)
        self.assertEqual(p.returncode, 2)
        err = p.stderr
        self.assertNotIn(b"\x1b", err)
        self.assertTrue(all(0x20 <= b <= 0x7E for b in err[:-1]), err)
        self.assertEqual(err[-1:], b"\n")
        self.assertLess(len(err), MESSAGE_MAX + 20)
        self.assertIn(b"\\u001b", err)

    def test_quote_and_message_caps(self):
        from factbook.errors import SNIPPET_MAX, q, safe_message
        self.assertEqual(len(q("x" * 5000)), SNIPPET_MAX + 5)
        self.assertEqual(q("a\nb"), '"a\\u000ab"')
        s = safe_message("\x07" + "y" * 5000)
        self.assertEqual(len(s), MESSAGE_MAX + 3)
        self.assertTrue(s.startswith("\\u0007y"))

    def test_usage_errors(self):
        self.assertEqual(self.run_main().returncode, 2)
        self.assertEqual(self.run_main("-catalog", "x").returncode, 2)
        self.assertEqual(self.run_main("-bogus", "x").returncode, 2)
        cat_path, ns = self.write_state()
        self.assertEqual(self.run_main("-catalog", cat_path, "-namespaces", ns).returncode, 0)
        p = self.run_main("-catalog", cat_path, "-namespaces", ns, "-bogus", "x")
        self.assertEqual(p.returncode, 2)
        self.assertEqual(p.stdout, b"")
        p = self.run_main("-catalog", cat_path, "-namespaces", ns, "-catalog", cat_path)
        self.assertEqual(p.returncode, 2)

    def test_refuses_other_unicode_version(self):
        cat_path, ns = self.write_state()
        err = io.StringIO()
        out = io.BytesIO()
        with mock.patch("factbook.text.unicodedata.unidata_version", "15.1.0"), \
                mock.patch.object(sys, "stderr", err), \
                mock.patch.object(sys, "stdout", mock.Mock(buffer=out)):
            rc = entry.main(["-catalog", cat_path, "-namespaces", ns])
        self.assertEqual(rc, 2)
        self.assertEqual(out.getvalue(), b"")
        self.assertIn("Unicode", err.getvalue())


if __name__ == "__main__":
    unittest.main()
