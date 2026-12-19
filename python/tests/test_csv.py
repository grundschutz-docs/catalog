import unittest

from factbook import strictcsv
from factbook.errors import FactbookError

from helpers import StateTestCase, base_csvs


def table(data):
    return strictcsv.parse_table(data if isinstance(data, bytes) else data.encode("utf-8"), "t.csv")


class CsvTest(unittest.TestCase):
    def bad(self, data, contains=None):
        with self.assertRaises(FactbookError) as cm:
            table(data)
        if contains:
            self.assertIn(contains, str(cm.exception))

    def test_lf_crlf_and_quotes(self):
        t = table('a,b\r\n"x,""y""","1\r\n2"\n3,\n')
        self.assertEqual(t.header, ["a", "b"])
        self.assertEqual(t.rows, [['x,"y"', "1\r\n2"], ["3", ""]])

    def test_last_row_without_line_end(self):
        self.assertEqual(table("a\nx").rows, [["x"]])

    def test_empty_line_is_a_row(self):
        self.bad("a,b\n1,2\n\n3,4\n", contains="fields")
        self.assertEqual(table("a\n\n").rows, [[""]])

    def test_field_count(self):
        self.bad("a,b\n1,2,3\n", contains="fields")
        self.bad("a,b\n1\n", contains="fields")

    def test_bom(self):
        self.bad(b"\xef\xbb\xbfa\n1\n", contains="byte order mark")

    def test_invalid_utf8(self):
        self.bad(b"a\n\xc3\n", contains="UTF-8")

    def test_duplicate_header(self):
        self.bad("a,b,a\n1,2,3\n", contains="twice")

    def test_quote_in_unquoted_field(self):
        self.bad('a\nx"y\n', contains="unquoted")

    def test_text_after_closing_quote(self):
        self.bad('a\n"x"y\n', contains="closing quote")

    def test_unterminated_quote(self):
        self.bad('a\n"x\n', contains="unterminated")

    def test_bare_cr(self):
        self.bad("a\rb\n1\n", contains="CR")

    def test_empty_file(self):
        self.bad("", contains="empty")

    def test_size_limit(self):
        self.assertEqual(strictcsv.MAX_CSV_BYTES, 16 * 1024 * 1024)
        self.bad(b"a\n" + b"x\n" * (8 * 1024 * 1024), contains="larger")


class CsvStateTest(StateTestCase):
    def test_missing_column(self):
        csvs = base_csvs()
        csvs["basethreats.csv"] = "ID,Begriff\nG 0.1,Feuer\n"
        self.assert_error(csvs=csvs, contains="uuid")
        csvs = base_csvs()
        csvs["practices.csv"] = "Kürzel,Nummerierung\nP,1\n"
        self.assert_error(csvs=csvs, contains="Schwerpunkt")

    def test_missing_file(self):
        csvs = base_csvs()
        del csvs["tags.csv"]
        self.assert_error(csvs=csvs, contains="tags.csv")

    def test_columns_by_name(self):
        a, fa, _ = self.run_state()
        csvs = base_csvs()
        csvs["practices.csv"] = "Nummerierung,Schwerpunkt,Kürzel\n1,Technisch,P\n"
        csvs["basethreats.csv"] = "uuid,ID\nbbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb,G 0.1\n"
        b, fb, _ = self.run_state(csvs=csvs, sub="t")
        self.assertEqual(a, b)
        self.assertEqual(fa, fb)


if __name__ == "__main__":
    unittest.main()
