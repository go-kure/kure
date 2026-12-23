#!/bin/bash
# scripts/strip-stale-ack.sh - remove the 'pin-impact-ack' label unless it was
# applied after this CI run was created.
#
# CI runs this on a push and on a reopen, so an ack given for an earlier head
# does not cover the new one. The run's creation time and the label's event time
# both come from GitHub and neither moves on a re-run, so re-running the failed
# jobs decides what the first attempt decided about the same label, and an ack
# added after the run started stays. Equal times strip, and so does a time that
# cannot be read.
#
# Environment: GH_TOKEN, REPO (owner/name), PR_NUMBER, GITHUB_RUN_ID.
# Needs actions: read and pull-requests: write.
# Exit status: non-zero when the label could not be removed.
set -uo pipefail

: "${REPO:?}" "${PR_NUMBER:?}" "${GITHUB_RUN_ID:?}"

label='pin-impact-ack'
stamp='^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$'

created=$(gh api "repos/$REPO/actions/runs/$GITHUB_RUN_ID" --jq .created_at) || created=""
applied=$(gh api --paginate "repos/$REPO/issues/$PR_NUMBER/events" \
    --jq ".[] | select(.event == \"labeled\" and .label.name == \"$label\") | .created_at") || applied=""
applied=$(printf '%s\n' "$applied" | sort | tail -n 1) || applied=""

if [[ "$created" =~ $stamp && "$applied" =~ $stamp && "$applied" > "$created" ]]; then
    echo "strip-stale-ack: keeping '$label': applied $applied, after this run was created ($created)."
    exit 0
fi

gh pr edit "$PR_NUMBER" --repo "$REPO" --remove-label "$label"
