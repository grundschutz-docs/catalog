import unicodedata
import unittest
from unittest import mock

from factbook import text
from factbook.errors import FactbookError
from factbook.text import Context, collapse_ws, norm, scan, simple_lower


class WhiteSpaceTest(unittest.TestCase):
    def test_listed_code_points_collapse(self):
        for cp in [0x09, 0x0A, 0x0B, 0x0C, 0x0D, 0x20, 0x85, 0xA0, 0x1680, 0x2000, 0x200A,
                   0x2028, 0x2029, 0x202F, 0x205F, 0x3000]:
            self.assertEqual(collapse_ws("a" + chr(cp) + chr(cp) + "b" + chr(cp)), "a b", hex(cp))

    def test_python_whitespace_that_is_not_listed(self):
        # str.isspace() and \s include U+001C..U+001F; U+200B and U+FEFF are not White_Space.
        for cp in [0x1C, 0x1D, 0x1E, 0x1F, 0x200B, 0xFEFF, 0x180E]:
            self.assertEqual(collapse_ws("a" + chr(cp) + "b"), "a" + chr(cp) + "b", hex(cp))
            self.assertEqual(collapse_ws(chr(cp)), chr(cp), hex(cp))

    def test_norm_ends(self):
        self.assertEqual(norm("  x \n\t y　"), "x y")


class MnTest(unittest.TestCase):
    def test_mn_is_error(self):
        with self.assertRaises(FactbookError):
            norm("Grün")

    def test_nfc_text_ok(self):
        self.assertEqual(norm("Grün"), "Grün")

    def test_mc_is_not_mn(self):
        # U+0903 DEVANAGARI SIGN VISARGA is Mc, not Mn.
        self.assertEqual(unicodedata.category("ः"), "Mc")
        self.assertEqual(norm("aः"), "aः")


class PlaceholderTest(unittest.TestCase):
    ctx = Context({"p1": 0, "_x": 1})

    def test_insert_forms(self):
        for t in ["{{insert: param, p1}}", "{{ insert:param,p1 }}", "{{ insert:\nparam,　p1 }}"]:
            found = scan(t)
            self.assertEqual([(p.kind, p.value) for p in found], [("insert", "p1")], t)
            self.assertEqual(norm(t, self.ctx), "{{param}}")

    def test_label_form(self):
        found = scan("a {{ eine Frist }} b {{}}")
        self.assertEqual([(p.kind, p.value) for p in found], [("label", " eine Frist "), ("label", "")])

    def test_norm_replaces_both(self):
        self.assertEqual(norm("x {{ insert: param, p1 }}  {{Label}} y", self.ctx), "x {{param}} {{param}} y")

    def test_unmatched_braces(self):
        for t in ["a {{ b", "{{a{b}}", "{{{a}}", "{{insert: param, a b}}", "{{ insert: x}}", "{{insert: param, }}"]:
            with self.assertRaises(FactbookError, msg=t):
                scan(t)

    def test_scan_continues_after_placeholder(self):
        found = scan("{{a}}}}{{b}}")
        self.assertEqual([p.value for p in found], ["a", "b"])
        # The id may contain "{{"; it is part of the placeholder already found.
        found = scan("{{ insert: param, a{{b }} c")
        self.assertEqual([(p.kind, p.value) for p in found], [("insert", "a{{b")])

    def test_insert_unknown_param(self):
        with self.assertRaises(FactbookError):
            norm("{{ insert: param, nope }}", self.ctx)

    def test_insert_outside_requirement(self):
        with self.assertRaises(FactbookError):
            norm("{{ insert: param, p1 }}", None)

    def test_python_s_not_used(self):
        # U+001C is \s in Python but not White_Space: no insert match, and the
        # label form starts with "insert:" after stripping nothing -> error.
        with self.assertRaises(FactbookError):
            scan("{{insert:\x1cparam, p1}}")


class LowerTest(unittest.TestCase):
    def test_simple_mapping(self):
        self.assertEqual(simple_lower("İ"), "i")
        self.assertEqual(simple_lower("Σ"), "σ")
        self.assertEqual(simple_lower("AΣ"), "aσ")
        self.assertEqual(simple_lower("ÄÖÜ ß ẞ"), "äöü ß ß")
        self.assertEqual(simple_lower("ǅ"), "ǆ")

    def test_differs_from_str_lower(self):
        self.assertNotEqual("AΣ".lower(), simple_lower("AΣ"))
        self.assertNotEqual("İ".lower(), simple_lower("İ"))


class VersionTest(unittest.TestCase):
    def test_refuses_other_version(self):
        text.check_unicode_version()
        with mock.patch.object(text.unicodedata, "unidata_version", "16.0.0"):
            with self.assertRaises(FactbookError):
                text.check_unicode_version()


if __name__ == "__main__":
    unittest.main()
