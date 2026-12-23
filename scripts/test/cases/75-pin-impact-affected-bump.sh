#!/bin/bash
# Row 75 (go-kure/kure#731): a bump that changes a consumed script fails without the ack.
set -uo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../pin-impact-lib.sh"

pi_fixture check-a
pi_compare ahead "scripts/check-a.sh"
export GITHUB_RUN_ID=4242
pi_run
pi_expect 1 "FAIL — add the 'pin-impact-ack' label"
# The label starts no run of its own (go-kure/kure#1504), so the failure names
# the step that evaluates the gate again.
pi_expect 1 "gh run rerun 4242 --failed"

# A fork PR's label is never honoured, so the failure offers no override there.
export IS_FORK=true
pi_run
pi_expect 1 "FAIL — this is a fork PR"
if [[ "$PI_OUT" == *"gh run rerun"* || "$PI_OUT" == *"add the 'pin-impact-ack' label"* ]]; then
  printf 'a fork failure offers the override:\n%s\n' "$PI_OUT" >&2
  exit 1
fi
