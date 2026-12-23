#!/bin/bash
# Row 150 (go-kure/kure#1504): without both times the ack cannot be placed after
# the run, so it is stripped: a failed run read, a failed events read, and a run
# read that answers something other than a time.
set -uo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../strip-ack-lib.sh"

sa_fixture
sa_events 1 labeled pin-impact-ack 2026-01-02T10:00:01Z
sa_run
sa_expect 0 stripped

sa_fixture
sa_run_created 2026-01-02T10:00:00Z
sa_run
sa_expect 0 stripped

sa_fixture
echo '{}' >"$SA_ROOT/run.json"
sa_events 1 labeled pin-impact-ack 2026-01-02T10:00:01Z
sa_run
sa_expect 0 stripped
