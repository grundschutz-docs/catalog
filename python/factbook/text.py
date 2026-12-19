"""White space, norm(), placeholders and the substitute key (sections 4.2-4.4).

Python's \\s and str.isspace() differ from the White_Space list of section 4.3
(for example \\s includes U+001C..U+001F), so the list is spelled out here and
no built-in white space notion is used.
"""

import hashlib
import re
import sys
import unicodedata

from .errors import FactbookError, q

UNICODE_VERSION = "17.0.0"

WHITE_SPACE = frozenset(
    list(range(0x09, 0x0E))
    + [0x20, 0x85, 0xA0, 0x1680]
    + list(range(0x2000, 0x200B))
    + [0x2028, 0x2029, 0x202F, 0x205F, 0x3000]
)
WS_CHARS = "".join(chr(c) for c in sorted(WHITE_SPACE))
_WS_CLASS = "".join("\\u%04x" % c for c in sorted(WHITE_SPACE))
_WS_RUN = re.compile("[" + _WS_CLASS + "]+")

# Section 4.2, with \s replaced by the explicit list above.
INSERT_RE = re.compile(
    r"\{\{[WS]*insert:[WS]*param,[WS]*([^}WS]+)[WS]*\}\}".replace("WS", _WS_CLASS)
)
LABEL_RE = re.compile(r"\{\{([^{}]*)\}\}")

PARAM_TOKEN = "{{param}}"


def check_unicode_version():
    if unicodedata.unidata_version != UNICODE_VERSION:
        raise FactbookError(
            "Unicode tables are version %s, the specification requires %s"
            % (unicodedata.unidata_version, UNICODE_VERSION)
        )


def sha256_hex(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def strip_ws(text):
    return text.strip(WS_CHARS)


def lstrip_ws(text):
    return text.lstrip(WS_CHARS)


def collapse_ws(text):
    """Section 4.3 step 2: every maximal run of white space becomes one U+0020,
    white space at both ends is removed."""
    return strip_ws(_WS_RUN.sub(" ", text))


_MN = None


def _mn_set():
    global _MN
    if _MN is None:
        _MN = frozenset(
            chr(cp)
            for cp in range(sys.maxunicode + 1)
            if not 0xD800 <= cp <= 0xDFFF and unicodedata.category(chr(cp)) == "Mn"
        )
    return _MN


def check_no_mn(text):
    """Section 4.3: a text passed through norm must not contain a code point of
    the general category Mn."""
    mn = _mn_set()
    if mn.isdisjoint(text):
        return
    for ch in text:
        if ch in mn:
            raise FactbookError(
                "text contains the non-spacing mark U+%04X (texts must be NFC): %s"
                % (ord(ch), q(text))
            )


class Placeholder:
    __slots__ = ("start", "end", "kind", "value")

    def __init__(self, start, end, kind, value):
        self.start = start
        self.end = end
        self.kind = kind  # "insert" (value = parameter id) or "label" (value = captured text)
        self.value = value


def scan(text):
    """Find the placeholders of text, left to right (section 4.2). A '{{' that
    starts neither form is an error."""
    found = []
    pos = 0
    while True:
        i = text.find("{{", pos)
        if i < 0:
            return found
        m = INSERT_RE.match(text, i)
        if m:
            found.append(Placeholder(i, m.end(), "insert", m.group(1)))
            pos = m.end()
            continue
        m = LABEL_RE.match(text, i)
        if m and not lstrip_ws(m.group(1)).startswith("insert:"):
            found.append(Placeholder(i, m.end(), "label", m.group(1)))
            pos = m.end()
            continue
        raise FactbookError("'{{' at character %d is not a placeholder: %s" % (i, q(text[i:])))


class Context:
    """The parameters a text may name. None of these for texts that do not
    belong to a requirement."""

    def __init__(self, param_ids):
        self.param_ids = param_ids  # id -> position


def scan_checked(text, ctx):
    """scan() plus the checks on insert placeholders."""
    found = scan(text)
    for ph in found:
        if ph.kind != "insert":
            continue
        if ctx is None:
            raise FactbookError(
                "insert placeholder in a text that does not belong to a requirement: %s" % q(text)
            )
        if ph.value not in ctx.param_ids:
            raise FactbookError(
                "insert placeholder names no parameter of the element: %s" % q(ph.value)
            )
    return found


def norm_with(text, found):
    if not found:
        return collapse_ws(text)
    out = []
    pos = 0
    for ph in found:
        out.append(text[pos:ph.start])
        out.append(PARAM_TOKEN)
        pos = ph.end
    out.append(text[pos:])
    return collapse_ws("".join(out))


def norm(text, ctx=None):
    """Section 4.3: placeholders become {{param}}, white space collapsed."""
    check_no_mn(text)
    return norm_with(text, scan_checked(text, ctx))


def name_hash(text, ctx=None):
    """Section 2.3: a name is written as sha256(norm(name))."""
    return sha256_hex(norm(text, ctx))


def _build_lower_table():
    table = {}
    for cp in range(sys.maxunicode + 1):
        if 0xD800 <= cp <= 0xDFFF:
            continue
        ch = chr(cp)
        low = ch.lower()
        if low == ch:
            continue
        if len(low) == 1:
            table[cp] = low
            continue
        # str.lower() applies the full mapping of SpecialCasing.txt. Only
        # U+0130 has an unconditional multi-character lowercase there; its
        # simple mapping (UnicodeData.txt field 13) is U+0069.
        if cp == 0x0130:
            table[cp] = "i"
            continue
        raise FactbookError("no simple lowercase mapping known for U+%04X" % cp)
    return table


_LOWER = None


def simple_lower(text):
    """Map every code point on its own to its simple lowercase mapping.
    str.lower() on a whole string is not used: it applies full and
    context-dependent mappings (final sigma)."""
    global _LOWER
    if _LOWER is None:
        _LOWER = _build_lower_table()
    return text.translate(_LOWER)
