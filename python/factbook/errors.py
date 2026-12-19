"""Errors that reject a state, and safe quoting of input text in messages."""

SNIPPET_MAX = 120
MESSAGE_MAX = 1000


class FactbookError(Exception):
    """The state is rejected (specification: "error")."""


def escape_ascii(text):
    """Write every code point outside U+0020..U+007E, and backslash, as \\uXXXX."""
    out = []
    for ch in text:
        cp = ord(ch)
        if 0x20 <= cp <= 0x7E and ch != "\\":
            out.append(ch)
        elif cp > 0xFFFF:
            cp -= 0x10000
            out.append("\\u%04x\\u%04x" % (0xD800 + (cp >> 10), 0xDC00 + (cp & 0x3FF)))
        else:
            out.append("\\u%04x" % cp)
    return "".join(out)


def q(value):
    """Quote an input value for an error message: escaped and length-capped."""
    if not isinstance(value, str):
        value = repr(value)
    cut = len(value) > SNIPPET_MAX
    text = escape_ascii(value[:SNIPPET_MAX])
    return '"' + text + ('"...' if cut else '"')


def safe_message(message):
    """Final guard: no control or non-ASCII character and a bounded length."""
    text = "".join(
        ch if 0x20 <= ord(ch) <= 0x7E else escape_ascii(ch) for ch in str(message)
    )
    if len(text) > MESSAGE_MAX:
        text = text[:MESSAGE_MAX] + "..."
    return text
