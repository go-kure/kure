#!/bin/bash
# Row 151 (go-kure/kure#1504): a failed removal exits non-zero, which the
# workflow reads as STRIP_FAILED and ignores the label.
set -uo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../strip-ack-lib.sh"

sa_fixture
sa_run_created 2026-01-02T10:00:00Z
sa_events 1 labeled pin-impact-ack 2026-01-02T09:00:00Z
touch "$SA_ROOT/edit-fails"
sa_run
sa_expect 1 stripped
