#!/bin/sh
# Replays every BSI state through the form guard and checks two things:
#   1. it stops at exactly the commits in conformance/states/expected-stops,
#   2. the shape after accepting every state equals conformance/states/accepted-form.json
#      (the last state, and in "earlier" what the states before it had; ADR 0004).
#
# The states are the commits that changed an input: the catalog file or a
# file in the namespace directory (a catalog commit can come before the
# namespace files that fit it, as on 2026-12-18). They are taken from git log
# of a BSI clone up to the commit in conformance/bsi-head, never typed by hand.
#
# With a third argument, the fact book reader also reads every state; a state
# it rejects is a failure, because all of them were accepted by a person. Its
# fb1 and the SHA-256 of each fact book must match conformance/states/factbook-vectors.
# With a fourth argument, a second, independent reader reads every state as well,
# and both fact books must be byte-identical.
#
# With FACTBOOK_OUT set to an empty or new directory, every fact book of the first
# reader is kept there as <commit>.jsonl, and states.tsv lists "<commit> <date> <fb1>"
# in order; the release workflow builds the release from it (ADR 0003).
#
# Usage: replay-states.sh <BSI clone> <formguard binary> [<factbook reader> [<second reader>]]
# Exit codes: 0 as expected, 1 mismatch, 2 usage or setup error.

set -u
set -f # no globbing: file names from git are taken literally
bsi="${1:-}"
guard="${2:-}"
reader="${3:-}"
reader2="${4:-}"
if [ -z "$bsi" ] || [ -z "$guard" ] || [ ! -d "$bsi/.git" ] || [ ! -x "$guard" ] || { [ -n "$reader" ] && [ ! -x "$reader" ]; } || { [ -n "$reader2" ] && { [ -z "$reader" ] || [ ! -x "$reader2" ]; }; }; then
  echo "usage: replay-states.sh <BSI clone> <formguard binary> [<factbook reader> [<second reader>]]" >&2
  exit 2
fi
case "$guard" in /*) ;; *) guard="$PWD/$guard" ;; esac
case "$reader" in /*|'') ;; *) reader="$PWD/$reader" ;; esac
case "$reader2" in /*|'') ;; *) reader2="$PWD/$reader2" ;; esac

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

keep="${FACTBOOK_OUT:-}"
if [ -n "$keep" ]; then
  [ -n "$reader" ] || { echo "replay: FACTBOOK_OUT needs a fact book reader" >&2; exit 2; }
  mkdir -p "$keep" || exit 2
  [ -z "$(ls -A "$keep")" ] || { echo "replay: FACTBOOK_OUT $keep is not empty" >&2; exit 2; }
  case "$keep" in /*) ;; *) keep="$PWD/$keep" ;; esac
fi

work=$(mktemp -d) || exit 2
trap 'rm -rf "$work"' EXIT
accepted="$work/accepted.json"
: > "$work/stops"
: > "$work/vectors"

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
      fb1=$(grep -o 'fb1:[0-9a-f]*' "$dir/reader")
      sum=$(sha256sum "$dir/faktenbuch.jsonl" 2>/dev/null || shasum -a 256 "$dir/faktenbuch.jsonl")
      echo "$c $fb1 ${sum%% *}" >> "$work/vectors"
      if [ -n "$keep" ]; then
        cp "$dir/faktenbuch.jsonl" "$keep/$c.jsonl" || exit 2
        echo "$c $(git -C "$bsi" log -1 --format=%cs "$c") $fb1" >> "$keep/states.tsv"
      fi
      echo "    fact book: $fb1"
      if [ -n "$reader2" ]; then
        if "$reader2" -catalog "$dir/cat.json" -namespaces "$dir/ns" -out "$dir/faktenbuch2.jsonl" 2> "$dir/reader2" \
          && cmp -s "$dir/faktenbuch.jsonl" "$dir/faktenbuch2.jsonl"; then
          echo "    second reader: byte-identical"
        else
          echo "replay: the second reader differs from the first or rejected $c:" >&2
          sed 's/^/    /' "$dir/reader2" | head -5 >&2
          cmp "$dir/faktenbuch.jsonl" "$dir/faktenbuch2.jsonl" 2>&1 | head -1 >&2
          reader_failed=1
        fi
      fi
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
if [ -n "$reader" ] && ! diff -u "$top/conformance/states/factbook-vectors" "$work/vectors"; then
  echo "replay: fb1 or fact book checksums differ from conformance/states/factbook-vectors" >&2
  status=1
fi
if ! diff -u "$top/conformance/states/expected-stops" "$work/stops"; then
  echo "replay: the guard stopped at other commits than expected (above)" >&2
  status=1
fi
if ! diff -u "$top/conformance/states/accepted-form.json" "$accepted" > "$work/form.diff"; then
  head -40 "$work/form.diff"
  echo "replay: the accepted shape after all states differs from conformance/states/accepted-form.json" >&2
  status=1
fi
[ "$status" -eq 0 ] && echo "replay: $count states, stops and accepted shape as expected${reader:+, every state read into a fact book${reader2:+ by two readers, byte-identical}}"
exit "$status"
