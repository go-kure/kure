#!/bin/bash
# check-coverage.sh [PROFILE] - the coverage gate of CI's `Coverage Check` job and
# of `mise run verify`. The thresholds live here and nowhere else.
#
# Fails when total coverage is below THRESHOLD, or when any package outside
# examples/ is below PKG_THRESHOLD from the statements in the profile. PROFILE
# (default coverage/coverage.out) is a `go test -coverprofile` file; run this from
# the module root. With GITHUB_OUTPUT set it also writes `coverage` and
# `threshold` there, for the PR comment.
#
# Self-test: scripts/check-coverage-test.sh.
set -euo pipefail

THRESHOLD=90
PKG_THRESHOLD=90
PROFILE="${1:-coverage/coverage.out}"

if [ ! -f "$PROFILE" ]; then
    echo "::error::Coverage artifact not available"
    exit 1
fi
if ! COVERAGE_REPORT=$(go tool cover -func="$PROFILE"); then
    echo "::error::Coverage profile is invalid"
    exit 1
fi
COVERAGE=$(printf '%s\n' "$COVERAGE_REPORT" | awk 'END { gsub(/%/, "", $3); print $3 }')
if ! [[ "$COVERAGE" =~ ^[0-9]+([.][0-9]+)?$ ]]; then
    echo "::error::Could not parse total coverage from coverage profile"
    exit 1
fi
if [ -n "${GITHUB_OUTPUT:-}" ]; then
    {
        echo "coverage=$COVERAGE"
        echo "threshold=${THRESHOLD}%"
    } >> "$GITHUB_OUTPUT"
fi
echo "Current coverage: ${COVERAGE}%"
echo "Required threshold: ${THRESHOLD}%"

if [ "${COVERAGE%.*}" -lt "$THRESHOLD" ]; then
    echo "::error::Test coverage ${COVERAGE}% is below required threshold of ${THRESHOLD}%"
    exit 1
fi
echo "::notice::Test coverage ${COVERAGE}% meets required threshold"

# Per-package coverage check — fail if any non-examples package is below PKG_THRESHOLD
echo ""
echo "Checking per-package coverage (threshold: ${PKG_THRESHOLD}%)..."
#
# A block can be listed more than once: CI joins one profile per part of a split
# test job. It counts once, and is covered if any part covered it, as in the total.
PKG_COVERAGE=$(awk '
NR == 1 { next }
{
    stmts[$1] = $2
    if ($3 > 0) hit[$1] = 1
}
END {
    for (block in stmts) {
        split(block, a, ":")
        file = a[1]
        n = split(file, parts, "/")
        pkg = ""
        for (i = 1; i < n; i++) {
            if (i > 1) pkg = pkg "/"
            pkg = pkg parts[i]
        }
        total_stmts[pkg] += stmts[block]
        if (block in hit) covered_stmts[pkg] += stmts[block]
    }
    for (pkg in total_stmts) {
        if (total_stmts[pkg] > 0) {
            pct = int(covered_stmts[pkg] / total_stmts[pkg] * 100)
            print pkg " " pct
        }
    }
}
' "$PROFILE" | sort)

FAILED=0
while read -r pkg pct; do
    case "$pkg" in
        */examples/*) continue ;;
    esac
    if [ "$pct" -lt "$PKG_THRESHOLD" ]; then
        echo "::error::Package ${pkg} coverage ${pct}% is below per-package threshold of ${PKG_THRESHOLD}%"
        FAILED=1
    else
        echo "  ${pkg}: ${pct}%"
    fi
done <<< "$PKG_COVERAGE"

if [ "$FAILED" -eq 1 ]; then
    echo "::error::One or more packages are below the per-package coverage threshold of ${PKG_THRESHOLD}%"
    exit 1
fi
echo "All packages meet the per-package coverage threshold."
