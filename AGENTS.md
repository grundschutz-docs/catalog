# AGENTS.md

Guidance for coding agents working on this repository. People should start with [README.md](README.md) and
[CONTRIBUTING.md](CONTRIBUTING.md); everything here is also there or in the ADRs.

## What this is

A checked, versioned data foundation built from the BSI Grundschutz++ catalog: a form guard that stops when the BSI
changes the shape of its data, a binding [specification](docs/spec/faktenbuch-v1.md) of the fact book, two
independent readers (Go and Python) that must write the same bytes, and releases that anyone can verify.
Decisions are in [docs/adr/](docs/adr/) (in German).

## Build and test

```sh
sh scripts/setup-git.sh                       # once per clone: hooks and message template
go vet ./... && go test ./...                 # Go, standard library only
PYTHONPATH=python python3.15 -m unittest discover -s python/tests   # Python reader, standard library only
python3.15 -m unittest discover -s reader/tests                     # reader of released states, copied by other repositories
```

Replaying every BSI state and the differential test of both readers need a full clone of
`BSI-Bund/Stand-der-Technik-Bibliothek`; the commands are in CONTRIBUTING.md under "Setup". CI runs all of it on
every pull request.

## Rules that must not be broken casually

- **The specification comes first.** A change to what a fact is or how it is hashed changes the specification and
  its test vectors first, then both readers. Any change to an output byte for any input needs a new
  version of the specification (stated at its head; the decisions behind it are ADR 0002).
- **Two readers, no shared code.** The Python reader is written from the specification and the BSI's documentation
  only. It must not import, copy or mirror the Go code, and the Go code must not learn from it.
- **Strict, not forgiving.** Input that does not match the specification rejects the whole state (specification,
  section on errors). Never relax a
  check to make a state pass; find out what the BSI changed.
- **No judgements.** The data states what the catalog says. It does not rate, summarise or recommend (ADR 0001).
- **Releases are never changed or removed.** A wrong release is fixed by a later one (ADR 0003, point 9).
- **Data licence.** Data derived from the BSI catalog is CC BY-SA 4.0. Code, specification and documentation are
  Apache-2.0. Do not change licence files, SPDX lines or `REUSE.toml`.

## Conventions

- English for code, comments, documentation and commit messages; ADRs are in German.
- Conventional Commits, checked by the `commit-msg` hook and in CI; no AI attribution lines.
- Run `gofmt` on Go code. No new dependencies without a decision: Go and Python use the standard library only.
