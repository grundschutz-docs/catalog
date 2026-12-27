#!/usr/bin/env python3
"""Prints the key of a halt: 16 hex digits that stay the same while the reasons do.

The gate (.github/workflows/freigabe.yml) runs again and again and must show a halt once per
reason. Two runs with the same reasons get the same key, any other reason a new one. Only what
is known to change without a new reason is replaced. Not every number: "char=U+2013" and
"char=U+2060", or two OSCAL versions, are different reasons.

Usage: halt_key.py <urteil.json> [<gruende.txt>]   (a missing or empty second file is no reason)
"""

import hashlib
import json
import pathlib
import re
import sys

VOLATILE = [
    (re.compile(r"/(?:tmp|home/runner)/\S*"), "<path>"),
    # The file times in the header lines of diff -u, from a failed replay.
    (re.compile(r"\b\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)?(?: [+-]\d{4})?"), "<time>"),
    (re.compile(r"\b\d+ minutes\b"), "<n> minutes"),
    # Counts move with the content of a state, not with the rule that fired (as in mutations.py).
    (re.compile(r"\bpresent in 0 of \d+"), "present in none"),
    (re.compile(r"\bpresent in \d+ of \d+"), "present in some"),
]


def halt_key(urteil, grund, gruende=""):
    text = "\n".join([urteil, grund, gruende]).replace("\r", "")
    for pattern, replacement in VOLATILE:
        text = pattern.sub(replacement, text)
    # The order of the lines says nothing.
    lines = sorted(line for line in text.split("\n") if line)
    return hashlib.sha256("\n".join(lines).encode("utf-8")).hexdigest()[:16]


def main(argv):
    if len(argv) not in (2, 3):
        print("usage: halt_key.py <urteil.json> [<gruende.txt>]", file=sys.stderr)
        return 2
    k = json.loads(pathlib.Path(argv[1]).read_bytes())
    gruende = ""
    if len(argv) == 3 and pathlib.Path(argv[2]).is_file():
        # "replace": the file is cut at a number of bytes, perhaps inside a character.
        gruende = pathlib.Path(argv[2]).read_bytes().decode("utf-8", "replace")
    print(halt_key(k["urteil"], k["grund"], gruende))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
