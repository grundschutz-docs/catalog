#!/bin/sh
# Replays every BSI state through the form guard and checks two things:
#   1. it stops at exactly the commits in conformance/states/expected-stops,
#   2. the union of all states equals conformance/states/accepted-form.json.
#
# The states are the commits that changed an input: the catalogue file or a
# file in the namespace directory (a catalogue commit can come before the
# namespace files that fit it, as on 2026-12-18). They are taken from git log
# of a BSI clone up to the commit in conformance/bsi-head, never typed by hand.
#
# With a third argument, the fact book reader also reads every state; a state
# it rejects is a failure, because all of them were accepted by a person.
#
# Usage: replay-states.sh <BSI clone> <formguard binary> [<factbook binary>]
# Exit codes: 0 as expected, 1 mismatch, 2 usage or setup error.

set -u
set -f # no globbing: file names from git are taken literally
bsi="${1:-}"
guard="${2:-}"
reader="${3:-}"
if [ -z "$bsi" ] || [ -z "$guard" ] || [ ! -d "$bsi/.git" ] || [ ! -x "$guard" ] || { [ -n "$reader" ] && [ ! -x "$reader" ]; }; then
  echo "usage: replay-states.sh <BSI clone> <formguard binary> [<factbook binary>]" >&2
  exit 2
fi
case "$guard" in /*) ;; *) guard="$PWD/$guard" ;; esac
case "$reader" in /*|'') ;; *) reader="$PWD/$reader" ;; esac

top=$(cd "$(dirname "$0")/.." && pwd) || exit 2
head=$(cat "$top/conformance/bsi-head") || exit 2
catalog='control_layer/Grundschutz++/Grundschutz++-resolved_catalog.json'
namespaces='documentation/namespaces'

# A shallow clone would silently drop older states.
if [ "$(git -C "$bsi" rev-parse --is-shallow-repository)" = true ]; then
  echo "replay: $bsi is a shallow clone, older states would be missing" >&2
  exit 2
fi
git -C "$bsi" cat-file -e "$head^{commit}" 2>/dev/null || { echo "replay: $head not in $bsi" >&2; exit 2; }

work=$(mktemp -d) || exit 2
trap 'rm -rf "$work"' EXIT
accepted="$work/accepted.json"
: > "$work/stops"

# --full-history: no state may be dropped by history simplification at merges.
states=$(git -C "$bsi" log --full-history --no-merges --format=%H --reverse "$head" -- "$catalog" "$namespaces")
[ -n "$states" ] || { echo "replay: no states found" >&2; exit 2; }
count=0
for c in $states; do
  count=$((count + 1))
  dir="$work/$c"
  mkdir -p "$dir/ns" || exit 2
  git -C "$bsi" show "$c:$catalog" > "$dir/cat.json" || exit 2
  # Every file of the namespace directory, not only CSV: the guard lists them all.
  git -C "$bsi" ls-tree --name-only "$c" "$namespaces/" > "$dir/files" || exit 2
  while IFS= read -r f; do
    git -C "$bsi" show "$c:$f" > "$dir/ns/$(basename "$f")" || exit 2
  done < "$dir/files"
  if [ -f "$accepted" ]; then
    "$guard" check -catalog "$dir/cat.json" -namespaces "$dir/ns" -accepted "$accepted" > "$dir/report"
    code=$?
    case $code in
      0) echo "$c quiet" ;;
      1) echo "$c STOP"; echo "$c" >> "$work/stops"; sed "s/^/    /" "$dir/report" | head -40 ;;
      *) echo "replay: formguard failed on $c" >&2; exit 2 ;;
    esac
  else
    echo "$c first state"
  fi
  "$guard" accept -catalog "$dir/cat.json" -namespaces "$dir/ns" -accepted "$accepted" || exit 2
  if [ -n "$reader" ]; then
    if "$reader" -catalog "$dir/cat.json" -namespaces "$dir/ns" -out "$dir/faktenbuch.jsonl" 2> "$dir/reader"; then
      echo "    fact book: $(grep -o 'fb1:[0-9a-f]*' "$dir/reader")"
    else
      echo "replay: the fact book reader rejected $c:" >&2
      sed 's/^/    /' "$dir/reader" | head -10 >&2
      reader_failed=1
    fi
  fi
done

status=0
if [ "${reader_failed:-0}" -eq 1 ]; then
  status=1
fi
if ! diff -u "$top/conformance/states/expected-stops" "$work/stops"; then
  echo "replay: the guard stopped at other commits than expected (above)" >&2
  status=1
fi
if ! diff -u "$top/conformance/states/accepted-form.json" "$accepted" > "$work/form.diff"; then
  head -40 "$work/form.diff"
  echo "replay: the union of all states differs from conformance/states/accepted-form.json" >&2
  status=1
fi
[ "$status" -eq 0 ] && echo "replay: $count states, stops and accepted shape as expected${reader:+, every state read into a fact book}"
exit "$status"
