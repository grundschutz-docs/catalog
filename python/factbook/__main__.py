"""Entry point: python3.15 -m factbook -catalog FILE -namespaces DIR [-out FILE]

Writes the fact book to stdout (or atomically to -out) and fb1:<hex> to
stderr. Exit status 0 on success, 2 on any error; on error nothing is written.
"""

import os
import sys
import tempfile

from .errors import FactbookError, q, safe_message

USAGE = "usage: python3.15 -m factbook -catalog FILE -namespaces DIR [-out FILE]"


def parse_args(argv):
    opts = {}
    names = ("catalog", "namespaces", "out")
    i = 0
    while i < len(argv):
        a = argv[i]
        if not a.startswith("-") or a in ("-", "--"):
            raise FactbookError("unexpected argument %s; %s" % (q(a), USAGE))
        key = a.lstrip("-")
        if "=" in key:
            key, val = key.split("=", 1)
        else:
            if i + 1 >= len(argv):
                raise FactbookError("flag %s needs a value; %s" % (q(a), USAGE))
            i += 1
            val = argv[i]
        if key not in names:
            raise FactbookError("unknown flag %s; %s" % (q(a), USAGE))
        if key in opts:
            raise FactbookError("flag %s given twice" % q(a))
        opts[key] = val
        i += 1
    for key in ("catalog", "namespaces"):
        if key not in opts:
            raise FactbookError("missing -%s; %s" % (key, USAGE))
    return opts


def write_atomic(path, data):
    directory = os.path.dirname(os.path.abspath(path))
    fd, tmp = tempfile.mkstemp(prefix=".factbook-", dir=directory)
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, path)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def main(argv=None):
    from .text import check_unicode_version
    from .reader import read_state

    argv = sys.argv[1:] if argv is None else argv
    try:
        check_unicode_version()
        opts = parse_args(argv)
        book, fp = read_state(opts["catalog"], opts["namespaces"])
        if "out" in opts:
            try:
                write_atomic(opts["out"], book)
            except OSError as exc:
                raise FactbookError("cannot write %s: %s" % (q(opts["out"]), q(exc.strerror or "")))
        else:
            sys.stdout.buffer.write(book)
            sys.stdout.buffer.flush()
        sys.stderr.write(fp + "\n")
        return 0
    except FactbookError as exc:
        sys.stderr.write("error: " + safe_message(exc) + "\n")
        return 2
    except RecursionError:
        sys.stderr.write("error: input nested too deeply\n")
        return 2
    except MemoryError:
        sys.stderr.write("error: out of memory\n")
        return 2
    except Exception as exc:  # an internal fault must still reject the state
        sys.stderr.write("error: internal: " + safe_message(type(exc).__name__) + "\n")
        return 2


if __name__ == "__main__":
    sys.exit(main())
