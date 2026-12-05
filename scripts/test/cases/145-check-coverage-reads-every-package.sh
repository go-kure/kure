#!/bin/bash
# `make check-coverage` must judge every package, whatever an earlier run left in
# coverage/coverage.out. A throwaway module gets this repository's Makefile and
# check scripts: package a is tested, package b is not, and the total stays above
# the threshold. A `make test` narrowed to a leaves nothing check-coverage may
# pass on.
set -uo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
FIXTURE=$(mktemp -d) || exit 1
trap 'rm -rf "$FIXTURE"' EXIT

mkdir -p "$FIXTURE/scripts" "$FIXTURE/a" "$FIXTURE/b"
cp "$REPO/Makefile" "$FIXTURE/"
cp "$REPO/scripts/check-coverage.sh" "$REPO/scripts/check-coverage-test.sh" "$FIXTURE/scripts/"
printf 'module example.com/narrow\n\ngo 1.22\n' > "$FIXTURE/go.mod"
{
    printf 'package a\n\nfunc F(n int) int {\n'
    for _ in {1..30}; do printf '\tn++\n'; done
    printf '\treturn n\n}\n'
} > "$FIXTURE/a/a.go"
printf 'package a\n\nimport "testing"\n\nfunc TestF(t *testing.T) { F(0) }\n' > "$FIXTURE/a/a_test.go"
printf 'package b\n\nfunc F(n int) int {\n\treturn n\n}\n' > "$FIXTURE/b/b.go"
printf 'package b\n\nimport "testing"\n\nfunc TestNothing(t *testing.T) {}\n' > "$FIXTURE/b/b_test.go"

# The caller's own make options and step-output file must not reach the fixture.
unset MAKEFLAGS MFLAGS MAKELEVEL GITHUB_OUTPUT
export GOWORK=off

if ! out=$(make --no-print-directory -C "$FIXTURE" test TEST_PACKAGES=./a/ 2>&1); then
    echo "FAIL: the narrowed make test did not pass"
    echo "$out"
    exit 1
fi

rc=0
out=$(make --no-print-directory -C "$FIXTURE" check-coverage 2>&1) || rc=$?
needle="Package example.com/narrow/b coverage 0% is below per-package threshold"
if [ "$rc" -eq 0 ] || [[ "$out" != *"$needle"* ]]; then
    echo "FAIL: check-coverage after a narrowed test: rc=$rc, want a failure naming package b"
    echo "$out"
    exit 1
fi
