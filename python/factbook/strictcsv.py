"""A strict CSV reader (section 1.2). The csv module is not used: it accepts
stray quotes, bare CR and rows of any length without complaint."""

import re

from .errors import FactbookError, q

MAX_CSV_BYTES = 16 * 1024 * 1024

# SPEC-QUESTION: RFC 4180 TEXTDATA allows only printable ASCII. Section 1.2
# also says UTF-8, so the reader allows every code point in an unquoted field
# except ',', '"', CR and LF.
_UNQUOTED = re.compile(r'[^,"\r\n]*')


def parse_rows(text, name):
    """Split decoded CSV text into rows of fields."""
    s = text
    n = len(s)
    rows = []
    i = 0
    if n == 0:
        raise FactbookError("%s is empty: no header row" % q(name))
    while True:
        row = []
        line = len(rows) + 1
        while True:
            if i < n and s[i] == '"':
                i += 1
                buf = []
                while True:
                    j = s.find('"', i)
                    if j < 0:
                        raise FactbookError("%s row %d: unterminated quoted field" % (q(name), line))
                    buf.append(s[i:j])
                    if j + 1 < n and s[j + 1] == '"':
                        buf.append('"')
                        i = j + 2
                        continue
                    i = j + 1
                    break
                row.append("".join(buf))
            else:
                m = _UNQUOTED.match(s, i)
                row.append(m.group())
                i = m.end()
                if i < n and s[i] == '"':
                    raise FactbookError("%s row %d: quote inside an unquoted field" % (q(name), line))
            if i >= n:
                rows.append(row)
                return rows
            c = s[i]
            if c == ",":
                i += 1
                continue
            if c == "\n":
                i += 1
                break
            if c == "\r":
                if i + 1 < n and s[i + 1] == "\n":
                    i += 2
                    break
                raise FactbookError("%s row %d: CR not followed by LF" % (q(name), line))
            raise FactbookError("%s row %d: character after a closing quote" % (q(name), line))
        rows.append(row)
        if i >= n:
            return rows


class Table:
    """A CSV file with columns found by header name."""

    def __init__(self, name, header, rows):
        self.name = name
        self.header = header
        self.rows = rows
        self.index = {h: k for k, h in enumerate(header)}

    def column(self, col):
        if col not in self.index:
            raise FactbookError("%s has no column %s" % (q(self.name), q(col)))
        k = self.index[col]
        return [r[k] for r in self.rows]

    def require(self, cols):
        for c in cols:
            if c not in self.index:
                raise FactbookError("%s has no column %s" % (q(self.name), q(c)))

    def cell(self, row, col):
        return self.rows[row][self.index[col]]


def parse_table(data, name):
    """Parse raw bytes into a Table."""
    if len(data) > MAX_CSV_BYTES:
        raise FactbookError("%s is larger than %d bytes" % (q(name), MAX_CSV_BYTES))
    if data.startswith(b"\xef\xbb\xbf"):
        raise FactbookError("%s starts with a byte order mark" % q(name))
    try:
        text = data.decode("utf-8", errors="strict")
    except UnicodeDecodeError as exc:
        raise FactbookError("%s is not valid UTF-8 (byte offset %d)" % (q(name), exc.start))
    rows = parse_rows(text, name)
    header = rows[0]
    seen = set()
    for h in header:
        if h in seen:
            raise FactbookError("%s has the header name %s twice" % (q(name), q(h)))
        seen.add(h)
    body = rows[1:]
    for k, r in enumerate(body):
        if len(r) != len(header):
            raise FactbookError(
                "%s row %d has %d fields, the header has %d" % (q(name), k + 2, len(r), len(header))
            )
    return Table(name, header, body)
