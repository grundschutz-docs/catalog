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

The file is UTF-8, its fields in the order of the table, indented by two spaces, with non-ASCII characters written as
they are and without escaping of `<`, `>` and `&`, and ends with one line feed. One content has exactly one byte
sequence. A reader MUST refuse any other byte form (section 9): the identifier of a state (section 7) is computed over
these bytes.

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

- MUST NOT read the BSI repository for the same purpose;
- MUST read only files listed in `freigabe.json`, under the folder of the state and their `pfad`;
- MUST compare the size and SHA-256 of every file it reads with `groesse` and `sha256`, and stop on any difference.
  The checks of section 5 cover what Git stores; only the reader can see what reached it after a checkout, a download
  or on its own file system;
- MUST open every file without following a link in any part of its path, without blocking (a FIFO or device must not
  stall it), check on the opened file that it is a regular file of size `groesse`, and read at most `groesse` + 1
  bytes; `groesse` is an integer from 0 to the limit of section 5 (64 MiB for the catalog, 16 MiB for every other
  file);
- MUST name the source, the BSI as author and the license when it passes the data on; the fields of section 3 hold
  them. If it passes the files on unchanged, it says so. If it passes on data derived from them (another form, a
  selection), it MUST say that the data is derived and name the released state by its identifier (section 7); it MUST
  NOT call derived data unchanged. What the license requires for derived data is the program's to check.

A repository of the organisation checks out this repository at a commit reachable from its `main` and records that
commit. A program outside the organisation that gets the folder another way (an archive, a mirror) relies on the
identifier it expects instead.

## 7. Identifier of a released state

A released state is identified by `fg1:` followed by the SHA-256 of the bytes of its `freigabe.json`, as 64 lowercase
hex digits. The bytes are those stored in this repository (the Git blob); a reader computes the identifier over the
bytes it read, which it accepts only in the byte form of section 3, so the two agree. For the state released at the
time of writing this section (BSI commit `6f7bfa3`):
`fg1:83163ebbebb72bfdcac89163011c3dc9de621c23b305499f6f10c6748aaa2512`.

What it names: the files of the state (through their size and SHA-256) together with what this repository recorded
about them (the BSI commit and date, the fact book fingerprint, the settle time fields, author and license). Equal
identifiers mean equal bytes of every file and equal records. A change of the records alone, such as a corrected
field, gives a new identifier for the same files; that is a new released state on purpose (section 2).

The identifier is a name, not a proof of origin: anyone can compute one for any folder. Trust comes from where the
folder was read (this repository's `main`) or, for programs outside, from comparing with the identifier they expect.
The prefix `fg1:` stays as long as the identifier is the SHA-256 of these bytes, whatever the `format` of the file; a
different scheme gets a different prefix.

A program that derives data from a released state SHOULD record the identifier with its output, together with
`bsi_commit` and `fb1`, so that the output can be traced back to the state, and through it to the BSI commit and the
commit of this repository that released it. The identifier can be checked only against a folder of this repository;
`bsi_commit` and `fb1` can be recomputed by anyone from the BSI's repository, without trusting this one.

## 8. Declared need (`freigabe-bedarf.json`)

A program declares which files of a released state it reads, in a file `freigabe-bedarf.json`:

```json
{
  "format": 1,
  "dateien": [
    "control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json",
    "documentation/namespaces/basethreats.csv"
  ]
}
```

- The file is UTF-8 JSON, at most 64 KiB, a single object with exactly these two fields and no key twice.
- `format` is `1`.
- `dateien` lists 1 to 64 paths, unique and sorted by their bytes. Each path follows the rules for `pfad` (section 5)
  and is one of the inputs of section 1. There are no patterns: a file the BSI adds is read only once a program asks
  for it.

A reader given a need reads exactly the files in `dateien`, each checked as in section 6, and nothing else, even if
the folder holds more. If a file in `dateien` is not listed in `freigabe.json`, it stops: the BSI removed or renamed a
file that the program uses. The program stays on the state it read before and SHOULD report the failure to a person.

A repository of the organisation keeps one need at its root, the union of what its programs read. Programs outside
the organisation need no entry anywhere. (Reading the needs in this repository, to name in a release pull request
which programs a changed file concerns, is deferred: ADR 0006, point 5.)

## 9. The reader in this repository

`reader/read_freigabe.py` implements sections 3 and 6 to 8, in Python with the standard library only, written from
this text. Given the folder of a released state and a need, it returns the requested files, the fields of section 3
and the identifier of the state, or it stops with a message. It never returns part of a state.

Beyond the checks of sections 6 and 8, it refuses:

- a `freigabe.json` larger than 1 MiB, not UTF-8, with a byte order mark, with a key twice, with `NaN` or `Infinity`,
  nested too deeply or with numbers longer than Python reads, with a field missing or unknown, of the wrong type (a
  boolean is not a number), or not in the byte form of section 3;
- any value of section 3 that differs from what that section fixes: `format`, `bsi_repository`, `urheber`, `lizenz`,
  `lizenz_url`, `veraendert`; a `bsi_commit`, `fb1`, `blob` or `sha256` not in its form; a `bsi_datum` that is not an
  RFC 3339 date; `ruhefrist_stunden` other than the value section 4 gives for `bsi_datum`; settle time fields that
  contradict each other;
- `dateien` with a path that is not an input of section 1, not sorted by bytes or with a path twice, without exactly
  one catalog and one mapping file, or with more than 64 entries;
- a need file that is a link, not a regular file, or larger than 64 KiB.

A value it reports in a message is shortened. It holds at most one file in memory at a time beside those it returns,
so its memory is bounded by the sizes of section 5: at most about 1.1 GiB for 64 files at their limits.

It runs where Python can open a file relative to a directory without following links (`dir_fd` with `O_NOFOLLOW`):
Linux, macOS and other POSIX systems. On other systems, Windows among them, it refuses to run instead of reading less
carefully.

Run as a program (`python3 read_freigabe.py <folder> <need>`), it prints the identifier, the BSI commit and the
requested files with their sizes as JSON, and ends with exit code 0; with 1 if the state or the need is refused; with 2
on a usage error.

Other repositories MAY copy the file. A copy keeps its first four lines unchanged, which name this repository and the
license (Apache-2.0), and its Git blob ID equals that of `reader/read_freigabe.py` at some commit reachable from `main`
of this repository. What else Apache-2.0 asks of the repository holding the copy (the license text, notices) is
checked there before the first copy.

## 10. Changing this contract

`freigabe.json`, the identifier and the need are read by programs outside this repository. A change that a reader of
the current format would read wrongly or refuse, an added field included, needs a new `format` value, and this text
describes it before the first state or need uses it. A reader refuses every `format` value it does not know.

A new format of `freigabe.json` comes in this order: the reader in this repository learns it while every state is
still written in the old one; the copies in the repositories of the organisation are updated, and each shows in its
output the identifier of a state read by the new reader; only then is the first state written in the new
format. A reader keeps accepting every earlier format, since earlier states stay in the history as they were. A new
format of the need comes the other way round: this repository learns it first, then a program may use it.
