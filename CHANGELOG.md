# Changelog

Every release of this repository, newest first. A release holds the fact books of all BSI states up to the commit
named in its manifest; see [ADR 0003](docs/adr/0003-releases.md) for what a release contains and how to verify it.

Each release has a section `## [X.Y.Z] - YYYY-MM-DD`; the release workflow refuses to run without one. A release that
turns out to be wrong is never changed or removed: a later release fixes it, and its section here says so.

## [Unreleased]

- Released BSI states: `conformance/states/freigabe/` holds the BSI's files of the newest released state unchanged,
  with `freigabe.json` ([ADR 0005](docs/adr/0005-schleuse-fuer-bsi-staende.md)). A scheduled gate proposes a new state
  as a pull request after a settle time; it is released when a person merges it. The CI and the release workflow read
  the released state; `conformance/bsi-head` is gone.
- The settle time is one hour for BSI states from 21 December 2026 (twelve hours before), and the gate follows only the
  main line of the BSI's repository (ADR 0005, addenda of 20 December 2026).
- A released state has an identifier `fg1:` (SHA-256 of `freigabe.json`). Other repositories read it with
  `reader/read_freigabe.py` (Python standard library only), which checks the size and SHA-256 of every file they
  declare in a need file ([ADR 0006](docs/adr/0006-bedarf-und-kennung.md),
  [specification freigabe-v1](docs/spec/freigabe-v1.md)).
- The form guard compares a state with the last accepted state instead of the union of all of them, and records the
  characters of every text and CSV column ([ADR 0004](docs/adr/0004-formwaechter-letzter-stand.md)). It now also stops
  at the BSI commit `f0edb1b` of 13 August 2026. The fact books do not change.
- The gate reports a new reason for a halt even when it differs from the last one only in digits, for example another
  code point or OSCAL version.
- A state the gate stopped at can be released by hand with the same script and checks
  ([docs/releasing-by-hand.md](docs/releasing-by-hand.md)).
- The gate reports a release pull request that has a conflict, and points from older release pull requests to a newer one.
- The form guard also checks the BSI's mapping file: its form, and that every target is in the catalog of the same state
  ([ADR 0007](docs/adr/0007-formpruefung-mapping-datei.md)). The gate no longer stops at every change of that file, only at a new
  form, a contradiction or a missing target. The release pull request shows what changed: new and removed mappings, other
  targets, sources and relationships, and requirements that are neither mapped nor listed as unmapped any more.
- The form guard stops when the mapping file contradicts itself, and 64 attacks on that file run in CI and before every
  release ([conformance/mutations](conformance/mutations/README.md)).
- When the form guard stops at the mapping file and at the catalog, the issue names both reasons.
- The gate's script runs as a whole in CI, on BSI states made up for the test: every kind of stop, a release and a stop
  accepted by hand ([conformance/gate](conformance/gate/test_gate.py)).

## [0.1.0] - 2026-12-19

The first release.

- The fact books of all 20 BSI states from 27 July to 18 December 2026, up to the BSI commit `6d4a2b8`, written as
  [specification v1](docs/spec/faktenbuch-v1.md) defines them.
- Every state has passed the form guard, and both readers, in Go and in Python, wrote the same bytes for it.
- `MANIFEST.json` names, for each state, its BSI commit and date, the fingerprint `fb1`, and the size and SHA-256 of
  each file. Each file carries an attestation that this repository's release workflow built it from `main`.

How to check a release, read a fact book and get from a fact to the BSI's wording:
[docs/using-a-release.md](docs/using-a-release.md).
