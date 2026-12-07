#!/bin/bash
# Row 147 (go-kure/kure#1431): a '|' in a note is a column break in Markdown
# unless escaped, so generate must write it as '\|' or the rendered row loses
# everything after it.
set -uo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"

new_fixture
yq_set '.infrastructure.range-dep.notes' 'rule a || b: text after the pipes'
run_generate
assert_rc 0

row=$(grep '^| range-dep |' "$FIXTURE/docs/compatibility.md")
if [[ "$row" != *'| rule a \|\| b: text after the pipes |' ]]; then
    echo "FAIL: note cell is not escaped: $row" >&2
    exit 1
fi

run_check
assert_rc 0
assert_out_contains 'compatibility.md is up to date'
