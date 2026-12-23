#!/bin/bash
# scripts/test/strip-ack-lib.sh - hermetic harness for scripts/strip-stale-ack.sh.
# Sourced by the scripts/test/cases/*-strip-ack-*.sh files. Never executed directly.
#
# A `gh` stub on PATH serves the run and the pull request's issue events from
# JSON files and runs the script's own --jq filter over them, one file per page,
# as `gh api --paginate` does. A missing file is a failed read (exit 1). The stub
# records each `pr edit` in $SA_ROOT/edits.

set -uo pipefail

SA_SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/strip-stale-ack.sh"
SA_ROOT=""
SA_OUT=""
SA_RC=0

sa_fixture() {
    SA_ROOT=$(mktemp -d) || { echo "sa_fixture: mktemp -d failed" >&2; exit 1; }
    trap 'rm -rf "$SA_ROOT"' EXIT
    mkdir -p "$SA_ROOT/stub" "$SA_ROOT/events"
    : >"$SA_ROOT/edits"

    cat >"$SA_ROOT/stub/gh" <<'STUB'
#!/bin/bash
if [[ "$1 $2" == "pr edit" ]]; then
    printf '%s\n' "$*" >>"$SA_ROOT/edits"
    [[ ! -e "$SA_ROOT/edit-fails" ]] || exit 1
    exit 0
fi
[[ "$1" == "api" ]] || { echo "gh stub: unexpected: $*" >&2; exit 2; }
shift
url="" filter="" paginate=0
while [[ $# -gt 0 ]]; do
    case "$1" in
    --jq) filter="$2"; shift 2 ;;
    --paginate) paginate=1; shift ;;
    *) url="$1"; shift ;;
    esac
done
case "$url" in
repos/o/r/actions/runs/4242)
    [[ -f "$SA_ROOT/run.json" ]] || exit 1
    jq -r "$filter" "$SA_ROOT/run.json" ;;
repos/o/r/issues/7/events)
    pages=("$SA_ROOT"/events/*.json)
    [[ -f "${pages[0]}" ]] || exit 1
    [[ $paginate -eq 1 ]] || pages=("${pages[0]}")
    for page in "${pages[@]}"; do jq -r "$filter" "$page" || exit 1; done ;;
*) echo "gh stub: unexpected URL $url" >&2; exit 2 ;;
esac
STUB
    chmod +x "$SA_ROOT/stub/gh"
    export SA_ROOT
    export PATH="$SA_ROOT/stub:$PATH"
    export REPO=o/r PR_NUMBER=7 GITHUB_RUN_ID=4242
}

# sa_run_created <timestamp> -- the run's created_at.
sa_run_created() {
    printf '{"created_at": "%s"}\n' "$1" >"$SA_ROOT/run.json"
}

# sa_events <page> [<event> <label> <timestamp>]... -- one page of issue events.
sa_events() {
    local page="$1" sep="" out="["
    shift
    while [[ $# -ge 3 ]]; do
        out+="$sep{\"event\": \"$1\", \"label\": {\"name\": \"$2\"}, \"created_at\": \"$3\"}"
        sep=","
        shift 3
    done
    printf '%s]\n' "$out" >"$SA_ROOT/events/$page.json"
}

sa_run() {
    SA_OUT=$(bash "$SA_SRC" 2>&1)
    SA_RC=$?
}

# sa_expect <rc> <kept|stripped> -- the exit status, and whether the script
# asked for the label's removal.
sa_expect() {
    local edits want='pr edit 7 --repo o/r --remove-label pin-impact-ack'
    edits=$(cat "$SA_ROOT/edits")
    if [[ "$SA_RC" -ne "$1" ]]; then
        printf 'expected rc=%s, got rc=%s\n%s\n' "$1" "$SA_RC" "$SA_OUT" >&2
        exit 1
    fi
    if [[ "$2" == kept && -n "$edits" ]]; then
        printf 'expected the label kept, but the script ran: %s\n%s\n' "$edits" "$SA_OUT" >&2
        exit 1
    fi
    if [[ "$2" == stripped && "$edits" != "$want" ]]; then
        printf 'expected %q, got %q\n%s\n' "$want" "$edits" "$SA_OUT" >&2
        exit 1
    fi
}
