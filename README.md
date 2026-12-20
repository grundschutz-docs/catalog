<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/images/banner-dark.png">
  <img alt="grundschutz-docs/catalog: read it, check it twice, prove it, build on it. Every BSI state passes a form guard and two independent readers, in Go and Python, that must agree byte for byte; releases carry a fingerprint and an attestation." src=".github/images/banner-light.png">
</picture>

<sub>The banner is an illustration, not a screenshot.</sub>

# catalog

A checked, versioned data foundation built from the Grundschutz++ catalog of the German Federal Office for
Information Security (BSI). Tools that use it get the requirements, their structure and their history in a stable
form, without having to read the BSI's source format themselves, and without trusting anyone: every number can be
recomputed from the BSI's own repository.

This is not an official BSI offering.

## Why this exists

The BSI publishes the catalog as OSCAL JSON, with CSV files for its vocabularies, and updates it often. Between
27 July and 18 December 2026 there were **20 states** (commits that changed one of these inputs). Some of them changed
not the content but the shape of the data:

- On **1 October 2026** a column was inserted into the middle of `target_object_categories.csv`. A reader that reads
  columns by position has been reading the wrong column since then.
- On **18 December 2026** every identifier changed from a readable ID to `_<uuid>`, the readable ID moved into a
  property, practice descriptions moved to another field, and the OSCAL version went from 1.1.3 to 1.2.3. For a short
  time the catalog and its CSV files did not match: the new practices were in one and not yet in the other.

None of this is a mistake on the BSI's side; the catalog is being built in the open. But a program that reads the
format directly keeps running through such a change and produces data that looks right and is not.

## How catalog answers it

- **A form guard** derives the shape of every state without a hand-picked feature list and stops when the shape
  differs from the last state a person accepted, a text holds a character never seen at its place, a required field is
  missing, or a reference does not resolve. A person decides before anything is used.
- **A binding specification** of the fact book ([`docs/spec/faktenbuch-v1.md`](docs/spec/faktenbuch-v1.md)): one line
  per practice, group, requirement and target object, facts and checksums instead of wording, defined to the byte.
- **Two independent readers**, in Go and in Python, each written from the specification alone, without seeing the other.
- **All past states as a regression suite.** Every pull request replays every BSI state through the form guard and both
  readers.

## What this has shown so far

| | |
|---|---|
| Both readers, all 20 states | byte-identical fact books, 24,011 lines, on the first attempt |
| Edge cases built from a real state | 48, each with its expected verdict, passed by both readers |
| Changes of shape found | both described above, at exactly those two of the 20 states and nowhere else |
| Independent recomputation of the fingerprint | a third implementation reaches the same `fb1` for every state |
| Data checked downstream | the exports of [grundschutz-docs.de](https://grundschutz-docs.de) were compared field by field with the fact book; it found placeholders left raw in a download, which that site's own checks had missed, and which are now fixed |

## Verify it yourself

You need Go 1.27 and Python 3.15. The BSI's files of every released state are in this repository
(`conformance/states/freigabe/`, [ADR 0005](docs/adr/0005-schleuse-fuer-bsi-staende.md)); to recompute from the source
instead, add a full clone of [`BSI-Bund/Stand-der-Technik-Bibliothek`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek).

```sh
go build -o formguard ./cmd/formguard && go build -o factbook ./cmd/factbook
# replays every released state through the form guard and both readers, and compares
# fingerprints and checksums with conformance/states/factbook-vectors
sh scripts/replay-states.sh --freigabe ./formguard ./factbook python/factbook-py
# the same states, read from the BSI's own commits
sh scripts/replay-states.sh <path to the BSI clone> ./formguard ./factbook python/factbook-py
```

A release can be checked without the BSI repository: `manifest verify` recomputes the fingerprint of every fact book
with code of its own.

```sh
go build -o manifest ./cmd/manifest
./manifest verify -dir <downloaded release> -vectors conformance/states/factbook-vectors
gh attestation verify <file> --repo grundschutz-docs/catalog \
  --signer-workflow grundschutz-docs/catalog/.github/workflows/release.yml --source-ref refs/heads/main
```

Genuine releases come from this repository only, built by its release workflow from `main`; the attestation proves it.

How to read a fact book and get from a fact back to the BSI's wording: [`docs/using-a-release.md`](docs/using-a-release.md).

## Use the BSI's files from here

Instead of reading the BSI's repository, a program can read the released state in `conformance/states/freigabe/`: the
BSI's files, unchanged, after the checks above. [`reader/read_freigabe.py`](reader/read_freigabe.py) (Python, standard
library only) returns exactly the files a program declares in a `freigabe-bedarf.json`, each checked for size and
SHA-256, together with the identifier of the state (`fg1:…`) and its provenance, or it refuses. The contract is in
[`docs/spec/freigabe-v1.md`](docs/spec/freigabe-v1.md), sections 6 to 10; the decision in
[ADR 0006](docs/adr/0006-bedarf-und-kennung.md).

```sh
python3 reader/read_freigabe.py conformance/states/freigabe freigabe-bedarf.json
```

## Status

**Early, with a first release.** [v0.1.0](https://github.com/grundschutz-docs/catalog/releases/tag/v0.1.0) holds the
fact books of all 20 BSI states from 27 July to 18 December 2026; [`CHANGELOG.md`](CHANGELOG.md) lists what each
release contains. What exists: decisions as ADRs (in German) in [`docs/adr/`](docs/adr/), the form guard, the binding
specification, both readers, the differential test, the test vectors and the release workflow.

## Licence

- Code, the specification and the project's own documentation: `Apache-2.0`.
  Copyright (c) 2026 Bruno Deanoz. See [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE).
- Data derived from the BSI catalog, among them the fact books of a release: `CC-BY-SA-4.0`, with the BSI as the
  original author. See [`LICENSES/CC-BY-SA-4.0.txt`](LICENSES/CC-BY-SA-4.0.txt).

Which path falls under which licence is recorded in [`REUSE.toml`](REUSE.toml).
