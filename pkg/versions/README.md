# Versions - Supported-Version Metadata

[![Go Reference](https://pkg.go.dev/badge/github.com/go-kure/kure/pkg/versions.svg)](https://pkg.go.dev/github.com/go-kure/kure/pkg/versions)

Stable Go access to kure's supported-version metadata.

`versions.yaml` at the repository root records, per infrastructure dependency, the range of
deployed tool versions kure generates YAML for. This package exposes the machine-readable part of
that file so consumers do not have to read it off disk and decode key paths by hand.

## Usage

The block below is the body of an `Example` function in `example_test.go`, which imports this
package as `versions`, and `fmt`. `go test` compiles it but does not run it: it has no expected
output, for the reason the next paragraph gives.

<!-- doc-example: pkg/versions ExampleGet -->
```go
k8s, ok := versions.Get("kubernetes")
if !ok {
    return // the key was renamed or removed
}
fmt.Println(k8s.SupportedRange, k8s.Min, k8s.Max)

for _, d := range versions.All() {
    fmt.Printf("%s: %s (%s)\n", d.Name, d.SupportedRange, d.GoModule)
}

fmt.Println(versions.GoVersion) // versions.yaml's go.current
```
<!-- doc-example:end -->

None of these values are repeated here: `SupportedRange`, `Min`, `Max` and `GoVersion` all move
on a routine dependency or toolchain bump, and a literal example printed in this file would go
stale the next time one does. `pkg/versions/versions_gen.go` is the generated, authoritative
record of whatever kure currently supports — read it directly, or call `Get`/`All` at runtime,
rather than trusting a number written here.

## What is exported, and what is not

Exported: `Name`, `GoModule`, `SupportedRange`, `Min`, `Max`, `VersionBasis`, `FloorModule`.

Not exported: `notes`, `related_packages`, `upstream_repo`, `upstream_release`,
`upstream_release_commit`, the go.mod build version. The build version moves on every
dependency bump; the others can change too (reviewer prose edits, a release-pinned
dependency getting re-pinned) but not on every routine bump — an in-range patch bump
needs no `versions.yaml` change at all. Excluding all of them either way keeps this
API's content stable rather than tied to prose or pin churn.

`FloorModule` is empty for almost every entry. It is set only for an MVS-floor
dependency — one whose pin is not chosen directly but is the Go minimum-version-selection
floor set by another module's own `go.mod` requirement (`versions.yaml`'s `floor_module`
key). For such an entry, `SupportedRange`/`Min`/`Max` are all empty: there is no
hand-maintained range to report, since kure never chose that version, so
`SupportedRange == ""` is ambiguous on its own — check `FloorModule` to tell "no range
declared" from "range not applicable here."

## SupportedRange/Min/Max are a moving target, not a build-time constant

A dependency bump that lands outside its current `supported_range` fails CI until a human
runs `./scripts/sync-versions.sh widen <dep> <new-upper-bound> --note "<assessment>"` — the
range only ever widens, and only after someone has actually confirmed the new version is
compatible (`go-kure/kure#593`, `go-kure/kure#765`). That happens roughly as often as kure
takes a dependency bump, not on a fixed schedule. A consumer that reads these fields once and
caches the result — in a config file, a constant, a test fixture — will silently drift from
what `Get`/`All` report on kure's next release; call them at the point of use instead of
hoisting the values out.

The assessment behind a widening is not reachable through this API. `--note` is appended to
`versions.yaml`'s unexported `notes` key (`--replace-notes` overwrites it instead) and rendered
into the Notes column of `docs/compatibility.md`, so that column accumulates the assessments of
successive widenings; `SupportedRange` records only the conclusion. A consumer asking why a range covers a
given version reads one of those two, not this package.

What a range does and does not promise: the assessment is made against the YAML kure
generates and the deployed tool's CRDs, so `SupportedRange` says that generated YAML applies
across it. It does not say every object a caller builds by hand is admitted across it. A
release inside the range can tighten CRD validation (a new maximum, a stricter URL rule), and
kure's builders let callers assign upstream fields directly, so an object the older release
accepted can be rejected by the newer one. When that happens the widening's note in
`docs/compatibility.md` says so; check it before upgrading across a range boundary.

A range also does not say that every kind kure emits applies at its lower bound. Some kinds
are emitted at an API version the dependency first served later in the range, so their floor
is higher. For example, the `fluxcd` range starts at 2.4, but OCIRepository `v1` needs 2.6 and
Provider/Alert `v1` need 2.10. `SupportedRange`/`Min`/`Max` carry the range only. The per-kind
floors are in the notes, which this API does not export.

A widening can also move `GoVersion`. The release kure widens to may raise the `go`
directive of the dependency's own Go module, and kure's `go.mod` must then declare at least
that version, so the Go toolchain needed to build kure, and any module that requires it, rises
with the range (external-secrets v2.13.0, `go-kure/kure#1057`). The widening's note in
`docs/compatibility.md` records such a raise.

A widening can also come with a `replace`. The release kure widens to may require a
transitive module at a version that does not build with kure's other pins, and kure then holds
that module back with a `replace` in its `go.mod`. Go applies `replace` directives only in the
main module, so a module that requires kure and resolves the same versions needs the same line
in its own `go.mod` (external-secrets v2.14.0 and `k8s.io/kube-openapi`; see
`docs/dependency-updates.md`). The widening's note in `docs/compatibility.md` records such a
requirement.

A widening can also tighten what the cluster accepts without changing a Go type. plugin-barman-cloud v0.16.0 adds two validation rules to its `ObjectStore` CRD, so the API server rejects a combination that the Go types still allow. The widening's note in `docs/compatibility.md` names such a rule.

A widening can also change the Go types a caller writes to. kure's builders hand back upstream
structs, and a module that requires kure builds against at least the dependency version kure
pins, so a release that removes or retypes a field breaks a caller's assignment to it even when
kure's own code uses none of them (gateway-api v1.7.0 reshapes the experimental-channel
`SessionPersistence` and retypes `ForwardBodyConfig.MaxSize`; prometheus-operator v0.95.0
retypes `WebTLSConfig.ClientAuthType` from `*string` to `*ClientAuthType`, and v0.96.0 retypes
`RelabelConfig.Regex` from `string` to `*string`). The widening's note in `docs/compatibility.md`
names such fields.

A widening can also change nothing a caller sees. external-secrets v2.15.0 changes only the comments of its `apis` module, so the widening's note says that and nothing else moves.

A widening can also add optional API that kure neither sets nor emits. flux-operator v0.64.0 adds an optional `FluxInstance` field `spec.cluster.sourceWatcher` and an optional `namespaceSelector` on a `ResourceSetInputProvider` external-artifact selector, each with a validation rule that applies only when the field is set. The Go types gain a pointer field on each of two structs, one new struct (`SourceWatcher`) and two constants. The install inventory is unchanged, and the widening's note in `docs/compatibility.md` says so. flux-operator v0.65.0 adds Go API only, one annotation constant and one helper function for ArtifactGenerator reconciliation, with no CRD change and the same install inventory. flux-operator v0.66.0 adds no API and keeps the same install inventory. For Flux 2.11 and later the operator refuses a `FluxInstance` `spec.spiffe.brokerAPI.endpoint` that is not a `unix:` or `tcp://` URI, which the CRD still admits; kure sets no SPIFFE field. cnpg v1.31.0 adds optional `postgresql.cnpg.io/v1` API and marks three fields deprecated (`ClusterSpec.minSyncReplicas`, `ClusterSpec.maxSyncReplicas` and `PostgresConfiguration.syncReplicaElectionConstraint`, for removal in CNPG 1.33.0); kure sets none of them, and the maturity tables in `pkg/kubernetes` list the three as deprecated.

An MVS-floor entry (`FloorModule != ""`) moves on a different trigger: its pin tracks
whichever version `floor_module` itself currently requires, tag or pseudo-version, whether
or not that's kure's own dependency bump (see `docs/dependency-updates.md`'s "MVS-floor
dependencies" section for why there is no independent range to gate there).

The `kustomize` entry is not a deployed tool's range either. Kustomize runs inside
kustomize-controller, so its `SupportedRange` names the kustomize library line kure builds
and tests the Kustomizations it writes with, in the `sigs.k8s.io/kustomize/api` module's own
terms (`0.21` is kustomize v5.8). It holds only the line kustomize-controller pins, and moves only
when that pin moves. kure reaches that version through `replace` directives in its `go.mod`,
which apply to kure alone: a module that requires kure resolves the version minimum-version
selection picks unless it carries the same directives (`docs/dependency-updates.md`,
"Kustomize").

A new entry can start at a single minor. The `mariadb-operator` range is `26.10`, the minor
kure pins, because no other release has been checked against the YAML kure generates. `Min`
and `Max` are then the same version, and the range widens like any other, through
`sync-versions.sh widen`, once a later release has been assessed: `garage-operator` started
at `0.9` and is `0.9 - 0.10` since v0.10.0 was assessed.

## Regenerating

Never edit `versions_gen.go` by hand:

```bash
mise run versions:generate    # ./scripts/sync-versions.sh generate
mise run versions:check       # fails if the committed file has drifted (also run in CI)
```

Removing an `infrastructure` key an external consumer looks up is a breaking change for them even
though no Go signature moved — see the organization API stability contract before doing it.
