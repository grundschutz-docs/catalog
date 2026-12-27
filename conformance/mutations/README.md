# Mutations: attacking the form guard

The form guard is the gate in front of everything else: when it misses a change of form, both readers may read the
new form the same wrong way, and their agreement proves nothing. A second implementation of the guard would share the
blind spots of its specification. This directory attacks the guard instead.

`attacks.py` lists changes a publisher could plausibly make to a BSI state, each as a small function that changes
**one** thing in a copy of a real state. `scripts/mutations.py` applies each one and asks three independent checks:

| check | notices a change when |
|---|---|
| form guard | it stops (exit 1) or fails on the input (exit 2) |
| readers | both reject the state |
| fact book | every entry that changed carries a new contradiction (`widersprueche`) |

A change that passes all three and still changes the fact book is **silent**. An entry that changed without a new
contradiction of its own, or disappeared, makes the change silent even when other entries are marked. For a change of form that is a blind
spot: a new form reached the data unnoticed. The two readers are the referee; no third implementation is needed.

## Classes and verdicts

| class | means | fails when |
|---|---|---|
| `form` | how the data is represented changes; what every requirement, group, practice and target object says stays the same | silent (blind spot) |
| `content` | what something says changes, consistently in every place that repeats it; the representation stays the same | never; `review` when the fact book does not change |
| `unclear` | a person has to decide | never; listed as `decide` |

Whatever the class, the two readers must agree: a state one accepts and the other rejects, or two different fact
books, always fails. So does a crash of the guard or a reader (Go `panic:`, Python `error: internal:`); a crash is
not a rejection.

A content change must stay consistent. The title of a practice, for example, is repeated in a prop of every
requirement below it; changing only one of them is a contradiction, and the readers rightly mark it.

## Independence

The attack list was written by someone who had not seen the guard, the readers or their tests, from the BSI's
documentation, the history of its repository and the fact book specification only. Mutations derived from a real
change in the BSI history say so in `origin`. Keep it that way: a new mutation is written from what the BSI could do,
never from what the guard happens to check.

## Known failures

`known-failures.tsv` lists failures that are understood but not fixed yet, one `id<TAB>reason` per line. They are
reported and do not fail the run. An id that no longer fails does fail it, so a fixed entry has to be removed. A new
entry needs a reason that holds up in review; the script cannot tell an honest entry from a convenient one.

## Expected outcomes

The verdicts above only judge whether an outcome fits its class. A guard that got weaker could still pass: an
`unclear` mutation never fails, a change the readers also reject is caught either way, and most states that stop
are stopped by more than one rule. So `expected-outcomes.tsv` records, for every mutation, what the readers did and
what the guard did, with a short hash of the reasons it gave. Any other outcome fails the run, better or worse, until
a person has looked at it; the run prints the guard's reasons for each difference and writes the new outcomes to
`outcomes.tsv` in its work directory. This is how `conformance/states/expected-stops` works for the real states.
Switching off one rule of the guard on purpose makes the run fail (measured on 2026-12-20): the rule for new values of
a closed enumeration changes nine outcomes, two of them to quiet; the character profile eleven, three to quiet;
comparing with the union of all accepted states instead of the last one four, two to quiet (a third stays stopped by
the required fields of the last state); the rule for combining marks two. That rule stops nothing on its own any more,
since the character profile also sees the mark (`char=U+0308`), but its reason (`marks=combining`) is the one that
tells a person the text is not NFC.

The fingerprint is taken over what a reason says about the rule, not about the content of the base state: before
hashing, "present in 656 of 657" becomes "present in some" (and "present in 0 of 657" becomes "present in none"),
UUIDs become `<uuid>`, readable identifiers such as `BES.2.2` become `<id>`, those of the compendium `<source>`,
positions in JSON errors `<n>`, and repeated lines count once. Measured on
2026-12-20 with the base state minus one requirement (GC.8.1): without this, 7 of 87 fingerprints moved; with it, none
did, and switching off a rule changes exactly as many outcomes as before.

The outcomes belong to one base state, the newest released BSI state in `conformance/states/freigabe/` (ADR 0005).
When a new state is released with the same form, the outcomes should not move. If they do, or if a mutation raises
because the BSI changed what it targets, the run fails: read every difference, adapt the mutation if needed, and
then replace the expected file.

## The mapping file

`attacks_mapping.py` attacks the BSI's mapping file ([ADR 0007](../../docs/adr/0007-formpruefung-mapping-datei.md)), with
`scripts/mutations.py --mapping`. The rules above hold, with these differences:

- **There is no referee.** No reader reads the file, so the form guard is the only check. A `form` change it is quiet
  about is a blind spot.
- `form` includes references: the file points to something that is not there, or contradicts itself. A mutation may
  change the catalog instead, because the catalog moves on while the mapping file stays.
- A `content` change that stops is listed as `review`. It may be a false alarm.
- The last column of an outcome is `noted` when the guard says more or less without stopping than for the base state.
- The files are `known-mapping-failures.tsv` and `expected-mapping-outcomes.tsv`. The function gets the parsed mapping
  file and the parsed catalog, `def _(m, d)`; `raw` applies to the mapping file.

The list was written on 2026-12-27 by a language model in a context of its own. It had the BSI's repository and the
contract, and was told not to open this repository. It did see `AGENTS.md`, the name of the branch and the subjects of
the last commits, which its tool loads by itself; none of them says what is checked in the mapping file.

First run: 14 of 37 `form` changes were blind spots. Seven are closed by rules about contradictions inside the file: two
spellings of the targets in one group, one identifier with two UUIDs, a pair assigned twice, a requirement both mapped
and unmapped, white space in an identifier. All released versions of the file satisfy them. The other seven are in
`known-mapping-failures.tsv` with their reasons.

## Contract of `attacks.py`

```python
@mutation(id, title, cls, origin, why)
def _(d, ns):
    ...
```

- `d` is the parsed catalog (modify in place); `ns` is a `pathlib.Path` to a private copy of the namespace directory.
- Return `None`, or a function `raw(b: bytes) -> bytes` applied to the serialized catalog
  (`json.dumps(d, ensure_ascii=False, indent=2)` as UTF-8) for byte-level changes such as a BOM or duplicate keys.
- Deterministic. Raise when the base state lacks what the mutation targets; the run also stops on a mutation that
  changes nothing.
- `origin`: `history:<commit> <date> <what>`, `doc:<file> <what>`, `oscal:<element>` or `conceivable`.

The list also holds changes that must not matter: minified or ASCII-escaped JSON, another key order, other line
endings and fully quoted CSV. For them the guard stays quiet and both readers write the base fact book
(`unchanged`); a false alarm would show as a changed outcome.
