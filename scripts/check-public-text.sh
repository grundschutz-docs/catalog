#!/bin/sh
# Checks public text against a list of terms that must not appear in this repository.
#
# The list itself is not part of the repository: a public list would publish exactly
# what it is meant to keep out. CI reads it from a secret, locally it lives outside
# the clone.
#
# Usage: check-public-text.sh <pattern file> [extra text file ...]
#   <pattern file>  one Perl-compatible regular expression per line, matched case-insensitively.
#                   PCRE (-P) on purpose: with -E, Apple's git uses BSD regex, which has no \b
#                   and would report every file as clean.
#   extra files     further text to check, for example a pull request title and body
#
# Checks every tracked file, every untracked file that is not ignored (git grep
# --untracked: a new file is checked before git add, not only after), and the
# extra files. Prints only file names and
# line numbers, never the matching text, so the log does not repeat the terms.
# Exit codes: 0 clean, 1 match found, 2 usage error.

patterns="$1"
if [ -z "$patterns" ] || [ ! -s "$patterns" ]; then
  echo "check-public-text: pattern file missing or empty" >&2
  exit 2
fi
shift
# Absolute path: the loop below changes directory.
case "$patterns" in /*) ;; *) patterns="$PWD/$patterns" ;; esac

top=$(git rev-parse --show-toplevel 2>/dev/null) || { echo "check-public-text: run inside the clone" >&2; exit 2; }
cd "$top" || exit 2
out=$(mktemp) || exit 2
trap 'rm -f "$out"' EXIT

# Tracked and untracked, not ignored files. -I skips binary files, -h would drop the
# names, so it is not used. conformance/states/freigabe/ is left out: it holds the BSI's
# own files, unchanged and checked by blob ID against the BSI (ADR 0005), so no text of
# this project can be in it, and the BSI's wording would otherwise stop every release.
git grep --untracked -nIiP -f "$patterns" -- . ':(exclude)conformance/states/freigabe/**' > "$out"
[ $? -le 1 ] || { echo "check-public-text: git grep failed" >&2; exit 2; }

# Extra files may lie outside the clone (CI writes them to $RUNNER_TEMP), so each is
# searched from its own directory. Any error stops the check: it must never pass silently.
for extra in "$@"; do
  [ -f "$extra" ] || { echo "check-public-text: $extra is not a file" >&2; exit 2; }
  name=$(basename "$extra")
  hits=$(cd "$(dirname "$extra")" && git grep --no-index -nIiP -f "$patterns" -- "$name")
  [ $? -le 1 ] || { echo "check-public-text: git grep failed on $name" >&2; exit 2; }
  [ -z "$hits" ] || printf '%s\n' "$hits" >> "$out"
done

if [ -s "$out" ]; then
  cut -d: -f1,2 "$out"
  echo "check-public-text: terms from the private list found at the lines above" >&2
  exit 1
fi
echo "check-public-text: clean"
