#!/bin/bash
# Row 50: widen accepts a --note containing '|'. The note is written to
# versions.yaml as typed, and generate escapes the pipe in the table cell
# (row 147), so widen needs no guard of its own.
set -uo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"

new_fixture
run_widen range-dep 2.1 --note 'has a | pipe'
assert_rc 0
got=$(yq '.infrastructure.range-dep.notes' "$FIXTURE/versions.yaml")
if [[ "$got" != *'has a | pipe'* ]]; then
    echo "note not written verbatim; notes are now: $got" >&2
    exit 1
fi
run_generate
assert_rc 0
if ! grep -qF 'has a \| pipe |' "$FIXTURE/docs/compatibility.md"; then
    echo "docs row does not carry the escaped pipe:" >&2
    grep -n 'range-dep' "$FIXTURE/docs/compatibility.md" >&2
    exit 1
fi
