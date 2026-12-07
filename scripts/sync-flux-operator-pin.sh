#!/usr/bin/env bash
# sync-flux-operator-pin.sh — re-vendor the flux-operator install bundle so it
# matches the flux-operator version pinned in go.mod.
#
# pkg/stack/fluxcd embeds the upstream install manifest
# (flux_operator_install.yaml) and names its release in FluxOperatorVersion,
# so the FluxInstance type kure compiles against and the operator it installs
# stay in lockstep. Renovate bumps go.mod but knows nothing about the vendored
# bundle, so before this script every flux-operator bump arrived with the
# bundle and constant still on the old release — a P1 review finding on the
# bump PR each time. This is the mechanical half of that fix; the
# `supported_range` widen stays manual on purpose (it records a compatibility
# assessment, see docs/dependency-updates.md).
#
# Steps:
#   1. Read the flux-operator module path from versions.yaml
#      (`infrastructure.flux-operator.go_module`) and its version from go.mod.
#   2. Download that release's `install.yaml` asset (bounded timeouts) and
#      sanity-check it. Nothing is written until the download validates and
#      every line to be rewritten has been found, so a failed run leaves the
#      tree untouched.
#   3. Replace pkg/stack/fluxcd/flux_operator_install.yaml with it.
#   4. Rewrite the FluxOperatorVersion constant in
#      pkg/stack/fluxcd/flux_operator_version.go. That file is marked generated
#      and the line ends in "// doc-gate:trivial", so a bump does not ask for a
#      hand-written doc change.
#   5. Rewrite the "currently **vX.Y.Z**" mention in
#      pkg/stack/fluxcd/docs/bootstrap-generation.md.
#   6. When the bundle changed, regenerate the stored bootstrap outputs under
#      pkg/stack/fluxcd/testdata/bootstrap-output with the tests' -update flag.
#      They summarise the bundle as one line, `=== install bundle: N objects,
#      sha256 ... ===`, so a re-vendor changes that line in each
#      flux-operator-*.txt file. The result is kept only when that line, with
#      N unchanged, is all that changed. Anything wider means the rendered
#      bootstrap changed, which a person has to read: the stored files are
#      put back and the script fails, so the bot's PR stays red on `test`.
#
# Each rewrite target must be found exactly once, checked up front — silently
# rewriting nothing is how a lockstep pin drifts.
#
# Idempotent: a re-run at the same go.mod version rewrites nothing. When the
# constant and bootstrap page already name the go.mod version the script exits before
# the download, so the many Renovate bumps unrelated to flux-operator (this runs
# after every gomod/mise bump) never touch the network.
#
# Invoked as a Renovate postUpgradeTasks command (renovate.json) alongside the
# other sync scripts; safe to run by hand too. Every path written here must
# also be listed in that rule's fileFilters — Renovate drops an unlisted path
# from its commit silently.
#
# Usage: ./scripts/sync-flux-operator-pin.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# Overridable so scripts/test/ can run against a fixture tree.
REPO_ROOT="${SYNC_FLUX_OPERATOR_PIN_REPO_ROOT:-$(cd "$SCRIPT_DIR/.." && pwd)}"
VERSIONS_FILE="$REPO_ROOT/versions.yaml"
GO_MOD="$REPO_ROOT/go.mod"

DEP="flux-operator"
BUNDLE_DIR="$REPO_ROOT/pkg/stack/fluxcd"
BUNDLE_FILE="$BUNDLE_DIR/flux_operator_install.yaml"
CONST_FILE="$BUNDLE_DIR/flux_operator_version.go"
README_FILE="$BUNDLE_DIR/docs/bootstrap-generation.md"
GOLDEN_DIR="$BUNDLE_DIR/testdata/bootstrap-output"
# The tests that write the files in GOLDEN_DIR (compareWithStored with -update).
# The names build the -run regexp, so step 6 can check that each one ran and
# passed: a regexp that matches no test, or a test that skips, makes go exit 0
# and write nothing.
GOLDEN_TEST_NAMES=(
    TestBootstrap_OutputUnchanged
    TestBootstrapSourceAccess_StoredOutput
    TestBootstrapSourceSemVer_StoredOutput
    TestBootstrapSourceVerify_StoredOutput
)
GOLDEN_TESTS="^($(IFS='|'; echo "${GOLDEN_TEST_NAMES[*]}"))\$"

# Required for the script to do its job, so a fail-fast bound rather than a
# best-effort one — but it must be bounded: a stalled connection with no
# deadline would block this Renovate postUpgradeTasks command indefinitely.
CURL_TIMEOUT_ARGS=(--connect-timeout 10 --max-time 60)

for f in "$VERSIONS_FILE" "$GO_MOD" "$BUNDLE_FILE" "$CONST_FILE" "$README_FILE"; do
    if [[ ! -f "$f" ]]; then
        echo "sync-flux-operator-pin: expected file not found: $f" >&2
        exit 1
    fi
done
if ! compgen -G "$GOLDEN_DIR/flux-operator-*.txt" >/dev/null; then
    echo "sync-flux-operator-pin: no stored bootstrap output found: $GOLDEN_DIR/flux-operator-*.txt" >&2
    exit 1
fi

GO_MODULE="$(yq ".infrastructure.${DEP}.go_module // \"\"" "$VERSIONS_FILE")"
if [[ -z "$GO_MODULE" || "$GO_MODULE" == "null" ]]; then
    echo "sync-flux-operator-pin: versions.yaml has no 'go_module' set for '$DEP'" >&2
    exit 1
fi
# The release asset lives under the GitHub repo, which for this module is its
# path minus the host. Derived rather than declared a second time, so it cannot
# drift from versions.yaml; a module hosted elsewhere fails here, not later as
# a confusing 404.
if [[ "$GO_MODULE" != github.com/* ]]; then
    echo "sync-flux-operator-pin: go_module '${GO_MODULE}' is not a github.com module path" >&2
    exit 1
fi
UPSTREAM_REPO="${GO_MODULE#github.com/}"

# Only `require` directives count: the single-line form and lines inside a
# `require ( ... )` block. A line naming the module inside an `exclude`,
# `replace` or `retract` block (or their single-line forms) is not the pin and
# must not be mistaken for it, so track whether we are inside a require block
# rather than matching the module on any line.
version="$(awk -v m="$GO_MODULE" '
    $1 == "require" && $2 == "(" { inreq = 1; next }
    inreq && $1 == ")"           { inreq = 0; next }
    $1 == "require"              { if ($2 == m) { print $3; exit } next }
    inreq && $1 == m             { print $2; exit }
' "$GO_MOD")"
if [[ -z "$version" ]]; then
    echo "sync-flux-operator-pin: go.mod does not require ${GO_MODULE}" >&2
    exit 1
fi
# A release asset exists only for a plain release tag. A pseudo-version or
# pre-release here means someone pinned an untagged commit; refuse rather than
# guess which release the bundle should match.
if ! [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "sync-flux-operator-pin: go.mod pins ${GO_MODULE} at '${version}', which is not a plain vX.Y.Z release tag" >&2
    exit 1
fi

# Preflight, before any download or write: each line this script rewrites must
# exist exactly once. A count other than one means the file's shape changed and
# a rewrite would be a guess -- and checking here, not per-rewrite, is what
# keeps a missing anchor from failing after the bundle was already replaced.
require_one() {
    local file="$1" pattern="$2" count
    count="$(grep -cE -- "$pattern" "$file" || true)"
    if [[ "$count" != "1" ]]; then
        echo "sync-flux-operator-pin: expected exactly one line matching /${pattern}/ in ${file#"$REPO_ROOT"/}, found ${count}" >&2
        exit 1
    fi
}
require_one "$CONST_FILE" '^const FluxOperatorVersion = "[^"]*"'
require_one "$README_FILE" "\`FluxOperatorVersion\`, currently \\*\\*v[^*]*\\*\\*"

# Renovate runs this after every gomod/mise bump, nearly all of which have
# nothing to do with flux-operator. When the constant and the bootstrap page already
# name the go.mod version the lockstep is intact, so skip the download: an
# unrelated bump must not depend on github.com being reachable. (Deliberately
# not a content check of the bundle -- a hand-edited bundle at the right
# version is not something a bot run should silently overwrite.)
current_const="$(sed -nE 's/^const FluxOperatorVersion = "([^"]*)".*/\1/p' "$CONST_FILE")"
# The backticks are literal markdown in the bootstrap page, not a command substitution.
# shellcheck disable=SC2016
current_readme="$(sed -nE 's/.*`FluxOperatorVersion`, currently \*\*(v[^*]*)\*\*.*/\1/p' "$README_FILE")"
if [[ "$current_const" == "$version" && "$current_readme" == "$version" ]]; then
    echo "sync-flux-operator-pin: constant and bootstrap page already ${version} -- no change"
    echo "sync-flux-operator-pin: done"
    exit 0
fi

url="https://github.com/${UPSTREAM_REPO}/releases/download/${version}/install.yaml"
echo "sync-flux-operator-pin: ${GO_MODULE} ${version} -- downloading ${url}"

tmp="$(mktemp)"
# regen_log receives the output of step 6's `go test -v`.
regen_log="$(mktemp)"
# golden_snap holds the stored bootstrap outputs as they were, so step 6 can
# put them back.
golden_snap="$(mktemp -d)"
golden_rel="${GOLDEN_DIR#"$REPO_ROOT"/}"

# restore_goldens -- put the stored outputs back exactly as they were, removing
# any file the update added.
restore_goldens() {
    rm -rf "$GOLDEN_DIR"
    cp -Rp "$golden_snap/stored" "$GOLDEN_DIR"
    goldens_unvalidated=false
}

# regen_pid is the process group running step 6's `go test -update` while it
# runs. stop_regen ends that whole group -- go and the test binary it started
# -- and waits until none of it is left, so nothing writes a stored output
# after it has been restored.
regen_pid=""
stop_regen() {
    local i
    [[ -n "$regen_pid" ]] || return 0
    kill -TERM -- "-$regen_pid" 2>/dev/null || true
    for ((i = 0; i < 50; i++)); do
        kill -0 -- "-$regen_pid" 2>/dev/null || break
        sleep 0.1
    done
    kill -KILL -- "-$regen_pid" 2>/dev/null || true
    wait "$regen_pid" 2>/dev/null || true
    regen_pid=""
}

# goldens_unvalidated is true from the moment step 6 may write the stored
# outputs until they are validated or restored, so any other way out -- an
# unexpected error, or a SIGTERM while `go test` runs (bash runs the EXIT trap
# on it too) -- stops the regeneration and puts them back before the snapshot
# is deleted. The .new files are stage()'s scratch copies; a
# failure while staging must not leave one behind in the source tree.
goldens_unvalidated=false
cleanup() {
    stop_regen
    if [[ "$goldens_unvalidated" == true ]]; then
        restore_goldens || echo "sync-flux-operator-pin: could not restore ${golden_rel}" >&2
    fi
    rm -f "$tmp" "$regen_log" "$BUNDLE_FILE.new" "$CONST_FILE.new" "$README_FILE.new"
    rm -rf "$golden_snap"
}
trap cleanup EXIT

if ! curl -fsSL "${CURL_TIMEOUT_ARGS[@]}" -o "$tmp" "$url"; then
    echo "sync-flux-operator-pin: could not download ${url}" >&2
    exit 1
fi
if [[ ! -s "$tmp" ]]; then
    echo "sync-flux-operator-pin: ${url} downloaded empty" >&2
    exit 1
fi
# Cheap shape check: an HTML error page or a truncated body must not replace
# the bundle. Deliberately not an inventory check: TestFluxOperatorInstallObjects
# owns the expected kinds and counts (and rejects unlisted kinds), so the bot's
# PR goes red there, visibly, if a release adds a resource.
for kind in CustomResourceDefinition Deployment; do
    if ! grep -q "^kind: ${kind}\$" "$tmp"; then
        echo "sync-flux-operator-pin: ${url} has no '${kind}' document -- not an install bundle" >&2
        exit 1
    fi
done

# Two phases, so a failure cannot leave the three artifacts disagreeing:
#   1. stage: build every changed file as FILE.new next to its target. Anything
#      that can realistically fail here (a full disk, an unwritable directory, a
#      sed error) fails before a single target has been touched, and the EXIT
#      trap removes the scratch copies.
#   2. swap: rename each staged file into place. A rename within one directory
#      needs no free space and no new permission, so this phase has nothing left
#      to run out of; only an interrupt between two renames could split them, and
#      re-running the script (idempotent) repairs that.
staged=()

# stage FILE [SED_EXPR] -- stage FILE's new content: the downloaded bundle when
# no SED_EXPR is given, otherwise FILE with SED_EXPR applied. Records FILE for
# the swap phase only when the content differs. The anchors were proven present
# exactly once by the preflight above.
stage() {
    local file="$1" expr="${2:-}"
    if [[ -n "$expr" ]]; then
        sed -E "$expr" "$file" > "$file.new"
    else
        cp "$tmp" "$file.new"
    fi
    if cmp -s "$file" "$file.new"; then
        rm -f "$file.new"
        echo "sync-flux-operator-pin: ${file#"$REPO_ROOT"/} already ${version} -- no change"
    else
        staged+=("$file")
    fi
}

stage "$BUNDLE_FILE"
stage "$CONST_FILE" \
    "s/^(const FluxOperatorVersion = )\"[^\"]*\"/\\1\"${version}\"/"
stage "$README_FILE" \
    "s/(\`FluxOperatorVersion\`, currently \\*\\*)v[^*]*(\\*\\*)/\\1${version}\\2/"

# ${staged[@]+...}: an empty array is an unbound variable under `set -u` on bash
# older than 4.4.
bundle_changed=false
for file in ${staged[@]+"${staged[@]}"}; do
    mv "$file.new" "$file"
    echo "sync-flux-operator-pin: ${file#"$REPO_ROOT"/} -> ${version}"
    if [[ "$file" == "$BUNDLE_FILE" ]]; then
        bundle_changed=true
    fi
done

if [[ "$bundle_changed" != true ]]; then
    echo "sync-flux-operator-pin: done"
    exit 0
fi

# Step 6. The bundle is already in place by now and stays there: on a failure
# below, the bot's commit carries the re-vendor with the stored outputs as they
# were, and `test` names the files that differ.
cp -Rp "$GOLDEN_DIR" "$golden_snap/stored"
goldens_unvalidated=true

echo "sync-flux-operator-pin: regenerating ${golden_rel}"
# -count=1: a cached pass would run nothing, so write nothing. Started in the
# background under job control (set -m) so it gets its own process group for
# stop_regen: killing go alone would leave the test binary it started writing.
set -m
# GOWORK=off: the bootstrap tests validate against the module graph go.mod
# pins, which a parent go.work could replace (DEVELOPMENT.md).
# -v: its output names each test that ran, which the check below needs.
(cd "$REPO_ROOT" && GOWORK=off exec go test ./pkg/stack/fluxcd/ -v -run "$GOLDEN_TESTS" -count=1 -update >"$regen_log" 2>&1) &
regen_pid=$!
set +m
regen_rc=0
wait "$regen_pid" || regen_rc=$?
# go has exited, but if it was killed (OOM, a signal of its own) the test
# binary may still be writing: end what is left of the group either way.
stop_regen
if [[ "$regen_rc" -ne 0 ]]; then
    cat "$regen_log" >&2
    restore_goldens
    echo "sync-flux-operator-pin: regenerating ${golden_rel} failed; stored outputs left as they were" >&2
    exit 1
fi
# go exits 0 for a -run regexp that matches no test, writing nothing, and for a
# test that skips itself. A test renamed, removed or skipped would then leave its
# stored outputs on the old bundle digest, and the script would report success:
# so every test must have run (its "=== RUN" line, which go also prints before a
# skip) and passed (its top-level "--- PASS:" line, which a skip does not print).
missing=()
for name in "${GOLDEN_TEST_NAMES[@]}"; do
    if ! grep -qxF -- "=== RUN   ${name}" "$regen_log" \
        || ! grep -qE -- "^--- PASS: ${name} \(" "$regen_log"; then
        missing+=("$name")
    fi
done
if [[ ${#missing[@]} -gt 0 ]]; then
    cat "$regen_log" >&2
    restore_goldens
    echo "sync-flux-operator-pin: these tests did not run and pass, so ${golden_rel} was not regenerated by them:" >&2
    printf '  %s\n' "${missing[@]}" >&2
    echo "sync-flux-operator-pin: stored outputs left as they were; a test was renamed, removed or skipped, so check the go output above and GOLDEN_TEST_NAMES in this script" >&2
    exit 1
fi
tail -n 1 "$regen_log"

# The one change a re-vendor may make: the summary line of a flux-operator-*.txt
# file, with the same object count. Each kind's count follows on its own line,
# so a bundle that gained or lost an object changes more than that line anyway.
header_re='^=== install bundle: ([0-9]+) objects, sha256 [0-9a-f]{64} ===$'
digest_only() {
    local old="$1" new="$2" old_header new_header old_count
    old_header="$(head -n 1 "$old")"
    new_header="$(head -n 1 "$new")"
    [[ "$old_header" =~ $header_re ]] || return 1
    old_count="${BASH_REMATCH[1]}"
    [[ "$new_header" =~ $header_re ]] || return 1
    [[ "${BASH_REMATCH[1]}" == "$old_count" ]] || return 1
    cmp -s <(tail -n +2 "$old") <(tail -n +2 "$new")
}

regenerated=()
wider=()
while IFS= read -r name; do
    old="$golden_snap/stored/$name"
    new="$GOLDEN_DIR/$name"
    if [[ -f "$old" && -f "$new" ]] && cmp -s "$old" "$new"; then
        continue
    fi
    if [[ "$name" == flux-operator-*.txt && -f "$old" && -f "$new" ]] && digest_only "$old" "$new"; then
        regenerated+=("$name")
    else
        wider+=("$name")
    fi
done < <({ ls -A "$golden_snap/stored"; ls -A "$GOLDEN_DIR"; } | sort -u)

if [[ ${#wider[@]} -gt 0 ]]; then
    echo "sync-flux-operator-pin: the re-vendor changed ${golden_rel} beyond the bundle digest line:" >&2
    for name in "${wider[@]}"; do
        echo "  ${name}" >&2
        diff -u --label "stored/$name" --label "regenerated/$name" \
            "$golden_snap/stored/$name" "$GOLDEN_DIR/$name" 2>&1 | head -n 40 >&2 || true
    done
    restore_goldens
    echo "sync-flux-operator-pin: stored outputs left as they were; the rendered bootstrap changed, so review it and regenerate by hand: GOWORK=off go test ./pkg/stack/fluxcd/ -update" >&2
    exit 1
fi
goldens_unvalidated=false

for name in ${regenerated[@]+"${regenerated[@]}"}; do
    echo "sync-flux-operator-pin: ${golden_rel}/${name} -> bundle digest of ${version}"
done
echo "sync-flux-operator-pin: done"
