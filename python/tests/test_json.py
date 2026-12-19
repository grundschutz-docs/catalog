import os
import unittest

from factbook import reader, strictjson
from factbook.errors import FactbookError
from factbook.inputfile import read_regular_file

from helpers import StateTestCase


class StrictJsonTest(unittest.TestCase):
    def bad(self, text):
        with self.assertRaises(FactbookError):
            strictjson.loads(text)

    def test_valid(self):
        v = strictjson.loads(' {"a": [1, -2.5e3, "x\\u00e9\\ud83d\\ude00", true, null]} ')
        self.assertEqual(v["a"][2], "xé\U0001F600")
        self.assertIs(v["a"][3], True)

    def test_duplicate_key(self):
        self.bad('{"a": 1, "a": 2}')

    def test_duplicate_key_after_unescape(self):
        self.bad('{"a": 1, "\\u0061": 2}')

    def test_nan_infinity(self):
        self.bad('{"a": NaN}')
        self.bad('{"a": Infinity}')
        self.bad('{"a": -Infinity}')

    def test_unpaired_surrogates(self):
        self.bad('"\\ud800"')
        self.bad('"\\udc00"')
        self.bad('"\\ud800\\u0041"')
        self.bad('"\\ud800x"')

    def test_data_after_value(self):
        self.bad('{} {}')
        self.bad('{}x')

    def test_depth(self):
        strictjson.loads("[" * 256 + "]" * 256)
        self.bad("[" * 257 + "]" * 257)
        strictjson.loads('{"a":' * 255 + "[]" + "}" * 255)
        self.bad('{"a":' * 256 + "[]" + "}" * 256)

    def test_control_character_in_string(self):
        self.bad('"a\nb"')

    def test_number_grammar(self):
        self.bad("01")
        self.bad("1.")
        self.bad("+1")

    def test_invalid_escape(self):
        self.bad('"\\x"')
        self.bad('"\\x0041"')
        self.bad('"\\U0041"')


class FileTest(StateTestCase):
    def test_invalid_utf8(self):
        self.assert_error(raw_catalog=b'{"catalog": {"title": "\xff"}}', contains="UTF-8")

    def test_encoded_surrogate_is_invalid_utf8(self):
        self.assert_error(raw_catalog=b'{"catalog": {"x": "\xed\xa0\x80"}}', contains="UTF-8")

    def test_bom_rejected(self):
        self.assert_error(raw_catalog=b'\xef\xbb\xbf{"catalog": {}}')

    def test_limit_constant(self):
        self.assertEqual(reader.MAX_CATALOG_BYTES, 64 * 1024 * 1024)

    def test_size_limit(self):
        p = os.path.join(self.dir, "f")
        with open(p, "wb") as f:
            f.write(b"x" * 11)
        self.assertEqual(len(read_regular_file(p, 11)), 11)
        with self.assertRaises(FactbookError):
            read_regular_file(p, 10)

    def test_symlink_rejected(self):
        cat_path, ns = self.write_state()
        link = os.path.join(self.dir, "link.json")
        os.symlink(cat_path, link)
        with self.assertRaises(FactbookError) as cm:
            reader.read_state(link, ns)
        self.assertIn("symbolic link", str(cm.exception))

    def test_csv_symlink_rejected(self):
        cat_path, ns = self.write_state()
        tags = os.path.join(ns, "tags.csv")
        os.rename(tags, tags + ".real")
        os.symlink(tags + ".real", tags)
        with self.assertRaises(FactbookError):
            reader.read_state(cat_path, ns)

    def test_directory_and_fifo_rejected(self):
        cat_path, ns = self.write_state()
        with self.assertRaises(FactbookError):
            reader.read_state(ns, ns)
        fifo = os.path.join(self.dir, "fifo")
        os.mkfifo(fifo)
        with self.assertRaises(FactbookError) as cm:
            reader.read_state(fifo, ns)
        self.assertIn("not a regular file", str(cm.exception))


if __name__ == "__main__":
    unittest.main()
