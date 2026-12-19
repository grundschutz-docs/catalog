"""Reading an input file: regular files only, with a size limit (section 1.1)."""

import os
import stat

from .errors import FactbookError, q


def read_regular_file(path, limit):
    """Return the bytes of path. A symbolic link, any non-regular file or a
    file larger than limit bytes is an error."""
    # SPEC-QUESTION: only the last path component is checked. Directories on
    # the way (the namespace directory, or /tmp, a symbolic link on macOS) may
    # be symbolic links.
    try:
        st = os.lstat(path)
    except OSError as exc:
        raise FactbookError("cannot stat %s: %s" % (q(path), q(exc.strerror or "")))
    if stat.S_ISLNK(st.st_mode):
        raise FactbookError("%s is a symbolic link, not a regular file" % q(path))
    if not stat.S_ISREG(st.st_mode):
        raise FactbookError("%s is not a regular file" % q(path))
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0)
    try:
        fd = os.open(path, flags)
    except OSError as exc:
        raise FactbookError("cannot open %s: %s" % (q(path), q(exc.strerror or "")))
    try:
        st = os.fstat(fd)
        if not stat.S_ISREG(st.st_mode):
            raise FactbookError("%s is not a regular file" % q(path))
        if st.st_size > limit:
            raise FactbookError("%s is larger than %d bytes" % (q(path), limit))
        chunks = []
        total = 0
        while True:
            chunk = os.read(fd, min(1 << 20, limit + 1 - total))
            if not chunk:
                break
            chunks.append(chunk)
            total += len(chunk)
            if total > limit:
                raise FactbookError("%s is larger than %d bytes" % (q(path), limit))
        return b"".join(chunks)
    finally:
        os.close(fd)


def decode_utf8(data, name):
    try:
        return data.decode("utf-8", errors="strict")
    except UnicodeDecodeError as exc:
        raise FactbookError("%s is not valid UTF-8 (byte offset %d)" % (q(name), exc.start))
