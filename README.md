# catalog

A checked, versioned data foundation built from the Grundschutz++ catalogue of the German Federal Office for
Information Security (BSI). Tools that use it get the requirements, their structure and their history in a stable
form, without having to understand the BSI's source format themselves.

This is not an official BSI offering.

## Status

**Early, no release yet.** Nothing here is meant to be used until there is a release.

What exists:

- **Decisions** as ADRs (in German) in [`docs/adr/`](docs/adr/).
- **The form guard** (`cmd/formguard`): it derives the shape of a BSI state and stops when the shape is new, a
  required field is missing or a reference does not resolve. Every pull request replays all past BSI states through
  it (`scripts/replay-states.sh`); a state is every BSI commit that changes the catalogue or a namespace file.
- **The specification of the fact book**, as a draft: [`docs/spec/faktenbuch-v1.md`](docs/spec/faktenbuch-v1.md).
- **Two fact book readers**, written independently from the specification alone: Go (`cmd/factbook`) and Python 3.15
  (`python/factbook`). Every pull request reads all past BSI states with both; their fact books must be byte-identical
  and match the test vectors in `conformance/states/factbook-vectors`. A differential test runs both on 48 edge cases.

## What it is going to contain

- **Releases** of the fact book per BSI state, with a manifest, checksums and provenance back to the BSI commit, so
  that tools can use the data without reading the BSI format.
- **A second implementation of the form guard**, as the fact book has today.

## Licence

- Code, the specification and the project's own documentation: `Apache-2.0`.
  Copyright (c) 2026 Bruno Deanoz. See [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE).
- Data derived from the BSI catalogue: `CC-BY-SA-4.0`, with the BSI as the original author. See
  [`LICENSES/CC-BY-SA-4.0.txt`](LICENSES/CC-BY-SA-4.0.txt).

Which path falls under which licence is recorded in [`REUSE.toml`](REUSE.toml).
