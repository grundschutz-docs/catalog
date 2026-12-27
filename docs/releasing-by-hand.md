# Releasing a BSI state by hand

The gate opens an issue "Freigabe angehalten" when it stops. Nothing is broken then: the website and rag stay on the
last released state, and there is no hurry. This page is for the two halts a person can accept:

| halt | what happened |
|---|---|
| `halt-form` | the form guard found a form the last released state did not have ([ADR 0004](adr/0004-formwaechter-letzter-stand.md)) |
| `halt-mapping` | the form guard found a new form in the mapping file, a contradiction in it, or a target that is not in the catalog ([ADR 0007](adr/0007-formpruefung-mapping-datei.md)) |

Every other halt is an error to find and fix, not something to accept. For `halt-leser` the order is fixed: first the
specification and its test vectors, then both readers, each on its own, and only then the state.

## 1. Prepare the state

You need a clean clone of this repository on `main`, and a full, current clone of the BSI repository.

```sh
git switch main && git pull --ff-only
git -C <BSI clone> fetch origin
go build -o /tmp/formguard ./cmd/formguard && go build -o /tmp/factbook ./cmd/factbook && go build -o /tmp/freigabe ./cmd/freigabe
/tmp/freigabe kandidat -bsi <BSI clone> -ref origin/main      # "commit" is the state in question
ACCEPT_HALT=<that commit, 40 digits> sh scripts/freigabe-vorschlag.sh <absolute path of the BSI clone> origin/main \
  /tmp/release /tmp/freigabe /tmp/formguard /tmp/factbook python/factbook-py
```

`/tmp/release` must be new or empty. The script pushes nothing and leaves the working tree as it was. It writes the
state, the accepted forms, the test vector and, if the form guard stopped, the line in `expected-stops` or
`expected-mapping-stops`, commits them with your Git identity, and runs the same checks as the gate. If it stops again,
`urteil.json` and `gruende.txt` say why.

## 2. Look before you accept

`ACCEPT_HALT` only prepares the commit. The decision is made here:

- **`gruende.txt`: read every reason**, also after a `halt-mapping`: the form guard may have stopped as well. The issue
  says so, but read the reasons of your own run.
  - `new …`: no released state had this. What did the BSI change, and is it meant? Its commit message often says so.
  - `back …`: an earlier form returns. Does the BSI go back on purpose, or is the state half finished?
  - `required …`: a field is no longer everywhere. Is it gone for good?
  - `integrity …`: an identifier, link or placeholder does not resolve. This is hardly ever a new form; ask the BSI
    before you accept it.
- **Do the readers read the new form correctly?** Two readers can agree and both miss a field that is new. If a fact
  belongs to it, the specification comes first.
- **Mapping file:** read the section about it in `/tmp/release/body.md`: new and removed mappings, other targets and
  relationships. The website and rag read the file, by UUID. A target named by an identifier that now belongs to
  another requirement is noted there; that alone is no reason to stop.

If anything is unclear, stop here. Nothing has been published.

## 3. Open the pull request

```sh
git fetch /tmp/release/freigabe.bundle HEAD:refs/heads/freigabe/<first 12 digits of the BSI commit>
git switch freigabe/<first 12 digits of the BSI commit>
```

If `/tmp/release/mutations.txt` exists, the mutations harness did not keep its expected outcomes, and the check `test`
fails until this is settled in a **second commit** on the branch:

- An outcome moved: read each difference at the end of `mutations.txt`. A guard that became quiet needs an explanation. Then
  copy `outcomes.tsv` over `conformance/mutations/expected-outcomes.tsv`.
- A mutation raised, and there is no `outcomes.tsv`: the BSI changed what it targets. Adapt it in `attacks.py`
  ([rules](../conformance/mutations/README.md)) and run the harness again.

The same holds for `mapping-mutations.txt`, the attacks on the mapping file: there the files are `mapping-outcomes.tsv`,
`expected-mapping-outcomes.tsv` and `attacks_mapping.py`.

Replace the `TODO` in `/tmp/release/body.md` with what the BSI changed and why you accept it. Then:

```sh
git push -u origin HEAD
gh pr create --base main --title "$(git log -1 --format=%s origin/main..HEAD --grep='^chore(freigabe)')" --body-file /tmp/release/body.md
gh pr comment --body-file /tmp/release/kommentar.md
```

Merge by rebase when there are two commits. With the branch name above, the gate sees that the state is being dealt
with: its next run closes the issue and looks after the pull request instead.
