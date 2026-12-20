# Released BSI states v1 (`conformance/states/freigabe/`)

Status: **version 1, draft.** The decision behind it is [ADR 0005](../adr/0005-schleuse-fuer-bsi-staende.md).

This text says what a released BSI state is, how it is stored in this repository, and how a program that reads it
can rely on it. Other repositories of the organisation read the BSI's data only through it.

Key words: MUST, MUST NOT and MAY are used as in RFC 2119. Field names are German, like the fact book's.

## 1. What is released

The **inputs** of a BSI state are, in [`BSI-Bund/Stand-der-Technik-Bibliothek`](https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek):

- `control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json`,
- `control_layer/Mappings/IT-GS2023-zu-GSpp/ITGS-to-GS++-mapping_collection.json`,
- every entry of `documentation/namespaces/` (not recursive). An entry name MUST start with a letter or digit and
  contain only ASCII letters, digits, `.`, `_` and `-`; a state with any other name, or with a link, submodule or
  directory there, is not released until this text says how to handle it.

An **input change** is a commit on the BSI's `main` that changes at least one input. A **released state** is the
content of all inputs at one such commit, copied byte for byte.

## 2. Where it is stored

On `main` of this repository, in `conformance/states/freigabe/`:

- `freigabe.json` (section 3);
- every input file, under its path in the BSI repository, for example
  `conformance/states/freigabe/control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json`.

Nothing else is in the folder. A file in the folder that is not listed in `freigabe.json` is an error.

**Every commit on `main` that changes `freigabe.json` is one released state**, and the order of those commits is the
order of the states. The newest released state is the folder at the newest commit. Earlier states are read from the
history of this repository, never from the BSI's:
`git log --reverse --topo-order --full-history --no-merges -- conformance/states/freigabe/freigabe.json`. Without
`--full-history`, Git drops commits whose change a later commit undoes.

## 3. `freigabe.json`

A JSON object with exactly these fields, in this order:

| Field | Type | Meaning |
|---|---|---|
| `format` | number | `1` |
| `bsi_repository` | string | `https://github.com/BSI-Bund/Stand-der-Technik-Bibliothek` |
| `bsi_commit` | string | the input change, 40 lowercase hex digits |
| `bsi_datum` | string | its committer date at the BSI, as `git log --format=%cI` prints it |
| `fb1` | string | the fingerprint of the fact book of this state ([faktenbuch-v1](faktenbuch-v1.md)) |
| `ruhefrist_stunden` | number | section 4: `12` or `1`, set by `bsi_datum` |
| `ruhefrist_erfuellt` | boolean | section 4 |
| `abgeloest_durch` | string or null | section 4 |
| `abgeloest_nach_minuten` | number or null | section 4 |
| `urheber` | string | `Bundesamt für Sicherheit in der Informationstechnik (BSI)` |
| `lizenz` | string | `CC-BY-SA-4.0` |
| `lizenz_url` | string | `https://creativecommons.org/licenses/by-sa/4.0/` |
| `veraendert` | boolean | `false`: the files are copied without change |
| `dateien` | array | one object per input file, sorted by `pfad` (bytewise) |

Each object in `dateien` has exactly, in this order:

| Field | Type | Meaning |
|---|---|---|
| `pfad` | string | path in the BSI repository, `/` as separator |
| `groesse` | number | size in bytes |
| `blob` | string | Git blob ID of the file at `bsi_commit` (SHA-1 of `blob <size>\0<content>`), 40 lowercase hex digits |
| `sha256` | string | SHA-256 of the content, 64 lowercase hex digits |

`sha256` and `groesse` are what a reader checks the bytes it actually read against (section 6). They do not protect
against a change in this repository, since they sit in the same commit as the file; they protect the reader against
everything between Git's objects and its own read: attributes, file systems that fold case, caches, archives.

The file is UTF-8, indented by two spaces, without escaping of `<`, `>` and `&`, and ends with one line feed. A
reader MAY accept any valid JSON with these fields; this repository's checks require exactly this form, so that one
content has one byte sequence.

## 4. Settle time

The BSI often changes inputs in several commits within minutes. A state that the BSI followed within the settle time
was still being worked on and is not released as a new state.

The settle time depends only on the BSI commit's committer time: `12` hours for a commit before
2026-12-21T00:00:00Z, `1` hour from then on. A recorded state keeps the value of its own commit; `ruhefrist_stunden`
MUST be that value. The change is measured, not guessed: on the BSI's `main`, the 13 input changes on its first-parent
line up to 2026-12-18 came at least 64 hours apart, and every state that was superseded within minutes was a commit on
a branch, which the gate no longer takes (below). The one hour stays as a guard against a merge that the BSI corrects
at once. It does not cover a correction that comes later: on 2026-08-13 a fix followed a branch commit after
62 minutes. On the first-parent line, such a correction is a new state, and the gate offers it as a second pull request.

For a released state at commit `c`: let `n` be the first input change after `c` on the BSI's `main`
(`git log --reverse --ancestry-path --full-history --no-merges c..main -- <inputs>`; without `--full-history`, Git hides
commits behind merges), and `d` the difference of their committer times.

- If `n` exists and `d` is less than `ruhefrist_stunden` hours: `ruhefrist_erfuellt` is `false`, `abgeloest_durch` is
  `n`, `abgeloest_nach_minuten` is `d` in whole minutes, rounded down.
- Otherwise `ruhefrist_erfuellt` is `true` and both other fields are `null`.

Committer clocks are not ordered: if `n` has an earlier committer time than `c`, `d` is taken as 0.

The BSI works on branches and merges them into its `main`. Measured on 2026-12-20: the 13 backfilled states with
`ruhefrist_erfuellt` `true` have exactly the inputs of the 13 commits on the first-parent line of the BSI's `main` that
changed an input (all merges); the seven with `false` are commits on branches whose inputs were never the inputs of
`main`. So the gate takes as its candidate the commit on the first-parent line of `main` since which the inputs are
those at its tip (usually a merge), and releases it only if its inputs differ from the released ones.

The fields above look at commits, not merges, so they do not see two merges in a row. The newest released state is
therefore also checked against the first-parent line: no commit there after `c` whose inputs differ from those of `c`
may come within the settle time. A merge that brings the same inputs as `c` onto `main` is not a change.

Both walks along the first-parent line list commits without a path filter and compare the inputs themselves (mode and
object of the catalog, the mapping file and the namespace directory). With a path filter, Git's history simplification
drops a merge that equals one of its parents, even with `--full-history`. The commits after `c` on the first-parent
line are those on the first-parent line of `main` that also descend from `c`; `--first-parent` together with
`--ancestry-path` is not enough, since Git then misses the merge if `c` is not the last commit of its branch.

The first-parent line is taken as the history of the BSI's `main`. If `main` were ever moved forward onto a branch
that had merged `main`, that line would run through the branch and the candidate could be an older commit. The gate
cannot tell this apart; the person who merges the release pull request sees the candidate and its date.

These are facts about the BSI's history, not a verdict on the state. A state is released as new only when it is
`true` and at least `ruhefrist_stunden` hours old. States with `false` exist only from the backfill of the history
before this text (ADR 0005, point 5).

## 5. Checks in this repository

Without the BSI repository, on every change (`freigabe pruefen`), on the folder as Git stores it at `HEAD` (from Git
objects, not from the working tree) and on the working tree:

- `freigabe.json` has exactly the fields above, in the byte form above, `format` 1;
- `pfad` values are unique, sorted, relative, without `.`, `..` or empty parts, and each is one of the inputs of
  section 1; exactly one catalog file, exactly one mapping file, at most 64 files in total;
- every listed file is in the folder as a regular file (no link) with Git mode `100644`, with the listed size, blob ID
  and SHA-256, at most 64 MiB for the catalog and 16 MiB for every other file;
- no other file is in the folder;
- the fact book of these files has the listed `fb1`;
- no Git attribute lets Git change the bytes of a listed file: `text` is unset (`.gitattributes` holds
  `conformance/states/freigabe/** -text`), and `eol`, `filter`, `working-tree-encoding`, `ident`, `export-subst` and
  `export-ignore` are unspecified;
- no path in the repository lies under a directory that differs from the folder or one of its parents only in case
  (Unicode simple case folding, so the long s "ſ" counts as "s"), and no two paths in the folder differ only in case:
  on a case-insensitive file system such a path would replace a released file;
- no directory on the way to a listed file has `export-ignore` or `export-subst`, which change archive downloads.

With the BSI repository, for a pull request and for every push to `main` (`freigabe abgleichen`): every commit since
the base that changes the folder or any `.gitattributes` (in any directory), oldest first, with the full history and including merges (a merge
can change the folder itself), so that no commit is hidden. Each is checked as above; one that releases a new state
(its `freigabe.json` differs from the state before) is also compared. Whatever the history, the end state counts as
well: the folder at `HEAD` is checked, and compared if its `freigabe.json` differs from the one at the base:

- `bsi_commit` is reachable from the BSI's `main`;
- it is a descendant of the `bsi_commit` of the state before;
- the listed files are exactly the inputs of the BSI tree at `bsi_commit`, each with the same blob ID and mode `100644`;
  a link, submodule or directory among them is an error;
- `bsi_datum` and the fields of section 4 match the BSI's history.

## 6. Reading a released state

A program in another repository that reads a released state:

- MUST check out this repository at a commit that is reachable from its `main`, and SHOULD record that commit;
- MUST read only files listed in `freigabe.json`, under `conformance/states/freigabe/` and their `pfad`;
- MUST NOT read the BSI repository for the same purpose;
- MUST compare the size and SHA-256 of every file it reads with `groesse` and `sha256`, and stop on any difference.
  The checks of section 5 cover what Git stores; only the reader can see what reached it after a checkout, a download
  or on its own file system;
- MUST name the source, the BSI as author, the license and that nothing was changed when it passes the data on; the
  fields of section 3 hold all four.
