# Using a release

A release holds the fact books of every BSI state up to one commit of the BSI repository, and a manifest. This page
shows how to check a release, read a fact book and get from a fact back to the BSI's own wording. What a release
contains and promises is decided in [ADR 0003](adr/0003-releases.md); every field of a fact book is defined in the
[specification](spec/faktenbuch-v1.md).

## What is in a release

| File | Content |
|---|---|
| `faktenbuch-<commit>.jsonl.gz` | the fact book of one BSI state, `<commit>` being the first 12 characters of the BSI commit |
| `MANIFEST.json` | version, specification, commit of this repository, the two readers that agreed, and per state the BSI commit, date, `fb1`, file name, size and SHA-256 of the compressed and the uncompressed file |
| `NOTICE`, `CC-BY-SA-4.0.txt` | origin of the data and its licence |

The fact books are derived from the BSI catalogue and are under CC BY-SA 4.0.

## Check it

Three ways, from quick to complete:

```sh
# 1. Everything in the release, without the BSI repository: files, checksums, and fb1
#    recomputed from every fact book with code of its own.
go build -o manifest ./cmd/manifest
./manifest verify -dir <release dir>

# 2. Origin: the file was built by the release workflow of this repository, from main.
gh attestation verify <file> --repo grundschutz-docs/catalog \
  --signer-workflow grundschutz-docs/catalog/.github/workflows/release.yml --source-ref refs/heads/main

# 3. Recompute it yourself from the BSI repository with either reader (see the README).
```

For a release that matches this repository's test vectors, add `-vectors conformance/states/factbook-vectors` to the
first command.

## Read a fact book

One line per practice, group, requirement and target object, each a JSON object. The field `art` tells which.

```sh
gunzip -k faktenbuch-6f7bfa3b7ff1.jsonl.gz
F=faktenbuch-6f7bfa3b7ff1.jsonl

# requirements by level of obligation
jq -r 'select(.art=="anforderung") | .pflichtgrad // "none"' $F | sort | uniq -c

# one requirement by its readable identifier
jq -c 'select(.art=="anforderung" and .kennung=="GC.1.1") | {uuid, kennung, pflichtgrad, stufe, praktik}' $F

# contradictions in the BSI's own data, by code
jq -r '.widersprueche[]' $F | sed -E 's/:[0-9a-f]{64}$//' | sort | uniq -c | sort -rn
```

**Store the UUID, not the readable identifier.** The BSI renumbers requirements; the UUID stays.

## From a fact back to the wording

A fact book holds checksums instead of texts: it stays small, and the wording stays with its source. To show a text,
read it from the BSI catalogue of the same state (the commit is in the manifest) and look it up by UUID:

```sh
jq -r --arg u 80351189-6ffc-495e-a995-6219b9704724 \
  '.. | objects | select(has("class")) | select(any(.props[]?; .name=="alt-identifier" and .value==$u)) | .title' \
  control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json
```

To prove that a text is the one the fact book describes, hash it the way the specification does
([section 4.3](spec/faktenbuch-v1.md)): collapse white space, as the specification lists it, to one space, trim, and
take SHA-256. For texts with placeholders, replace them first as section 4.2 describes.

```python
import hashlib

# White space as the specification defines it, not Python's \s.
WS = set(map(chr, [*range(0x09, 0x0E), 0x20, 0x85, 0xA0, 0x1680, *range(0x2000, 0x200B),
                   0x2028, 0x2029, 0x202F, 0x205F, 0x3000]))

def norm(text):  # texts without placeholders
    out, gap = [], False
    for ch in text:
        if ch in WS:
            gap = True
            continue
        if gap and out:
            out.append(" ")
        gap = False
        out.append(ch)
    return "".join(out)

def matches(text, checksum):  # checksum: e.g. entry["texte"]["titel"]
    return hashlib.sha256(norm(text).encode()).hexdigest() == checksum
```

## What stays stable

- The specification is version 1 and binding: the same input gives the same bytes. A change to any output needs a new
  version of the specification and is a breaking release (a new major version; before 1.0.0 a new minor version).
- Until release 1.0.0 the layout of a release may still change; the fact books themselves do not.
- A published release is never changed or removed. A wrong one is fixed by a later release and marked in
  [`CHANGELOG.md`](../CHANGELOG.md).
