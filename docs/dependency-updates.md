# Dependency Updates Guide

This guide covers the process for updating Kure's dependencies, including version tracking, risk assessment, and coordinated upgrades.

## Version Management Overview

Kure tracks dependency versions across the following files:

| File | Purpose |
|------|---------|
| `go.mod` | Go module dependencies — authoritative for the build version (the pin) |
| `versions.yaml` | Version metadata: supported range, notes (no build version) |
| `docs/compatibility.md` | Generated from `versions.yaml` + `go.mod` — never edit directly |
| `pkg/versions/versions_gen.go` | Generated from `versions.yaml` — never edit directly; run `mise run versions:generate` |
| `renovate.json` | Bot policy: update gates and caps, on top of the shared `go-kure/.github` preset |

The `sync-versions.sh check` command performs six assertions. It runs in CI's `validate`
job, which is gated on the `go` paths-filter in `.github/workflows/ci.yml` — that filter
includes `versions.yaml`, `docs/compatibility.md` and `scripts/sync-versions.sh` precisely
so a version-metadata-only PR cannot skip it:

1. **Range** — each dependency's build version, read from `go.mod`, falls within the
   `supported_range` declared in `versions.yaml`. For a dependency pinned to a Go
   pseudo-version (no semver tags upstream) that also declares `upstream_release` (see
   "Release-pinned dependencies" below), the declared release is substituted for the
   range check instead of being skipped — `supported_range` is enforced for these too.
   Skipped entirely for a dependency declaring `floor_module` (see "MVS-floor dependencies"
   below) — guard 6 already enforces the invariant that actually applies to it.
   Each bound of `supported_range` must be exactly `major.minor` (`"1.26 - 1.28"` or `"1.26"`):
   `check`, `generate` and `widen` all reject a malformed one such as `"1.x - 3.x"` rather than
   compare it or publish it as `pkg/versions` `Min`/`Max` metadata.
2. **go.mod pin comment** — the `// Current pin: vX.Y.Z (Kubernetes 1.N)` comment above
   the `k8s.io/api` replace directive matches that directive's actual version. A drifted
   comment used to be caught only by AI review, on every single Kubernetes bump.
3. **No raw commit SHAs in `versions.yaml` notes** — a `notes:` block may not contain a
   bare 40- or 12-hex commit SHA literal. When a dependency has no semver tags (e.g.
   external-secrets, pinned to a `go.mod` pseudo-version), reference "the pseudo-version
   pinned in `go.mod`" instead of writing out the commit by hand — the literal drifts
   silently the next time the pin moves. This is **not** a ban on patch-level semver in
   justification prose (e.g. metallb's "v0.16.0 is a minor release…" stays fine).
   `upstream_release`/`upstream_release_commit` (below) are structured fields, not
   prose, so this ban does not apply to them.
4. **Drift** — the committed `docs/compatibility.md` is byte-identical to what
   `generate` would produce right now. It regenerates into a temp file and diffs;
   your working tree is never touched. On failure it prints the diff (`-` is what is
   committed, `+` is what `versions.yaml` + `go.mod` currently imply) and tells you to
   run `generate`.
5. **Go API drift** — the committed `pkg/versions/versions_gen.go` is byte-identical to
   what `generate_go_api` would produce right now. Same regenerate-into-a-temp-file-and-diff
   shape as item 4 above.
6. **MVS-floor equality** — for a dependency declaring `floor_module` (see "MVS-floor
   dependencies" below), the go.mod pin exactly equals what `floor_module`'s own go.mod
   currently requires. Degrades to a warning when Go or the module cache is unavailable
   (offline dev machine); a reachable mismatch is always an error.

### Release-pinned dependencies (untagged Go submodules)

Some upstream Go modules version their CRD types in a submodule (e.g. `external-secrets`'
`/apis`) that upstream never tags. Go can then only express the dependency as a
pseudo-version, and `@latest` resolves to upstream `main` HEAD — every upstream commit
looks like a new version, and `supported_range` is unverifiable and unenforceable (there
is no semver to compare).

Such a dependency's `versions.yaml` entry adds structured fields to pin it to a
*named release* instead of `main` HEAD:

```yaml
external-secrets:
  go_module: "github.com/external-secrets/external-secrets/apis"
  upstream_repo: "external-secrets/external-secrets"
  upstream_release: "vX.Y.Z"          # the upstream tag this pin tracks
  upstream_release_commit: "<40-char commit that tag resolves to>"
  supported_range: "X.Y"
```

(Values shown as placeholders deliberately — `sync-eso-pin.sh` only rewrites `versions.yaml`
and regenerates `docs/compatibility.md`, never this guide, so a literal example version here
would go stale the next time Renovate advances the pin. See the live entry in
[`versions.yaml`](https://github.com/go-kure/kure/blob/main/versions.yaml) for the current values.)

- `upstream_release` — the upstream tag the pin tracks.
- `upstream_release_commit` — the full commit that tag resolves to. This is what makes
  the check work **offline**: `sync-versions.sh check` asserts that go.mod's
  pseudo-version's embedded 12-char commit digest is a prefix of this field, on every
  run, with no network access. If the pin ever drifted off the declared release (hand
  edit, bad rebase, …), this assertion fails — the actual drift guard, separate from and
  in addition to the range check.
- `upstream_repo` — the `owner/repo` the tag lives in. Used only by the second,
  best-effort check below; a dependency with no `upstream_repo` skips it and keeps only
  the offline digest check.
- `supported_range` is then enforced for the dependency for the first time, against
  `upstream_release` rather than being skipped as unparseable.

The offline digest check proves go.mod matches `upstream_release_commit`, but not that
`upstream_release_commit` is actually the commit `upstream_release` names upstream — a
hand edit that bumps `upstream_release` (and `supported_range`) without re-running
`sync-eso-pin.sh` would satisfy it while `upstream_release_commit` (and go.mod) stay on
the old release. `sync-versions.sh check` closes that gap with a second, **best-effort
online** check: it resolves `upstream_repo`@`upstream_release` live via the GitHub API
(falling back to `git ls-remote`, same resolution as `sync-eso-pin.sh` below, including
the annotated-vs-lightweight tag peel) and compares it to `upstream_release_commit`. It
distinguishes three outcomes, not two — collapsing "server unreachable" and "tag
definitively doesn't exist" into one signal would let a typo'd `upstream_release`
downgrade to a mere warning:
- resolved and matches `upstream_release_commit` — pass.
- resolved and differs — **error**: the field pair is stale independent of go.mod.
- a reachable server confirms the tag does not exist (API 404, or `git ls-remote`
  enumerates the repo's refs with none matching) — **error**: likely a typo in
  `upstream_release`, not a network problem, so must not be downgraded to a warning.
- neither path could reach the server at all (offline dev machine, DNS/connect failure,
  GitHub rate limit) — **warning** only. The offline digest check above already covers
  the common case, and this must never break an otherwise-valid offline run.

`scripts/sync-eso-pin.sh` re-pins such a dependency: it reads `upstream_release`,
resolves the tag to a commit via the GitHub API (falling back to `git ls-remote`),
`go get`s that exact commit (never hand-constructs the pseudo-version string — Go
verifies its embedded timestamp against the commit), runs `go mod tidy`, writes the
resolved commit back to `upstream_release_commit`, and regenerates
`docs/compatibility.md` and the API tables (`gen-builders.sh generate` — the tables
record the module version each kind and field came from, so re-pinning this module
changes them). It is idempotent: a re-run with `upstream_release` unchanged
leaves the tree untouched. `renovate.json` disables the raw `gomod` manager for this
module (its `@latest` is `main` HEAD, not useful) and instead tracks
`upstream_release` via a `customManagers` regex entry on `versions.yaml`, filtered to
plain `vX.Y.Z` release tags (upstream also cuts non-matching `helm-chart-X.Y.Z` tags),
wired to run `sync-eso-pin.sh` as a `postUpgradeTasks` command — so a PR opens when
upstream cuts a release, rather than on every upstream commit.

Renovate's image ships no Go, and it installs Go on demand only while its `gomod`
manager runs. This dependency arrives through the regex manager, so nothing has put `go`
on `PATH` when the command starts; `sync-eso-pin.sh` therefore installs the toolchain
that `go.mod`'s `go` directive names, through containerbase's `install-tool`, when `go`
is missing and `install-tool` exists (a developer machine has `go` and no `install-tool`,
so it is a no-op there). Before that step existed, the command exited 127 at `go get` and
the bot's branch carried only the one-line `upstream_release` edit — the
`upstream_release_commit` mismatch then failed `sync-versions.sh check` in CI.

With the re-pin done, a **patch** release arrives re-pinned and range-checked. A **minor**
release still arrives red: `supported_range` is a compatibility judgement no bot can make,
so a maintainer widens it (and adds the notes sentence) on the PR branch before merging.

`generate` regenerates `docs/compatibility.md` and the `go.mod` pin comment in place.
There is no other hand-maintained "current" version to keep in sync (see
[#593](https://github.com/go-kure/kure/issues/593)).

The drift assertion exists because the matrix is generated but committed: before it, any
bump that moved a build version or a `supported_range` left the committed matrix silently
stale until someone happened to re-run `generate`, and the staleness was caught only by
human review — on three separate dependency PRs.

### MVS-floor dependencies (tagged upstream, but never chosen directly)

A different shape of pseudo-version problem: the upstream repo **does** cut releases, but
nothing in kure ever picks one — the pin is set by Go's minimum-version selection from a
*different* dependency's `go.mod`. `github.com/cloudnative-pg/barman-cloud` is the example:
kure imports it directly, but `github.com/cloudnative-pg/plugin-barman-cloud` also requires
it, and the version that requirement lands on — a tag, or a pseudo-version past
barman-cloud's last real tag — is whatever the plugin's own `go.mod` says, not kure's
choice. Either way, a hand-picked tag that Go's minimum-version selection would then have
to override is a **downgrade** the build cannot use.

This needs no release-tracking machinery, because there is no release to track — the pin
should simply always equal the floor:

```yaml
barman-cloud:
  go_module: "github.com/cloudnative-pg/barman-cloud"
  floor_module: "github.com/cloudnative-pg/plugin-barman-cloud"
  # No supported_range -- see below.
```

- The pin itself is **derived, never hand-written**: `go mod edit -droprequire=<module> &&
  go mod tidy` re-computes it from whatever the floor-setting dependency currently
  requires. Re-run this whenever the floor-setting dependency (here,
  `plugin-barman-cloud`) bumps.
- `sync-versions.sh check` mechanically asserts this: with `floor_module` set, it reads
  `floor_module`'s own `go.mod` and asserts it requires `go_module` at exactly the pin's
  version. It degrades to a warning when Go or the module cache is unavailable (offline dev
  machine), since that is "could not check," not "checked and it's wrong" — but never when
  the check actually runs and finds a mismatch. A plugin **downgrade** will legitimately fail
  this guard until the pin is re-derived with the `-droprequire` + `tidy` recipe above.
- **`validate_gomod`'s own `major.minor` range check is skipped entirely for any entry
  declaring `floor_module`** (`scripts/sync-versions.sh`, right after the module lookup,
  before the pseudo-version branch), printing `<dep>: range check not applicable (pin vX.Y
  derived from <floor_module>'s own go.mod, ...)` instead of a pass/fail line. A
  `supported_range` here can only ever demand a forced-yes edit — refusing to widen it means
  refusing the bump that raised the floor, which is not kure's choice to refuse. Declaring
  `supported_range` on a `floor_module` entry anyway is harmless but pointless: it is never
  read. `docs/compatibility.md`'s generated table renders `derived from <floor_module>` in
  the Deployment Compatibility column for these entries instead of a range (see
  `generate_docs`).
  This was originally a range-membership check applied by accident — the loop iterates every
  `.infrastructure` key with no exemption for floor deps — not a deliberate gate on this class
  of dependency; see [go-kure/kure#703](https://github.com/go-kure/kure/issues/703), which
  asked for the floor-equality check above to be *added* (it was: this is that check).
  Removing the accidental range check on the same entry was the other half.
  Caveats this creates, not papered over: `barman-cloud` **is** directly imported
  (`pkg/kubernetes/cnpg/create.go`, `pkg/kubernetes/cnpg/update.go`), so an incompatible
  upstream API change still surfaces — as a `test` compile failure, not a `lint` range error,
  which is the correct detector for a types-only module that is never itself deployed. And
  because the floor-equality guard above degrades to a warning offline, a `floor_module`
  dependency is entirely unguarded on an offline dev machine (both CI checks always run there).
- `renovate.json` disables the standalone `gomod` bump for the module
  (`matchPackageNames` + `enabled: false`, same shape as the release-pinned rule above).
  The shared preset's `postUpdateOptions: ["gomodTidy"]` re-raises the require to the new
  floor automatically whenever the floor-setting dependency's own PR runs `go mod tidy` —
  so the pin still moves, inside that dependency's own reviewable PR, never on its own.
- Without the `versions.yaml` entry, `validate_gomod()`'s loop — keyed on `.infrastructure`
  keys — never visits the module at all: not skipped, not warned, invisible. That silence
  is what let `barman-cloud` digest-bump unreviewed for months before this pattern existed
  (the shared preset's `go-patch` group automerges `gomod` patch/digest bumps).

### Testing the guards

`scripts/sync-versions.sh` has six guards (`validate_gomod`, `validate_gomod_pin_comment`,
`validate_no_sha_in_notes`, `validate_mvs_floors`, `validate_docs_drift`,
`validate_go_api_drift`), and CI only ever runs them against a repo state where they all
pass. Nothing proves a guard actually **fails** when it should — a guard that stops
guarding (a dropped flag, a loosened regex, a silently-skipped branch) looks identical to
one still doing its job. `scripts/test/` closes that gap with a hermetic, network-free
mutation-matrix harness: each `scripts/test/cases/*.sh` file builds a synthetic fixture
tree, sets up exactly one scenario — a fixture mutation, a stub `go`/`curl`/`git` mode, or
the unmutated baseline — runs `sync-versions.sh`, and asserts both the exit code and the
specific message the guard must emit (`assert_err_contains` for a failure case,
`assert_out_contains` for one that must stay green).

Run it locally with:

```bash
mise run versions:test
```

It's part of `mise run verify` and runs in CI as its own step, gated on
`scripts/test/**`/`scripts/sync-versions.sh`/`versions.yaml`/`docs/compatibility.md`
changes (same path filter as `sync-versions.sh check` itself).

The same harness also covers `scripts/sync-flux-operator-pin.sh` (the `flux-operator-pin` cases, using
`new_pin_fixture`/`run_pin` and the stub `curl` and `go` in `scripts/test/fixtures/stub-pin/`):
that script is a Renovate `postUpgradeTasks` command with no other coverage, and its
contract is failure-shaped — leave the tree untouched on any bad input, and leave the
stored bootstrap outputs as they were when it cannot accept their regeneration.
`scripts/sync-gotk-pin.sh` has the `gotk-pin` cases (`new_gotk_fixture`/`run_gotk` and the stub
`go` in `scripts/test/fixtures/stub-gotk/`, with the same stub `curl`).

**Adding a case:** every case follows the same shape — see `scripts/test/lib.sh` for the
full helper reference (`new_fixture`, `yq_set`, `gomod_sub`, `run_check`/`run_generate`,
the `assert_*` family, `with_stub_go`/`with_stub_net`):

```bash
source "$(dirname "${BASH_SOURCE[0]}")/../lib.sh"

new_fixture
yq_set '.infrastructure.<dep>.<field>' '<mutated value>'   # or gomod_sub for go.mod
run_check
assert_rc 1
assert_err_contains '<the exact error substring the guard must emit>'
```

**A new guard lands with a case proving it fails.** A guard with no case exercising its
failure path is, by this harness's own standard, unproven — the whole point is that CI
should never again be able to report green while a guard silently stopped guarding.

**Portable-environment prerequisites (`timeout`, `mktemp`).** The harness itself needs no
network. Without a `timeout`/`gtimeout` binary on `PATH`, `sync-versions.sh check` runs its
two bounded probes (the MVS-floor `go list` lookup and the tag-resolution `git ls-remote`
fallback) unbounded instead, and says so once at startup — `generate` never reaches either
probe, so it is unaffected either way. This is production-runtime graceful degradation, not
a hard requirement — see `DEVELOPMENT.md`'s Prerequisites block for the full split.

That degradation does **not** extend to the test harness itself: pre-existing case
`09-mvs-floor-hang-timeout.sh` and this PR's own `36-timeout-present-no-warning.sh` both need a
real `timeout`/`gtimeout` on the machine *running the test suite* to pass — this is a
test-harness-only prerequisite, narrower than and separate from production's graceful
degradation, where a real stalled module proxy or git remote has no such bound.

For case 09: it stubs `go list` to sleep 30s (faking a hang, past the 10s production default)
and sets `SYNC_VERSIONS_PROBE_TIMEOUT=2`. It times the probe, not the whole `check` run: the
stub logs its start and whether the timeout killed it (`STUB_GO_HANG_LOG`), with its own age
at that moment from `ps -o etime=`, and the case asserts that it ran once, was killed, and was
under 6s old when killed. The age counts from when `timeout` launched the probe, so a slow
probe start is included and cannot hide an ignored override. Contention in `check`'s other
guards no longer counts, so a loaded host does not fail it; an ignored override still does,
because the probe then runs to the 10s default. The override is 2s, not
1s, so the stub can start and arm its TERM trap before the timeout fires. On a host with neither
binary, the probe isn't bounded, so the stub's 30s sleep runs to completion and `go list`
"succeeds" (echoing a `go.mod` path) — but the case does **not** then fail on its probe
assertions or its warning-text assertion. The unbounded success reaches step 4 (`go mod edit
-json` against that path), which the same stub fails for every mode but
`ok`/`norequire`/`editfail`; `validate_mvs_floors` reports this as a hard **error** ("could not
read ... go.mod requirements ... rc=3"), not the "could not resolve ... skipping" **warning**
the case asserts, so `check` itself exits 1. The case therefore fails on its earlier
`assert_rc 0`, after the 30s sleep plus the rest of `check`'s own guards, not by hanging
indefinitely.
For case 36: with no real `timeout`/`gtimeout`, `resolve_timeout_bin` cannot resolve `TIMEOUT_BIN`
and emits its startup warning, which is exactly the text `36-timeout-present-no-warning.sh`
asserts is *absent* — so the case fails outright rather than skipping.

`mise registry` maps `coreutils` to `aqua:uutils/coreutils`; checked directly against a local
install, that backend provisions one multi-call `coreutils` binary (a `timeout` applet is
reachable only via `coreutils timeout ...`), never a standalone binary literally named
`timeout` — so it is **not** pinned in `mise.toml` for this. `yq` remains the only
externally-required tool mise provisions for this script.

### Widening a supported_range

When `sync-versions.sh check` fails a dependency for being outside `supported_range`, and
you've confirmed the new version is actually API-compatible, `widen` automates the
mechanical edit to `versions.yaml` — raising `supported_range` and adding your `--note` to
`notes` — while leaving the judgment (is it actually compatible?) entirely to the note you
write.
It does not itself regenerate `docs/compatibility.md` or `pkg/versions/versions_gen.go`;
run `generate` afterward as a separate step:

```bash
./scripts/sync-versions.sh widen <dep> <new-upper-major.minor> --note "<compatibility assessment>"
./scripts/sync-versions.sh generate
```

The note is **appended** to the existing `notes` as a new line, and the block is written as a `|`
literal block. `notes` is the audit trail for the whole declared range, accumulated one widen at a
time: a widen that replaced it would delete the reasons for the part of the range that still
stands. Write the note about the new version only. To replace the notes instead, pass
`--replace-notes` explicitly. If the existing `notes` is not a plain string, the default append
refuses and leaves `versions.yaml` untouched rather than overwrite it.

It refuses:

- a dependency that isn't in `.infrastructure`
- a `floor_module` entry (its range is never checked — see below — so there's nothing to
  widen; drop `supported_range` instead if it still has a stale one)
- a `--note` containing a raw 12- or 40-character commit SHA (the same restriction
  `check`'s `validate_no_sha_in_notes` guard enforces — see above). Quotes and backslashes are
  fine: the note is passed to `yq` as data, not spliced into its expression. A `|` is fine too:
  `generate` escapes it in the table cell of `docs/compatibility.md`
- an entry with no `supported_range` declared yet (add one by hand first)
- a new upper bound that isn't exactly `major.minor` (e.g. `2.1.0` is rejected — matching
  `supported_range`'s own format)
- a new upper bound that is not *strictly above the current upper bound* — widen only ever
  raises the ceiling; it never narrows a range (e.g. widening `1.5 - 1.7` to `1.6` would
  silently drop declared support for 1.7) and never touches the floor

A pin that falls **below** the declared lower bound is a different situation — the pin moved
backward for some reason `widen` can't diagnose — and `check`'s error says so explicitly
without suggesting a `widen` command, since one would only be refused.

## Update Risk Levels

### Patch Updates (Low Risk)

Patch bumps (e.g., v1.5.0 → v1.5.1) contain bug fixes only.

```bash
go get <module>@v<new-version>
go mod tidy
```

No `versions.yaml` change is needed for an in-range patch — the build version comes from
`go.mod`, and `sync-versions.sh check` passes as long as the new version stays within
`supported_range`. (This is what lets in-range Renovate patch bumps go green untouched.)

### Minor Updates (Medium Risk)

Minor bumps (e.g., v1.19 → v1.20) may add new APIs or deprecate existing ones.

1. Review the upstream changelog for breaking changes
2. Check if Kure uses any deprecated APIs
3. Update `go.mod`; if the new version lands **outside** `supported_range`, widen the
   range and update `notes` in `versions.yaml` (only after confirming API compatibility)
4. Run `mise run verify` to catch compile-time breakage

### Major Updates (High Risk)

Major bumps (e.g., v1 → v2) likely have breaking API changes.

1. Review the migration guide thoroughly
2. Assess impact on all callers (check with `grep -r` for imports)
3. Update code to use new APIs
4. Update `versions.yaml` and documentation
5. Consider impact on external consumers (see `AGENTS.md` § Consumer Compatibility)

## Coordinated Upgrade Rules

Some dependencies must be upgraded together to avoid version conflicts.

### Flux Ecosystem

All `github.com/fluxcd/*` packages must be upgraded together. Flux releases coordinate versions across:
- `flux2/v2`
- `helm-controller/api`
- `kustomize-controller/api`
- `notification-controller/api`
- `source-controller/api`
- `image-automation-controller/api`
- `image-reflector-controller/api`
- `pkg/apis/meta`, `pkg/apis/kustomize`

Renovate enforces this with the `fluxcd` group in the shared
`go-kure/.github` preset, which covers `github.com/fluxcd/*` and
`github.com/controlplaneio-fluxcd/*`. Ungrouped, one upstream release arrived as five
separate PRs whose `go.mod` changes conflicted with each other in the merge queue and
had to be consolidated by hand. Flux minors are additionally dashboard-gated by
`renovate.json` (majors are gated org-wide by the preset), so the group only ever
carries patches unless a pending minor is deliberately approved on the dashboard.

#### The vendored flux-operator install bundle

`pkg/stack/fluxcd` embeds the upstream install manifest
(`flux_operator_install.yaml`) and names its release in `FluxOperatorVersion`, so the
`FluxInstance` type kure compiles against and the operator it installs stay in lockstep.
A `flux-operator` bump in `go.mod` therefore has three companion edits: the bundle, the
constant, and the "currently **vX.Y.Z**" mention in `pkg/stack/fluxcd/docs/bootstrap-generation.md`.

`scripts/sync-flux-operator-pin.sh` makes all three. It reads the module version from
`go.mod`, downloads that release's `install.yaml` asset, validates it looks like an install
bundle, and only then writes anything — so a failed download, an empty or non-bundle
response, or a rewrite target that is missing or ambiguous leaves the tree untouched rather
than half-applied. It then stages all three files before renaming any of them into place,
so a failed write cannot leave a new bundle beside an old constant. It refuses a `go.mod` pin that is not a plain `vX.Y.Z` tag (a
pseudo-version has no release asset). It is idempotent, and exits before any network call
when the constant and bootstrap page already name the `go.mod` version, because Renovate runs it
after *every* `gomod`/`mise` bump and most have nothing to do with flux-operator. That
also means it does not overwrite a hand-edited bundle that is already at the right
version; to force a refresh, follow the manual procedure in the
`FluxOperatorInstallObjects` doc comment.

A new bundle also changes the stored bootstrap outputs in
`pkg/stack/fluxcd/testdata/bootstrap-output/`: each `flux-operator-*.txt` file starts with
`=== install bundle: N objects, sha256 … ===`, a digest of the bundle. So when the bundle
changed, the script regenerates those files with the tests' `-update` flag and keeps the
result only when that line, with the same object count, is all that changed — a patch bump
then needs no hand regeneration (go-kure/kure#1150). Any wider change means the
rendered bootstrap changed and needs a person to read it: the script puts every stored
output back as it was, prints the diff and exits non-zero, so the bot's PR stays red on
`test`. Review the change, then regenerate by hand with `GOWORK=off go test ./pkg/stack/fluxcd/ -update`.

`go test -run` exits 0 when its pattern matches no test, or when a test skips itself, so a
golden test that is renamed, removed or skipped would leave its stored output on the old
digest while the script reported success. The script therefore runs `go test -v` and
requires a `=== RUN` line and a `--- PASS:` line for each test it names
(`GOLDEN_TEST_NAMES`); if either is missing it restores the stored outputs, prints the
log and the affected names and exits non-zero. After renaming a golden test, update that
list (go-kure/kure#1259).

It is wired as a command of the shared `gomod`/`mise` rule's `postUpgradeTasks` in
`renovate.json`, not as its own rule (`postUpgradeTasks` has no merge semantics, so a
second matching rule would replace the command list), and every path it writes, the stored
`flux-operator-*.txt` outputs included, is in that rule's `fileFilters` — an unlisted path
is dropped from the bot's commit silently. The script test matrix runs the script on a
fixture and fails when a file it changed matches no glob of that rule.
Run it by hand after bumping the module yourself:

```bash
./scripts/sync-flux-operator-pin.sh
```

**No hand-written text follows a patch bump.** The constant lives in
`flux_operator_version.go`, which is marked as generated, and its line ends in
`// doc-gate:trivial`, so the doc gate does not ask for a doc change when only the value
moves. The same exemption covers a hand edit of that line; the package test that compares
the constant with `go.mod` is what holds it. So that no page goes stale, state the current
flux-operator patch version nowhere else: name `FluxOperatorVersion`, or the minor a fact
was read from. The `versions.yaml` notes assess minors, and a patch bump adds none
([Patch Updates](#patch-updates-low-risk)).

**What this does not automate:** the `supported_range` widen. It records a compatibility
assessment ([Widening a supported_range](#widening-a-supported_range)), so a flux-operator
minor beyond the declared range still arrives red on `lint` until someone runs
`sync-versions.sh widen`. The bundle re-vendor is the mechanical part; the widen is the
judgment.

#### The vendored gotk manifests base

`gotk` bootstrap mode builds the Flux controllers from the flux2 release's install
manifests base, embedded as `internal/gotk/manifests.tar.gz` and named in `gotk.Version`
(re-exported as `pkg/stack/fluxcd.GotkVersion`), so generation with `FluxVersion` empty or
naming that release downloads nothing (go-kure/kure#794); any other `FluxVersion` is an
explicit opt-in to the upstream download. The same bundle is where the test suite reads the
Flux toolkit CustomResourceDefinitions it validates kure's Flux output against
(`internal/kuretest`), so a bump also moves the schemas the fixtures are held to. A
`flux2/v2` bump in `go.mod` therefore has three companion edits: the tarball (the release's
`manifests.tar.gz` asset), the constant, and the "currently **vX.Y.Z**" mention in
`pkg/stack/fluxcd/docs/bootstrap-generation.md`; the `gotk.Version` doc comment lists the steps.

`scripts/sync-gotk-pin.sh` makes all three, with the same contract as
`scripts/sync-flux-operator-pin.sh` above (go-kure/kure#1365): it reads the module path from
`versions.yaml` and the version from `go.mod`, refuses a pin that is not a plain `vX.Y.Z` tag,
checks every rewrite target exists exactly once and that the download is a gzip tar holding
`source-controller.yaml` and `rbac.yaml` before it writes anything, stages the three files and
then renames them, and exits before any network call when the constant and the page already
name the `go.mod` version. It does not overwrite a hand-edited archive that is already at the
right version.

The stored bootstrap outputs change with a new bundle in two ways, and the script keeps
the regeneration only when those are all that changed. Each `gotk-*.txt` file starts with the
bundle summary line `=== install bundle: N objects, sha256 … ===`, so its first line takes the
new archive's digest with the same object count. Each `flux-operator-*.txt` file carries a
`    version:` line, the toolkit version the tests pass as the `FluxVersion`, which moves from
the old version to the new one. Anything wider (a changed object count, a line further down, a
new file) is a rendered-bootstrap change for a person: the script restores every stored
output, prints the diff and exits non-zero, so the PR stays red on `test`. The same
`go test -v` check as above applies: each golden test must have run and passed, and none of
its subtests may have skipped (a skipped subtest leaves its stored output stale while the
parent still passes).

The script is listed before `sync-flux-operator-pin.sh` in the shared `gomod`/`mise` rule's
`postUpgradeTasks`, by convention: when both succeed the order does not matter, because each
script takes its own snapshot of the stored outputs and accepts only its own kind of change.
Like the operator script, it stops the whole process group of the regeneration (`go` and the
test binary) before it restores the stored outputs, so a cancelled run or a `go` killed on its
own cannot leave a late write behind. The archive, the constant, the page and the stored
outputs are all in that rule's `fileFilters`, and the script test matrix fails when a file it
changes matches no glob. Run it by hand after bumping the module yourself:

```bash
./scripts/sync-gotk-pin.sh
```

**What this does not automate:** the `supported_range` widen for a flux2 minor (a
compatibility assessment, see [Widening a supported_range](#widening-a-supported_range)), and
a release that adds or removes a controller or otherwise changes the rendered bootstrap. Also
not proven before the first real bump: that Renovate commits the binary archive byte for byte.
If it did not, the archive would not open and `test` goes red, and the sha256 on line 1 of the
`gotk-*.txt` outputs would not match the archive. `TestVendoredPinsMatchGoMod` compares the
constant and each controller image in the bundle with `go.mod`; it does not fingerprint the
archive.

### Kubernetes (`k8s.io/*`)

All `k8s.io/` packages must stay at the same patch release. Kure uses `replace` directives in `go.mod` to enforce this. See the comment block in `go.mod` for details.

`k8s.io/kube-aggregator` is one of them. Kure requires it for the `APIService` type alone and imports only its API package (`pkg/apis/apiregistration/v1`), so the aggregator's server dependencies stay out of `go.mod`. It is pinned in the same `replace` block and moves with the other `k8s.io/` packages in the `kubernetes` update group.

A Kubernetes update waits for a decision. `renovate.json` dashboard-gates every `k8s.io/**`
update, patches and `k8s.io/utils` digests included: Renovate lists it under *Pending Approval*
on the Dependency Dashboard and opens a pull request only once its box is ticked. That pull
request carries the `needs-human` label and a person merges it. A security update is not held:
Renovate's repository-wide `vulnerabilityAlerts` settings override the rule, so a `[SECURITY]`
pull request opens without a tick and merges itself once the required checks pass. When a
Kubernetes security fix merges itself, the maintainer reports it to the repository owner, who
decides whether to start the matching update in the projects that consume kure.

`k8s.io/kube-openapi` is the exception: it is untagged, so it is not part of the lockstep patch
release. Newer kube-openapi commits build on `sigs.k8s.io/structured-merge-diff/v7`, while
apimachinery v0.37 still uses v6. If the module graph selects one of those commits, a module that
imports kure does not compile (go-kure/kure#1316).

Kure holds kube-openapi at its last v6 commit, `be32def86098`, with the `require` line in
`go.mod` and no `replace`. Go applies `replace` directives only in the main module, so a consumer
of kure ignores them and reads only kure's `require` lines. A `replace` therefore protected kure's
own build and nothing else. Two modules in the graph can raise kube-openapi above the hold: kure
itself, through its own `require` line, and the external-secrets `apis` module, through the
release kure pins. Kure pins that module to v2.13.0, the newest release that needs no v7-era
kube-openapi. Release v2.14.0 and later need one.

Renovate holds both. A `renovate.json` rule disables updates to the kube-openapi `require` line,
because Renovate reads every commit of an untagged module as a new digest. The external-secrets
rule caps the release at `<=2.13.0`. The `check-consumer` task (`mise run check-consumer`) builds a
fresh module that imports kure, with none of kure's `replace` directives, and fails if the graph
holds `sigs.k8s.io/structured-merge-diff/v7` or if the selected kube-openapi is not the one kure
requires. In CI, the `check-consumer` job runs on a pull request that changes `go.mod` or `go.sum`,
and on every merge-queue, push and scheduled run.

`go mod tidy` raises the `require` line when a dependency needs a newer kube-openapi. If it does,
`check-consumer` fails. Do not commit that raise. Find the dependency that asked for it and hold
that dependency back, as the external-secrets cap does.

The hold has one limit. A consumer whose own module graph pulls a v7-era kube-openapi still needs
its own `replace` until the Kubernetes v0.38 GA bump. For example, a consumer that needs a newer
external-secrets release for its own types must keep its own `replace`.

Remove the kube-openapi rule, the external-secrets cap and the `check-consumer` task with the
Kubernetes v0.38 GA bump, whose apimachinery moves to v7. Then raise the kube-openapi `require`
line and the external-secrets release in the same change.

The rule does not stop a security update: the shared preset enables `vulnerabilityAlerts`, and
Renovate forces `enabled` back on for an alert, so a `[SECURITY]` PR for kube-openapi still opens.
The same settings automerge it once the required checks pass. `check-consumer` fails on such a PR
when the commit needs v7, which keeps it out; assess the advisory then and decide whether the held
commit should move. A PR that passes lands with nobody assessing it first.

**When can replace directives be removed?** Only when ALL direct and transitive dependencies converge on the same `k8s.io/` minor version. Check with:

```bash
go mod graph | grep 'k8s.io/' | awk '{print $2}' | sort -u
```

### CNPG Ecosystem

`cloudnative-pg`, `barman-cloud`, `machinery`, and `plugin-barman-cloud` are related but versioned independently. Check compatibility notes in `versions.yaml` before upgrading.

### Kustomize (`sigs.k8s.io/kustomize/*`)

`sigs.k8s.io/kustomize/api` and `sigs.k8s.io/kustomize/kyaml` are direct requirements for two
reasons. The `pkg/stack/fluxcd` tests build every written tree with the real kustomize library
(`krusty`), to prove each Flux `spec.path` names a directory kustomize can build. And
`pkg/stack/fluxcd` uses kustomize's own patch-target matching at runtime (`kustomize/api/types`
selectors, `kyaml/resid` effective namespaces) to refuse a patch in a shared directory that would
reach another bundle's objects. A bump can therefore change which patches kure refuses: keep the
two on the same version, and review a bump against the patch-scope tests
(`TestGenerateFromLayout_Patch*`) as well as the written-tree builds.

Kustomize also moves only together with the version kustomize-controller pins, so kure builds a
Kustomization the way the controller applies it (go-kure/kure#1147). kustomize-controller v1.10.1
pins kustomize v5.8.1 (api and kyaml v0.21.1) with a `replace` directive, because
`fluxcd/pkg/kustomize`, `flux2`, `flux-operator` and `helm` v4 all require v0.21.2 and
minimum-version selection alone would pick that. kure carries the same two `replace` directives
in `go.mod`, below the `k8s.io/` block, and its `require` lines stay at the version MVS selects
without them, as in the controller's `go.mod`. The `kustomize` entry in `versions.yaml` records the
line (`supported_range: "0.21"`), and `sync-versions.sh` reads the build version from the `replace`
target. To move kustomize, change both `replace` targets to the version the new
kustomize-controller release pins, then run `go mod tidy` and `./scripts/sync-versions.sh
generate`. Remove the directives when the controller drops its own pin.

A `replace` directive applies only to the module that declares it. A module that imports kure
resolves kustomize v0.21.2 unless it carries the same two `replace` directives; a consumer that
needs its builds to match kustomize-controller copies them.

`renovate.json`
dashboard-gates every `sigs.k8s.io/kustomize/*` update, patches included: approve one only as
part of a coordinated Flux upgrade. The rule matches by package name, so it gates a proposal for
a `replace` target as well as one for a `require` line. The rule puts kustomize in its own `kustomize` group, because
Renovate gates a whole branch when any one member needs approval and the shared `sigs.k8s.io`
group would otherwise hold its other updates. The rule also turns automerge off, so an approved
update waits for a person, and sets the `needs-human` lane label to replace the shared preset's
`unattended` label for gomod patches. A security update is not held: Renovate's repository-wide
`vulnerabilityAlerts` settings override both the gate and `automerge: false`, so such a PR opens
without a tick and merges itself once the required checks pass, possibly out of step with Flux.

### Vendored `go-kure/.github` Files

`.github/workflows/ci.yml`'s `forbidden-terms` job byte-compares three vendored copies against
their canonical files in `go-kure/.github`: `site/scripts/check-forbidden-terms.sh` (from
`scripts/check-forbidden-terms.sh`), the release guide `docs/releasing.md` (from
`standards/release-process.md`) and the shared workflows guide `docs/shared-workflows.md` (from
`standards/github-workflows.md`). All three are checked out at a ref the job resolves from the
`check-forbidden-terms` action's own `uses:@<sha>` pin — the single pin Renovate's
`github-actions` manager already tracks. No second, independently-tracked pin exists to drift out
of step with it. Edit the guides in `go-kure/.github`, never here.

`renovate.json`'s `matchDepNames: ["go-kure/.github"]` `packageRules` entry runs
`postUpgradeTasks: ./scripts/vendor-guard.sh` on the bot's branch whenever that dependency
bumps. `vendor-guard.sh` extracts the same `uses:@<sha>` pin the CI resolver step uses,
re-fetches all three files from `go-kure/.github` at that revision, and re-vendors them. The script
is idempotent — a re-run against an already-synced tree makes no further change.

See [go-kure/.github's docs/standards.md § "Adopting the trusted Actions lane"](https://github.com/go-kure/.github/blob/main/docs/standards.md#adopting-the-trusted-actions-lane)
for the full mechanism, and go-kure/kure#813 for the original migration off a two-pin design.

## Bundling Renovate PRs

Renovate's ecosystem groups already land related bumps as one PR, so bundling is
rarely needed. When separate PRs still accumulate (e.g. several groups at once),
bundle them into a single PR:

1. Create a feature branch: `git checkout -b chore/bundle-dependency-updates main`
2. Run `go get` for all dependencies (Flux packages first for coordinated upgrades)
3. Run `go mod tidy`
4. Update `versions.yaml` `supported_range` / `notes` for any bump that lands outside its range
5. Regenerate docs: `./scripts/sync-versions.sh generate`; regenerate the constructor wrappers and the API tables if an API module moved: `./scripts/gen-builders.sh generate`
6. Validate: `./scripts/sync-versions.sh check` and `./scripts/gen-builders.sh check`
7. Run full verification: `mise run verify && make test-race`
8. Commit, push, and create PR
9. Reference all Renovate PR numbers in the PR body to auto-close them

## The Generated API Tables

An API module bump can change what kure publishes about that API, so
`scripts/gen-builders.sh generate` runs in Renovate's `postUpgradeTasks` and rewrites
four generated artifacts: the per-kind constructor wrappers, `pkg/kubernetes/zz_generated_tables.go`,
`docs/api-tables.json` and `docs/api-tables.md`. CI's `validate` job runs
`scripts/gen-builders.sh check`, which fails on any of them being stale. All four are
in the `fileFilters` of that `postUpgradeTasks` block — a path missing there is dropped
from the bot's commit silently, never as an error, and surfaces only as a red `check`.

That block matches the `gomod` and `mise` managers, which is every API-module bump but
one: external-secrets arrives through the `customManagers` regex entry on
`versions.yaml` (above), so it matches by manager name nowhere in that rule. Its own
rule therefore carries the same artifacts in `fileFilters`, and `sync-eso-pin.sh` chains
`gen-builders.sh generate` itself, so a manual re-pin regenerates them too.

Two things about those tables specifically:

- **They are derived from two upstream sources**, both read out of the pinned module as
  unpacked in the local module cache (or, for a kind whose type kure holds itself, out of
  kure's own module): the `+kubebuilder:resource` markers in the Go source, and the
  `CustomResourceDefinition` manifests the module ships. A kind that a
  bump leaves with neither is a **hard generation failure** on that PR, not a silent
  default — see `pkg/kubernetes/README.md` § 9. If a bump fails to generate for that
  reason, the fix is to establish the kind's real scope from upstream, not to make the
  generator guess.
- **A table change may trip the doc gate.** `zz_generated_tables.go` lives in the
  doc-gated `pkg/kubernetes` package. When a bump's only effect on a row is its
  `ModuleVersion` provenance field — pure version churn — the doc-gate exempts it
  automatically: no paired doc edit, no `docs-skip` label. A bump that adds, removes or
  re-scopes a kind is not version churn, is not exempt, and should update the prose too.

## Dangerous Upgrades to Watch For

| Dependency | Risk | Watch For |
|-----------|------|-----------|
| cert-manager major (v1 → v2) | Breaking | API group changes, CRD schema changes |
| k8s.io major (e.g., v0.35 → v0.36) | Breaking | API removals, type changes, replace directive updates |
| Flux major (v2 → v3) | Breaking | API version removals (v1beta1 → v1 migrations) |
| controller-runtime major | Breaking | Interface changes affecting all CRD-based packages |

## Validation Checklist

Before merging any dependency update:

- [ ] `./scripts/sync-versions.sh check` — build versions within `supported_range`, the
      `go.mod` pin comment and `versions.yaml` notes match (run `generate` first if it
      reports drift; reword any raw commit SHA in `notes:` to reference `go.mod` instead)
- [ ] `./scripts/gen-builders.sh check` — the constructor wrappers and the API tables
      match the pinned modules (run `generate` first if it reports drift)
- [ ] `mise run verify` — tidy + lint + test + the offline docs checks
- [ ] `make test-race` — race condition detection
- [ ] k8s.io replace directives unchanged (unless intentionally bumping)

## See Also

- [Development Guide § Renovate Management](/contributing/guide/#renovate-management) — dashboard workflow for managing Renovate PRs
- [Compatibility Matrix](/api-reference/compatibility/) — Generated compatibility matrix
- [versions.yaml](https://github.com/go-kure/kure/blob/main/versions.yaml) — Version source of truth
