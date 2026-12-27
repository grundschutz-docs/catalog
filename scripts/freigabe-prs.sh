#!/bin/sh
# Looks after the release pull requests of the gate (ADR 0005): the job "melden" of
# .github/workflows/freigabe.yml runs it. It opens and closes issues and writes comments; it never
# merges, closes or changes a pull request or a branch. That is up to a person.
#
#   freigabe-prs.sh nichts               the newest state is released: the issues below are over
#   freigabe-prs.sh offen <branch>       the newest state was offered before on this branch
#   freigabe-prs.sh neu <branch> <url>   its pull request was just opened: older ones point to it
#
# Issues, each open at most once:
#   Freigabe wartet                          a release pull request is open for more than 7 days
#   Freigabe: Zweig ohne offenen Pull Request   it was closed or never opened
#   Freigabe: Pull Request mit Konflikt      main moved on, usually because an older one was merged
#
# Needs gh with GH_TOKEN (issues: write, pull-requests: read) and GH_REPO.

set -eu
mode="${1:-}"; branch="${2:-}"; url="${3:-}"
case "$mode" in
  nichts) ;;
  offen) [ -n "$branch" ] || mode="" ;;
  neu) { [ -n "$branch" ] && [ -n "$url" ]; } || mode="" ;;
  *) mode="" ;;
esac
[ -n "$mode" ] || { echo "usage: freigabe-prs.sh nichts | offen <branch> | neu <branch> <url>" >&2; exit 2; }

WAITS="Freigabe wartet"
NO_PR="Freigabe: Zweig ohne offenen Pull Request"
CONFLICT="Freigabe: Pull Request mit Konflikt"

find_issue() { gh issue list --state open --search "\"$1\" in:title" --json number --jq '.[0].number // empty'; }
open_issue() { # open_issue <title> <body>
  n=$(find_issue "$1")
  [ -n "$n" ] || gh issue create --title "$1" --body "$2"
}
close_issue() { # close_issue <title> <comment>
  n=$(find_issue "$1")
  [ -z "$n" ] || gh issue close "$n" --comment "$2"
}

if [ "$mode" = nichts ]; then
  for t in "$WAITS" "$NO_PR" "$CONFLICT"; do close_issue "$t" "The newest BSI state is released."; done
  exit 0
fi

# The oldest open release pull request decides whether one has waited too long, not the newest.
late=$(gh pr list --state open --limit 1000 --json headRefName,createdAt \
  --jq '[.[] | select(.headRefName | startswith("freigabe/")) | select(now - (.createdAt | fromdate) > 7 * 86400)] | length')
[ "$late" = 0 ] || open_issue "$WAITS" "A release pull request has waited more than 7 days. Until one is merged, the website and rag stay on the state released before."

if [ "$mode" = neu ]; then
  # The REST endpoint for issues: the token may write issues, not pull requests.
  for n in $(gh pr list --state open --limit 1000 --json number,headRefName \
    --jq '.[] | select(.headRefName | startswith("freigabe/")) | select(.headRefName != "'"$branch"'") | .number'); do
    gh api "repos/$GH_REPO/issues/$n/comments" --silent \
      -f body="A newer BSI state is offered in $url. Merge that one and close this one: if this one is merged first, the newer one has a conflict and must be prepared again."
  done
  exit 0
fi

# "offen": the branch exists. Without an open pull request it was closed or never opened: a person
# decides, the gate does not retry.
state=$(gh pr list --head "$branch" --state open --json mergeable --jq '.[0].mergeable // empty')
if [ -z "$state" ]; then
  open_issue "$NO_PR" "The branch $branch exists, but no open pull request releases it. Open one by hand or delete the branch; the gate does not retry on its own."
  exit 0
fi
close_issue "$NO_PR" "The branch $branch has an open pull request again."
case "$state" in
  CONFLICTING) open_issue "$CONFLICT" "The pull request of the branch $branch cannot be merged: main has moved on since it was prepared, usually because an older release was merged. Close it and delete the branch; the next run prepares the state again. A release made by hand is prepared again by hand (docs/releasing-by-hand.md)." ;;
  MERGEABLE) close_issue "$CONFLICT" "The pull request of the branch $branch can be merged." ;;
  *) ;; # GitHub has not worked it out yet: the next run asks again
esac
