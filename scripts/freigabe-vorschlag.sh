#!/bin/sh
# Prepares the release of the BSI's newest state (ADR 0005, point 6): the job "pruefen" of
# .github/workflows/freigabe.yml runs exactly this, and so can anyone locally.
#
# It decides (freigabe kandidat) and, for a candidate, writes the new released state into the
# working tree, checks it with the form guard, both readers, the replay, the differential test and
# the mutations harness, commits it locally and writes the pull request's texts and a patch. It
# never pushes. Every outcome is written to <out>/urteil.json; the job "melden" acts on it.
#
#   urteil       what happens next
#   nichts       nothing
#   warten       nothing yet: the settle time has not passed
#   offen        a release branch for this BSI commit exists already: "melden" looks after its pull
#                request instead of preparing the same state again in every run
#   halt-*       an issue for a person, with the reasons in <out>/gruende.txt (halt-fehler: a step of
#                this script itself failed after the decision)
#   freigabe     a pull request: <out>/freigabe.bundle with the release commit, <out>/basis with the
#                commit it is based on, <out>/body.md and <out>/kommentar.md
#
# A Git bundle, not a patch: it carries the commit with its objects byte for byte. A text patch loses
# the carriage returns of the BSI's CSV files (found in a rehearsal on the state of 2026-12-18).
#
# By hand, after a halt-form or halt-mapping (docs/releasing-by-hand.md): with ACCEPT_HALT=<BSI commit>
# a person accepts the halt of exactly this state. The script then goes on, records the stop in
# expected-stops, and commits as the person, not as the app. Every other check still halts, except the
# mutations harness: its differences are left in <out> for review, and the pull request's checks fail
# until they are dealt with. The workflow never sets this; "melden" refuses a commit made this way.
#
# Usage: freigabe-vorschlag.sh <BSI clone> <ref> <out> <freigabe> <formguard> <factbook> <second reader>
# Run from a clean working tree of this repository. Exit codes: 0 an urteil was written (also every
# halt), 2 usage or setup error.

set -u
bsi="${1:-}"; ref="${2:-}"; out="${3:-}"; fg="${4:-}"; guard="${5:-}"; reader="${6:-}"; reader2="${7:-}"
if [ -z "$bsi" ] || [ -z "$ref" ] || [ -z "$out" ] || [ ! -x "$fg" ] || [ ! -x "$guard" ] || [ ! -x "$reader" ] || [ ! -x "$reader2" ]; then
  echo "usage: freigabe-vorschlag.sh <BSI clone> <ref> <out> <freigabe> <formguard> <factbook> <second reader>" >&2
  exit 2
fi
for v in fg guard reader reader2; do
  eval "p=\$$v"
  case "$p" in /*) ;; *) eval "$v=\$PWD/\$p" ;; esac
done
accept="${ACCEPT_HALT:-}"
hand="" # the halts a person accepted, empty in every other run
mapping="" # why the mapping file stops the state, empty if it did not change
if [ -n "$accept" ] && ! printf '%s' "$accept" | grep -Eqx '[0-9a-f]{40}'; then
  echo "freigabe-vorschlag: ACCEPT_HALT must be a full BSI commit (40 hex digits)" >&2
  exit 2
fi
top=$(git rev-parse --show-toplevel) || exit 2
cd "$top" || exit 2
folder=conformance/states/freigabe
mkdir -p "$out" || exit 2
[ -z "$(ls -A "$out")" ] || { echo "freigabe-vorschlag: $out is not empty" >&2; exit 2; }
[ -z "$(git status --porcelain)" ] || { echo "freigabe-vorschlag: the working tree is not clean" >&2; exit 2; }
work=$(mktemp -d) || exit 2
trap 'rm -rf "$work"' EXIT

# halt <urteil> <reason> [<file with details>]: write the urteil, undo the working tree, stop.
halt() {
  # A changed mapping file is named in every halt, whatever else stopped the state.
  if [ -n "$mapping" ] && [ "$1" != halt-mapping ]; then set -- "$1" "$2; also, $mapping" "${3:-}"; fi
  python3 -c 'import json,sys; k=json.load(open(sys.argv[1])); k["urteil"]=sys.argv[2]; k["grund"]=sys.argv[3]; json.dump(k,open(sys.argv[1],"w"),indent=2)' "$out/urteil.json" "$1" "$2"
  if [ -n "${3:-}" ] && [ -f "$3" ]; then head -c 20000 "$3" > "$out/gruende.txt"; fi
  git reset -q --hard "$start"
  git clean -q -f -d -- "$folder" # new files the BSI added, which reset leaves
  echo "freigabe-vorschlag: $1: $2"
  exit 0
}

start=$(git rev-parse HEAD) || exit 2
"$fg" kandidat -bsi "$bsi" -ref "$ref" > "$out/urteil.json" || exit 2
urteil=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["urteil"])' "$out/urteil.json")
cand=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1])).get("commit",""))' "$out/urteil.json")
echo "freigabe-vorschlag: $urteil ${cand:-}"
case "$urteil" in
  freigabe) ;;
  # Not the end yet: the form guard is asked first, so that the issue names every reason. On
  # 2026-12-18 the form had changed as well, and the mapping file alone would have hidden it.
  halt-mapping) mapping=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["grund"])' "$out/urteil.json") ;;
  *) exit 0 ;;
esac
# What a person looked at is one state, not whatever is newest now.
if [ -n "$accept" ] && [ "$accept" != "$cand" ]; then
  echo "freigabe-vorschlag: ACCEPT_HALT names $accept, but the newest state is $cand; look at that one" >&2
  exit 2
fi
if [ -n "$mapping" ] && [ -n "$accept" ]; then
  hand="halt-mapping"
  printf '%s\n' "$mapping" > "$out/gruende.txt"
fi

# A branch per BSI commit, never overwritten (see .github/workflows/freigabe.yml): if it exists, the
# state was prepared and offered before. Read without a token; exit code 2 means no such branch.
branch="freigabe/$(printf '%s' "$cand" | cut -c1-12)"
rc=0
git ls-remote --exit-code --heads origin "refs/heads/$branch" > /dev/null 2>&1 || rc=$?
case $rc in
  0) python3 -c 'import json,sys; k=json.load(open(sys.argv[1])); k["urteil"]="offen"; k["grund"]=sys.argv[2]; json.dump(k,open(sys.argv[1],"w"),indent=2)' \
       "$out/urteil.json" "the branch $branch was offered before; its pull request decides"
     echo "freigabe-vorschlag: offen: $branch exists"
     exit 0 ;;
  2) ;;
  *) halt halt-fehler "git ls-remote origin failed (exit $rc)" ;;
esac

# The released state before, from Git objects, for the report.
mkdir -p "$work/alt" && git archive HEAD "$folder" | tar -x -C "$work/alt" || halt halt-fehler "the released state could not be read from HEAD"
alt="$work/alt/$folder"

"$fg" erzeugen -bsi "$bsi" -commit "$cand" -ref "$ref" > "$work/erzeugen.txt" 2>&1 || halt halt-erzeugen "freigabe erzeugen failed" "$work/erzeugen.txt"

# The new state as the form guard and the readers read it.
state="$work/state"
{ mkdir -p "$state/ns" && cp "$folder/control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json" "$state/catalog.json" &&
  cp "$folder"/documentation/namespaces/* "$state/ns/"; } || halt halt-fehler "the new state could not be prepared for the checks"

code=0
"$guard" check -catalog "$state/catalog.json" -namespaces "$state/ns" -accepted conformance/states/accepted-form.json > "$work/guard.txt" 2>&1 || code=$?
# The mapping file has an accepted form of its own, and its references must resolve in the new
# catalog (ADR 0007). Until the gate follows point 4 there, a change of the file still stops.
mapfile="$folder/control_layer/Mappings/IT-GS2023-zu-GSpp/ITGS-to-GS++-mapping_collection.json"
mapform=conformance/states/accepted-mapping-form.json
mapcode=0
[ "$code" -gt 1 ] || "$guard" check -mapping "$mapfile" -catalog "$state/catalog.json" -accepted "$mapform" > "$work/mapguard.txt" 2>&1 || mapcode=$?
[ "$mapcode" -le 1 ] || halt halt-fehler "the form guard failed on the mapping file (exit $mapcode)" "$work/mapguard.txt"
if [ "$mapcode" -eq 1 ]; then
  { echo "Mapping file:"; cat "$work/mapguard.txt"; } > "$work/reasons.txt"
fi
if [ "$code" -eq 1 ]; then
  { echo "Catalog and namespace files:"; cat "$work/guard.txt"; } >> "$work/reasons.txt"
fi
if [ -z "$accept" ] && [ "$code" -le 1 ] && { [ -n "$mapping" ] || [ "$mapcode" -eq 1 ]; }; then
  why="${mapping:-the mapping file did not change, but it no longer fits the catalog}"
  if [ "$mapcode" -eq 1 ]; then why="$why; the form guard stopped at the mapping file"; else why="$why; its form is the accepted one"; fi
  if [ "$code" -eq 1 ]; then
    why="$why; the form guard stopped at the catalog as well: the BSI changed the form of its data (ADR 0004)"
  else
    why="$why; the form guard is quiet about the catalog"
  fi
  halt halt-mapping "$why" "$work/reasons.txt"
fi
if [ "$mapcode" -eq 1 ]; then # accepted by hand
  hand="halt-mapping"
  { echo "Mapping file:"; cat "$work/mapguard.txt"; } >> "$out/gruende.txt"
  echo "$cand" >> conformance/states/expected-mapping-stops
fi
case $code in
  0) ;;
  1) [ -n "$accept" ] || halt halt-form "the form guard stopped: the BSI changed the form of its data; a person accepts it by hand (ADR 0004)" "$work/guard.txt"
     hand="${hand:+$hand }halt-form"
     { echo "Catalog and namespace files:"; cat "$work/guard.txt"; } >> "$out/gruende.txt"
     echo "$cand" >> conformance/states/expected-stops ;;
  *) halt halt-form "the form guard failed (exit $code)" "$work/guard.txt" ;;
esac
"$guard" accept -catalog "$state/catalog.json" -namespaces "$state/ns" -accepted conformance/states/accepted-form.json || halt halt-fehler "formguard accept failed"
"$guard" accept -mapping "$mapfile" -catalog "$state/catalog.json" -accepted "$mapform" || halt halt-fehler "formguard accept failed on the mapping file"

# Both readers, byte-identical, and the test vector of the new state.
"$reader" -catalog "$state/catalog.json" -namespaces "$state/ns" -out "$work/book1.jsonl" 2> "$work/reader1.txt" || halt halt-leser "the Go reader rejected the state" "$work/reader1.txt"
"$reader2" -catalog "$state/catalog.json" -namespaces "$state/ns" -out "$work/book2.jsonl" 2> "$work/reader2.txt" || halt halt-leser "the Python reader rejected the state" "$work/reader2.txt"
cmp -s "$work/book1.jsonl" "$work/book2.jsonl" || halt halt-leser "the two readers wrote different fact books"
fb1=$(grep -o 'fb1:[0-9a-f]*' "$work/reader1.txt")
sum=$(sha256sum "$work/book1.jsonl" 2>/dev/null || shasum -a 256 "$work/book1.jsonl")
echo "$cand $fb1 ${sum%% *}" >> conformance/states/factbook-vectors

day=$(git -C "$bsi" log -1 --format=%cs "$cand")
git add "$folder" conformance/states/accepted-form.json conformance/states/factbook-vectors conformance/states/expected-stops \
  "$mapform" conformance/states/expected-mapping-stops || halt halt-fehler "git add failed"
# The identity of the app grundschutz-docs-freigabe (user id from the GitHub API); the identity
# check of this repository allows bots with a GitHub noreply address. A halt accepted by hand is
# committed by the person who accepted it, with their own Git identity.
note=""
if [ -z "$hand" ]; then
  set -- -c user.name="grundschutz-docs-freigabe[bot]" -c user.email="371425278+grundschutz-docs-freigabe[bot]@users.noreply.github.com"
else
  set --
  note=" Accepted by hand: $hand."
fi
git "$@" commit -q -m "chore(freigabe): release the BSI state of $day" \
  -m "BSI commit $cand, prepared by scripts/freigabe-vorschlag.sh.$note" -m "Refs: ADR-0005" ||
  halt halt-fehler "the local commit failed"

# Everything the pull request's checks will run, before anybody sees it.
"$fg" pruefen > "$work/pruefen.txt" 2>&1 || halt halt-pruefen "freigabe pruefen found problems" "$work/pruefen.txt"
PYTHON="${PYTHON:-python3.15}" sh scripts/replay-states.sh --freigabe "$guard" "$reader" "$reader2" > "$work/replay.txt" 2>&1 || halt halt-nachlauf "the replay of the released states failed" "$work/replay.txt"
"${PYTHON:-python3.15}" scripts/differential.py "$state" "$work/differential" "$reader" "$reader2" > "$work/diff.txt" 2>&1 || halt halt-leser "the differential test of both readers failed" "$work/diff.txt"
mcode=0
"${PYTHON:-python3.15}" scripts/mutations.py "$state" "$work/mutations" conformance/states/accepted-form.json "$guard" \
  conformance/mutations/known-failures.tsv conformance/mutations/expected-outcomes.tsv conformance/mutations/attacks.py \
  "$reader" "$reader2" > "$work/mutations.txt" 2>&1 || mcode=$?
if [ "$mcode" -ne 0 ]; then
  [ -n "$hand" ] || halt halt-pruefstand "the mutations harness did not keep its expected outcomes (exit $mcode); a person reviews them" "$work/mutations.txt"
  cp "$work/mutations.txt" "$out/mutations.txt" || halt halt-fehler "the report of the mutations harness could not be kept"
  # Missing when a mutation raised: then attacks.py needs a change first.
  [ ! -f "$work/mutations/outcomes.tsv" ] || cp "$work/mutations/outcomes.tsv" "$out/outcomes.tsv"
fi
# The attacks on the mapping file run at every release: some of them move the catalog below it.
mmcode=0
cp "$mapfile" "$state/mapping.json" || halt halt-fehler "the mapping file could not be prepared for the mutations harness"
"${PYTHON:-python3.15}" scripts/mutations.py --mapping "$state" "$work/mapping-mutations" "$mapform" "$guard" \
  conformance/mutations/known-mapping-failures.tsv conformance/mutations/expected-mapping-outcomes.tsv \
  conformance/mutations/attacks_mapping.py > "$work/mapping-mutations.txt" 2>&1 || mmcode=$?
if [ "$mmcode" -ne 0 ]; then
  [ -n "$hand" ] || halt halt-pruefstand "the attacks on the mapping file did not keep their expected outcomes (exit $mmcode); a person reviews them" "$work/mapping-mutations.txt"
  cp "$work/mapping-mutations.txt" "$out/mapping-mutations.txt" || halt halt-fehler "the report of the mutations harness could not be kept"
  [ ! -f "$work/mapping-mutations/outcomes.tsv" ] || cp "$work/mapping-mutations/outcomes.tsv" "$out/mapping-outcomes.tsv"
fi

"$fg" bericht ${hand:+-halt "$hand"} -alt "$alt" -neu "$folder" -body "$out/body.md" -kommentar "$out/kommentar.md" > "$work/bericht.txt" 2>&1 ||
  halt halt-fehler "freigabe bericht failed" "$work/bericht.txt"
git bundle create -q "$out/freigabe.bundle" "$start..HEAD" || halt halt-fehler "git bundle create failed"
echo "$start" > "$out/basis"
python3 -c 'import json,sys; k=json.load(open(sys.argv[1])); k["grund"]=sys.argv[2]; json.dump(k,open(sys.argv[1],"w"),indent=2)' \
  "$out/urteil.json" "all checks passed; a pull request releases $cand" || halt halt-fehler "the verdict could not be written"
if [ -n "$hand" ]; then
  python3 -c 'import json,sys; k=json.load(open(sys.argv[1])); k["urteil"]="freigabe"; k["grund"]=sys.argv[2]; json.dump(k,open(sys.argv[1],"w"),indent=2)' \
    "$out/urteil.json" "accepted by hand: $hand; the pull request is opened by hand (docs/releasing-by-hand.md)"
  echo "freigabe-vorschlag: accepted by hand ($hand). Read every reason before you push:"
  cat "$out/gruende.txt"
  [ "$mcode" -eq 0 ] || echo "freigabe-vorschlag: the mutations harness did not keep its expected outcomes (exit $mcode): review $out/mutations.txt"
  [ "$mmcode" -eq 0 ] || echo "freigabe-vorschlag: the attacks on the mapping file did not keep their expected outcomes (exit $mmcode): review $out/mapping-mutations.txt"
fi
git reset -q --hard "$start"
echo "freigabe-vorschlag: freigabe: patch, body and comment in $out"
