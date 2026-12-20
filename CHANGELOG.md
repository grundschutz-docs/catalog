# Changelog

Every release of this repository, newest first. A release holds the fact books of all BSI states up to the commit
named in its manifest; see [ADR 0003](docs/adr/0003-releases.md) for what a release contains and how to verify it.

Each release has a section `## [X.Y.Z] - YYYY-MM-DD`; the release workflow refuses to run without one. A release that
turns out to be wrong is never changed or removed: a later release fixes it, and its section here says so.

## [Unreleased]

- The form guard compares a state with the last accepted state instead of the union of all of them, and records the
  characters of every text and CSV column ([ADR 0004](docs/adr/0004-formwaechter-letzter-stand.md)). It now also stops
  at the BSI commit `f0edb1b` of 13 August 2026. The fact books do not change.

## [0.1.0] - 2026-12-19

The first release.

- The fact books of all 20 BSI states from 27 July to 18 December 2026, up to the BSI commit `6d4a2b8`, written as
  [specification v1](docs/spec/faktenbuch-v1.md) defines them.
- Every state has passed the form guard, and both readers, in Go and in Python, wrote the same bytes for it.
- `MANIFEST.json` names, for each state, its BSI commit and date, the fingerprint `fb1`, and the size and SHA-256 of
  each file. Each file carries an attestation that this repository's release workflow built it from `main`.

How to check a release, read a fact book and get from a fact to the BSI's wording:
[docs/using-a-release.md](docs/using-a-release.md).
