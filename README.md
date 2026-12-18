# catalog

A checked, versioned data foundation built from the Grundschutz++ catalogue of the German Federal Office for
Information Security (BSI). Tools that use it get the requirements, their structure and their history in a stable
form, without having to understand the BSI's source format themselves.

This is not an official BSI offering.

## Status

**Early, no release yet.** The decisions so far are ADRs (in German) in [`docs/adr/`](docs/adr/). The first
component is the form guard (`cmd/formguard`): it derives the shape of every BSI state and stops when the shape is
new. Until there is a release, nothing here is meant to be used.

## What it is going to contain

- **One translation** of the BSI format into a documented canonical form, with a written specification and test
  vectors that every implementation must reproduce.
- **A fact book per BSI state:** one line per requirement, with facts and checksums instead of the wording. It is
  produced twice, by two independent readers in two languages that share no code, and both results must match
  byte for byte.
- **A form guard** that notices when the BSI changes the shape of its data and stops before anything is released.
- **All past BSI states as a regression suite.**
- **Releases** with a manifest, checksums and provenance back to the BSI commit.

## Licence

- Code, the specification and the project's own documentation: `Apache-2.0`.
  Copyright (c) 2026 Bruno Deanoz. See [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE).
- Data derived from the BSI catalogue: `CC-BY-SA-4.0`, with the BSI as the original author. See
  [`LICENSES/CC-BY-SA-4.0.txt`](LICENSES/CC-BY-SA-4.0.txt).

Which path falls under which licence is recorded in [`REUSE.toml`](REUSE.toml).
