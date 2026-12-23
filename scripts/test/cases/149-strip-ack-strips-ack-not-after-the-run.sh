#!/bin/bash
# Row 149 (go-kure/kure#1504): an ack applied before the run was created, or in
# the same second, is stripped. So is one the events do not show: another
# label's later event does not count.
set -uo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../strip-ack-lib.sh"

for applied in 2026-01-02T09:59:59Z 2026-01-02T10:00:00Z; do
    sa_fixture
    sa_run_created 2026-01-02T10:00:00Z
    sa_events 1 labeled pin-impact-ack "$applied" labeled other 2026-01-02T11:00:00Z
    sa_run
    sa_expect 0 stripped
done

sa_fixture
sa_run_created 2026-01-02T10:00:00Z
sa_events 1 labeled other 2026-01-02T11:00:00Z
sa_run
sa_expect 0 stripped
