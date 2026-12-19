"""A strict JSON reader (RFC 8259 grammar plus the rules of section 1.1).

The standard json module is not used: it accepts duplicate keys, NaN and
Infinity, and lone surrogate escapes, all of which the specification forbids.
"""

import re

from .errors import FactbookError

MAX_DEPTH = 256

_WS = re.compile(r"[ \t\n\r]*")
_STR_CHUNK = re.compile(r'[^"\\\x00-\x1f]*')
_NUMBER = re.compile(r"-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?")
_HEX4 = re.compile(r"[0-9a-fA-F]{4}")
_ESC = {'"': '"', "\\": "\\", "/": "/", "b": "\b", "f": "\f", "n": "\n", "r": "\r", "t": "\t"}


class Number:
    """A JSON number, kept as its source text (the fact book reads none)."""

    __slots__ = ("text",)

    def __init__(self, text):
        self.text = text

    def __repr__(self):
        return "Number(%s)" % self.text


class _Parser:
    def __init__(self, text):
        self.s = text
        self.n = len(text)

    def fail(self, pos, what):
        raise FactbookError("invalid JSON at character %d: %s" % (pos, what))

    def ws(self, i):
        return _WS.match(self.s, i).end()

    def value(self, i, depth):
        s = self.s
        if i >= self.n:
            self.fail(i, "unexpected end of input")
        c = s[i]
        if c == "{":
            return self.obj(i, depth + 1)
        if c == "[":
            return self.arr(i, depth + 1)
        if c == '"':
            return self.string(i)
        if s.startswith("true", i):
            return True, i + 4
        if s.startswith("false", i):
            return False, i + 5
        if s.startswith("null", i):
            return None, i + 4
        m = _NUMBER.match(s, i)
        if m and m.end() > i:
            return Number(m.group()), m.end()
        self.fail(i, "unexpected character")

    def obj(self, i, depth):
        if depth > MAX_DEPTH:
            self.fail(i, "more than %d nested objects and arrays" % MAX_DEPTH)
        s = self.s
        out = {}
        i = self.ws(i + 1)
        if i < self.n and s[i] == "}":
            return out, i + 1
        while True:
            if i >= self.n or s[i] != '"':
                self.fail(i, "expected an object key")
            key_pos = i
            key, i = self.string(i)
            if key in out:
                self.fail(key_pos, "duplicate object key")
            i = self.ws(i)
            if i >= self.n or s[i] != ":":
                self.fail(i, "expected ':'")
            i = self.ws(i + 1)
            val, i = self.value(i, depth)
            out[key] = val
            i = self.ws(i)
            if i < self.n and s[i] == ",":
                i = self.ws(i + 1)
                continue
            if i < self.n and s[i] == "}":
                return out, i + 1
            self.fail(i, "expected ',' or '}'")

    def arr(self, i, depth):
        if depth > MAX_DEPTH:
            self.fail(i, "more than %d nested objects and arrays" % MAX_DEPTH)
        s = self.s
        out = []
        i = self.ws(i + 1)
        if i < self.n and s[i] == "]":
            return out, i + 1
        while True:
            val, i = self.value(i, depth)
            out.append(val)
            i = self.ws(i)
            if i < self.n and s[i] == ",":
                i = self.ws(i + 1)
                continue
            if i < self.n and s[i] == "]":
                return out, i + 1
            self.fail(i, "expected ',' or ']'")

    def string(self, i):
        s = self.s
        parts = []
        i += 1
        while True:
            m = _STR_CHUNK.match(s, i)
            parts.append(m.group())
            i = m.end()
            if i >= self.n:
                self.fail(i, "unterminated string")
            c = s[i]
            if c == '"':
                return "".join(parts), i + 1
            if c != "\\":
                self.fail(i, "control character in string")
            if i + 1 >= self.n:
                self.fail(i, "unterminated escape")
            e = s[i + 1]
            if e in _ESC:
                parts.append(_ESC[e])
                i += 2
                continue
            if e != "u":
                self.fail(i, "invalid escape")
            cp = self.hex4(i + 2)
            i += 6
            if 0xD800 <= cp <= 0xDBFF:
                if s.startswith("\\u", i):
                    lo = self.hex4(i + 2)
                    if 0xDC00 <= lo <= 0xDFFF:
                        parts.append(chr(0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00)))
                        i += 6
                        continue
                self.fail(i - 6, "unpaired surrogate escape")
            if 0xDC00 <= cp <= 0xDFFF:
                self.fail(i - 6, "unpaired surrogate escape")
            parts.append(chr(cp))

    def hex4(self, i):
        m = _HEX4.match(self.s, i)
        if not m:
            self.fail(i, "invalid \\u escape")
        return int(m.group(), 16)


def loads(text):
    """Parse text (a str already decoded from UTF-8) strictly."""
    # SPEC-QUESTION: section 1.1 does not mention a byte order mark. U+FEFF is
    # not JSON white space (RFC 8259 section 2), so a leading BOM is an error.
    p = _Parser(text)
    i = p.ws(0)
    val, i = p.value(i, 0)
    i = p.ws(i)
    if i != p.n:
        p.fail(i, "data after the top-level value")
    return val
