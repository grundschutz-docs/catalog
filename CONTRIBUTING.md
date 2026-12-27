# Contributing

Issues are welcome, also without code: a fact that is wrong, a BSI state that is read incorrectly, a use case the
data does not cover.

## Setup

```sh
sh scripts/setup-git.sh    # once per clone: commit hooks and message template
```

Build and test (Go, standard library only):

```sh
go vet ./... && go test ./...
go build -o formguard ./cmd/formguard && go build -o factbook ./cmd/factbook
# replay every released BSI state (conformance/states/freigabe/) through the form guard and the
# fact book readers, from this repository's history, or the same states from a full BSI clone
sh scripts/replay-states.sh --freigabe ./formguard ./factbook python/factbook-py
sh scripts/replay-states.sh <path to the BSI clone> ./formguard ./factbook python/factbook-py

# Python reader (Python 3.15, standard library only)
PYTHONPATH=python python3.15 -m unittest discover -s python/tests
python3.15 -m unittest discover -s reader/tests
# scripts of the gate
python3.15 -m unittest discover -s scripts/tests
# the script of the gate as a whole, on BSI states made up for the test (needs a full BSI clone, about 90 seconds)
python3.15 conformance/gate/test_gate.py <path to the BSI clone>
# differential test: <state dir> holds catalog.json and ns/ (the namespace files)
python3.15 scripts/differential.py <state dir> /tmp/differential ./factbook python/factbook-py
# attacks on the form guard (conformance/mutations/README.md), same state dir; after a new
# released state, review every changed outcome before replacing expected-outcomes.tsv
python3.15 scripts/mutations.py <state dir> /tmp/mutations conformance/states/accepted-form.json ./formguard \
  conformance/mutations/known-failures.tsv conformance/mutations/expected-outcomes.tsv conformance/mutations/attacks.py \
  ./factbook python/factbook-py
# the same for the mapping file, which <state dir> holds as mapping.json
python3.15 scripts/mutations.py --mapping <state dir> /tmp/mapping-mutations conformance/states/accepted-mapping-form.json \
  ./formguard conformance/mutations/known-mapping-failures.tsv conformance/mutations/expected-mapping-outcomes.tsv \
  conformance/mutations/attacks_mapping.py

# released BSI states (ADR 0005, docs/spec/freigabe-v1.md): check the folder without the BSI, replay
# the released states, and compare the commits of a branch that change them with a BSI clone
go build -o freigabe ./cmd/freigabe
./freigabe pruefen
sh scripts/replay-states.sh --freigabe ./formguard ./factbook python/factbook-py
./freigabe abgleichen -bsi <path to the BSI clone> -seit origin/main
# after a halt of the gate: docs/releasing-by-hand.md
# release a new BSI state into conformance/states/freigabe/ (one commit per state)
./freigabe erzeugen -bsi <path to the BSI clone> -commit <BSI commit>
# what the gate (.github/workflows/freigabe.yml) decides and prepares, run locally from a clean
# working tree; it commits only locally and resets afterwards, the result is in <out dir>
./freigabe kandidat -bsi <path to the BSI clone> -ref origin/main
sh scripts/freigabe-vorschlag.sh <path to the BSI clone> origin/main <out dir> ./freigabe ./formguard ./factbook python/factbook-py
# rehearsal: in a throwaway clone, reset the folder, accepted-form.json, accepted-mapping-form.json,
# factbook-vectors, expected-stops and expected-mapping-stops to an earlier released state, and pass an older
# BSI commit as <ref>; the result must equal main

# a release (ADR 0003): FACTBOOK_OUT keeps the fact books of the replay, manifest builds and verifies
go build -o manifest ./cmd/manifest
./manifest verify -dir <release dir> -vectors conformance/states/factbook-vectors
```

## Rules of this repository

- **The specification comes first.** What a fact is and how it is hashed is defined in the specification and its
  test vectors, not in code. A change to a fact changes the specification first.
- **Two readers, no shared code.** The second reader is written from the BSI's own documentation only. It must not
  import, copy or mirror the producer.
- **No judgements.** The data states what the catalog says. It does not rate, summarise or recommend.

## Commits

Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/):

```
<type>(<scope>): <summary>
```

- **Types:** `feat`, `fix`, `docs`, `test`, `refactor`, `perf`, `build`, `ci`, `chore`, `revert`.
- **Scopes** (optional): `spec`, `reader`, `producer`, `conformance`, `release`, `ci`, `adr`, `factbook`, `freigabe`. New scopes are added here with their first use. Leave the scope out for a
  change that touches the whole repository.
- **Summary:** imperative mood ("add", not "added"), first word in lower case, no full stop at the end. Aim for
  50 characters, 72 is the hard limit, counting the whole first line.
- **Body:** separated by a blank line. Explain why the change is needed, not what the diff already shows. Wrap at
  72 characters.
- **Footer:** references such as `Refs: #12` or `Refs: ADR-0002`. Mark breaking changes with `!` before the colon.
- **No AI attribution:** no `Co-Authored-By`, `Claude-Session` or "generated with" line. The person who opens the
  pull request answers for the change.

The `commit-msg` hook checks this locally, and a CI job checks every commit and the pull request title.

## Branches and pull requests

- `main` always builds and passes the tests. Nothing is committed to it directly.
- Work on a branch named `<type>/<short-kebab-description>`, for example `feat/form-guard`. Keep it short-lived.
- Open a pull request and let the required checks pass. Merge by rebase (every commit is meaningful) or by squash
  (the branch holds work-in-progress commits). No merge commits.
- Do not stack pull requests on top of each other. Wait for one to be merged, then branch from `main`.
- History on `main` is never rewritten.

## Decisions

A decision that shapes the structure, the data, the interfaces, security or the dependencies is written down as an
ADR in [`docs/adr/`](docs/adr/) before it is implemented. Use [`0000-template.md`](docs/adr/0000-template.md).

ADRs are written in German, because Grundschutz++ is meant mostly for German companies and institutions. Code,
comments, commit messages, the specification and the other files of the repository are in English. German terms stay
where they are names, for example the field names of the canonical form.

## Working with AI

Using AI to help write a pull request, including the actual code, is fine here. This project is built that way. No disclosure is required, there is no "explain every line" gate, and nobody gets a hard time for using the tools they have.

So this is not a warning. It is what is actually looked at in a review, written down so you know it before you spend the effort.

- **You are the director, the AI is the worker.** It executes, the design is yours. A model has no need of its own, and architecture is the answer to a problem somebody actually *has*: "I needed this, it was missing, so it had to look like this". That problem is yours. A model can build a shape, but it cannot tell you why that shape is right for a requirement it never had. So the question about a pull request is never "did you type this yourself", it is "what does this make possible, and why in this form".
- **Syntax is not the bar, the decision is.** You do not need to produce Go or Python from memory to contribute here. You do need to know what *capability* changed, not the diff line by line: does it change what counts as a fact or how a fact is hashed, does it let one reader learn from the other, does it change a release file in a way an existing reader would misread, does it make a reader accept BSI input it used to reject. If it changes the specification or what ends up in a release, be ready to say why this way and not another.
- **Green is not the same as right.** A test that passes with and without your fix has tested nothing: put the bug back, see the test go red, fix it again, see it go green. Nobody expects a perfect test, but cover the case you wrote the fix for. Here that means running against the real BSI catalog and every recorded state, not only a hand-made fixture, and checking that both readers still agree. An AI will happily write "works as expected" about code it never ran.
- **Check the rules, do not assume them.** A model often adds a convenient library, a crash reporter or a permission without being asked, because that is what most projects do. Read your own diff for `go.mod`, the Python requirements and the permissions of the workflows and anything that touches the network before you open the pull request.

Letting a second model review the diff is a decent way to catch a missed edge case, and worth doing. It cannot answer the question of *fit*, though: it has the same blind spot as the first one, no stake in the project and no idea what it is for. That part stays with you.

If a contribution does not fit as it is, that is a conversation, not a wall. Say what you were after, you will hear what does not fit and why, and there is often another way to help or a version that does fit.
