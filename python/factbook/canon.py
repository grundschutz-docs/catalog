"""Canonical JSON (section 2.1) and the fb1 Merkle tree hash (section 6).

json.dumps is not used: with ensure_ascii it writes short escapes such as
\\n, \\t and \\", and it does not sort keys by UTF-8 bytes.
"""

import hashlib


def _string(s):
    out = ['"']
    for ch in s:
        cp = ord(ch)
        if 0x20 <= cp <= 0x7E and ch != '"' and ch != "\\":
            out.append(ch)
        elif cp > 0xFFFF:
            v = cp - 0x10000
            out.append("\\u%04x\\u%04x" % (0xD800 + (v >> 10), 0xDC00 + (v & 0x3FF)))
        else:
            out.append("\\u%04x" % cp)
    out.append('"')
    return "".join(out)


def encode(value):
    """Return the canonical JSON text of value (str, int, list, dict)."""
    if isinstance(value, bool) or value is None:
        raise TypeError("true, false and null are not used in the fact book")
    if isinstance(value, int):
        if value < 0 and value != -1:
            raise TypeError("the only negative number is -1")
        return str(value)
    if isinstance(value, str):
        return _string(value)
    if isinstance(value, list):
        return "[" + ",".join(encode(v) for v in value) + "]"
    if isinstance(value, dict):
        keys = sorted(value, key=lambda k: k.encode("utf-8"))
        return "{" + ",".join(_string(k) + ":" + encode(value[k]) for k in keys) + "}"
    raise TypeError("cannot encode %r" % type(value))


def merkle_root(leaves):
    """RFC 6962, section 2.1: MTH over a list of byte strings."""
    n = len(leaves)
    if n == 0:
        return hashlib.sha256(b"").digest()
    if n == 1:
        return hashlib.sha256(b"\x00" + leaves[0]).digest()
    k = 1
    while k * 2 < n:
        k *= 2
    return hashlib.sha256(b"\x01" + merkle_root(leaves[:k]) + merkle_root(leaves[k:])).digest()
