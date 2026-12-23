#!/bin/bash
# Row 148 (go-kure/kure#1504): an ack applied after this run was created stays,
# so re-running the run's failed jobs honours it. The latest 'labeled' event of
# the ack decides, on whichever page it is.
set -uo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../strip-ack-lib.sh"

sa_fixture
sa_run_created 2026-01-02T10:00:00Z
sa_events 1 labeled pin-impact-ack 2026-01-02T09:00:00Z unlabeled pin-impact-ack 2026-01-02T09:30:00Z
sa_events 2 labeled pin-impact-ack 2026-01-02T10:00:01Z labeled other 2026-01-02T08:00:00Z
sa_run
sa_expect 0 kept
