# Kure Agent Instructions

This document provides comprehensive guidance for AI agents working on the Kure codebase.

## Project Overview

Kure is a Go library for programmatically building Kubernetes resources used by GitOps tools (Flux, cert-manager, MetalLB, External Secrets). The library emphasizes strongly-typed object construction over templating engines.

### Technology Stack

- **Language**: Go (see `go.mod` / [`docs/compatibility.md`](docs/compatibility.md) for the exact version)
- **Core Dependencies**: Kubernetes APIs, Flux, cert-manager, MetalLB and more — see the generated [`docs/compatibility.md`](docs/compatibility.md) for exact build versions (do not hardcode versions here; they drift)
- **Testing**: unit, example and golden-fixture tests in every package (`make test`)
- **Build System**: Comprehensive Makefile (`make help` lists the targets), mise for cross-repo consistency

### Architecture

- **Domain Model**: Hierarchical structure (Cluster → Node → Bundle → Application)
- **Builder Pattern**: Constructor functions (`Create*`) and helpers (`Add*`, `Set*`)
- **GitOps Agnostic**: Supports both Flux and ArgoCD workflows
- **No Templating**: Uses typed builders instead of string templates

## Repository Structure

```
kure/
├── pkg/
│   ├── errors/       # Error handling (use in app code instead of fmt.Errorf)
│   ├── gvk/          # GVK registry and typed wrappers
│   ├── io/           # YAML serialization
│   ├── kubernetes/   # Kubernetes builders (one sub-package per CRD family)
│   ├── logger/       # Logging (use this for all logging)
│   ├── manifest/     # Parse and resolve manifests
│   ├── stack/        # Core domain model
│   │   ├── argocd/   # ArgoCD workflow
│   │   ├── fluxcd/   # FluxCD workflow
│   │   ├── helm/     # Helm chart rendering
│   │   ├── layout/   # Manifest organization
│   │   └── stacktest/ # Conformance helpers for ApplicationConfig tests
│   └── versions/     # Machine-readable ranges of deployed tool versions
├── internal/         # Library-internal and test-support packages (see ARCHITECTURE.md)
├── examples/         # Sample configurations
├── docs/             # Documentation
├── .claude/          # Claude Code configuration
├── mise.toml         # Tool versions and tasks
├── Makefile          # Build system
├── AGENTS.md         # This file
└── DEVELOPMENT.md    # Development workflow guide
```

## Development Workflow

### Setup

```bash
# Install tools via mise
mise install

# Run tests
mise run test
# or: make test
```

### Testing

```bash
# Run all tests
make test

# Run one package with verbose output
go test -v ./pkg/errors/

# Run tests with coverage
make test-coverage

# Run race detection tests
make test-race

# Quick test (short tests only)
make test-short

# Run integration tests
make test-integration
```

#### Coverage Thresholds

- **CI gate (enforced):** 90% total **and** ≥90% for every package outside `examples/` — the
  `Coverage Check` job fails on either (`scripts/check-coverage.sh`, `THRESHOLD` and `PKG_THRESHOLD`)
- **Target:** 95% total — the working standard above the gate
- Run the same gate locally: `mise run check-coverage` (the tests of every package with coverage,
  then the script; part of `mise run verify`). When the total passes, it names each package below the
  threshold. The local profile is taken without `-race`, which CI's has

### Code Quality

```bash
# Run linting
make lint

# Format code
make fmt

# Run static analysis
make vet

# Run all quality checks
make precommit

# Run the faster linters only
make lint-fast
```

### Pre-commit Workflow

Before committing changes:

```bash
# Quick check
make check

# Or comprehensive pre-commit
make precommit
```

## Git Workflow

- **`main` is protected** — never commit directly to `main`
- Always create a feature branch from `main` before making changes:
  ```bash
  git checkout -b <type>/<description> main
  ```
- **Branch prefixes**: `feat/`, `fix/`, `docs/`, `chore/`
- **Required CI checks** that must pass: `lint`, `test`, `build`, `pr-review / AI Code Review`
- **Merge queue**: merging goes through a GitHub merge queue (rebase method) that rebases and tests the merged result before landing — no manual rebasing needed
- **No approving review** is required (`required_approving_review_count: 0`; the ruleset's extra approval for unattributed Copilot pull requests only raises a non-zero count, so it has no effect here)
- **Linear history** enforced — rebase only, no merge commits
- **All conversations** must be resolved before merge
- Use `gh pr create` to open pull requests
- PR template: `.github/PULL_REQUEST_TEMPLATE.md`

## Code Conventions

### Function Naming

- **Constructors**: `Create<ResourceType>()`
- **Adders**: `Add<ResourceType><Field>()`
- **Setters**: `Set<ResourceType><Field>()`
- **Helpers**: Descriptive names for utilities

### Error Handling

Always use `github.com/go-kure/kure/pkg/errors` in application code — never call `fmt.Errorf` directly outside of `pkg/errors` itself. The `pkg/errors` package wraps `fmt.Errorf` internally; this is correct and expected.

<!-- doc-example:excerpt a list of alternative return statements, one per errors function, not code that runs in sequence -->
```go
import "github.com/go-kure/kure/pkg/errors"

// Preferred: use the errors package
return errors.Wrap(err, "context about what failed")
return errors.Wrapf(err, "failed to process %s", name)
return errors.New("description of error")
return errors.Errorf("invalid value: %s", val)

// Discouraged: raw fmt.Errorf in application code
// return fmt.Errorf("context: %w", err)   // use errors.Wrap instead
// return fmt.Errorf("invalid value: %s", val) // use errors.Errorf instead
```

### Logging

Always use pkg/logger for logging. The package has no package-level log functions: take a
`logger.Logger` from `logger.Default()` (stderr, timestamped, Debug dropped) or `logger.New`, and
its methods format printf-style. This block is `ExampleNew` in `pkg/logger`, which `go test` runs:

<!-- doc-example: pkg/logger ExampleNew -->
```go
// logger.Default() writes to stderr with a timestamp and drops Debug; these
// options log every level to stdout without one.
log := logger.New(logger.Options{Output: os.Stdout, Level: logger.LevelDebug})
log.Info("loading package: %s", "/path/to/package")
log.Error("failed to parse %s: %v", "config.yaml", errors.New("unexpected end of stream"))
log.Debug("parsed %d resources", 3)

// No-op logger for quiet mode
log = logger.Noop()
log.Info("discarded")
```
<!-- doc-example:end -->

### Testing Patterns

<!-- doc-example:excerpt a test template: <ResourceType> is a placeholder for the kind under test -->
```go
func TestCreate<ResourceType>(t *testing.T) {
    obj := Create<ResourceType>("test", "default")
    if obj == nil {
        t.Fatal("expected non-nil object")
    }
    // Validate required fields...
}

func Test<ResourceType>Helpers(t *testing.T) {
    obj := Create<ResourceType>("test", "default")
    // Test all helper functions...
}
```

### Documentation

- Add package documentation in `doc.go` files
- Use GoDoc conventions for function comments
- Include examples in function documentation

## Adding Support for a New Kind

You do not write a constructor. Register the kind's scheme and the constructor is generated.

1. Add the module's `AddToScheme` to `pkg/kubernetes/scheme.go`; a family kure does not yet cover
   also needs its subpackage and a `packageRoutes` row
2. Regenerate: `mise run builders:generate` (or `make gen-builders`) — the wrapper lands in that
   package's `zz_generated_create.go`
3. Add sugar only where the write falls into one of the three admitted classes (append/map insert,
   pointer or nil-init, named composite). Everything else is the caller's field assignment
4. Test the constructed object whole — `reflect.DeepEqual` against an object carrying GVK, name and
   (for a namespaced kind) namespace, so "identity and nothing else" is actually asserted
5. Update the family README **and** every guide the reverse mapping lists for it, per the rule
   below — the doc gate only demands one of them, but the rule is both, and a newly generated
   constructor is never a trivial change to the gate

Full procedure, with the scope-derivation failure modes: [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)
§ Developer Guidelines. The normative contract is [`pkg/kubernetes/README.md`](pkg/kubernetes/README.md).

## Security Considerations

### Secret Management

- **Never hardcode secrets** in builders
- Always reference secrets through Kubernetes Secret objects
- Use `SecretKeySelector` and `LocalObjectReference` patterns

<!-- doc-example: pkg/kubernetes/certmanager Example_agentsSecretKeySelector -->
```go
key := cmmeta.SecretKeySelector{
    LocalObjectReference: cmmeta.LocalObjectReference{Name: "secret-name"},
    Key:                  "key-name",
}
fmt.Println(key.Name, key.Key)
```
<!-- doc-example:end -->

### RBAC

- Always use least-privilege principles
- Provide granular role and binding builders
- Test RBAC configurations thoroughly

## Consumer Compatibility

Kure is an upstream library with external consumers. Keep the dependency direction one-way:
consumers may depend on Kure, while Kure must describe integration needs through generic public
contracts rather than consumer-specific types, identifiers, or documentation.

### Before Modifying Public APIs

1. Follow the organization API stability contract.
2. Keep interfaces stable when possible.
3. Describe requirements in terms of reusable library capabilities.
4. Coordinate breaking migrations in each consuming repository.

## Integration Patterns

The Go blocks in this section and in [Fluent Builders](#fluent-builders) are the bodies of
`Example` functions that `go test` runs, generated from them by `scripts/gen-doc-examples.sh`:
`Example_agentsFlux` (`pkg/kubernetes/fluxcd`, importing `kustv1`
`github.com/fluxcd/kustomize-controller/api/v1`), `Example_agentsWorkflow` (`pkg/stack/argocd`),
`Example_agentsLayout` (`pkg/stack/layout`) and `ExampleNewClusterBuilder` (`pkg/stack`). The
Secret Management block above is `Example_agentsSecretKeySelector` (`pkg/kubernetes/certmanager`,
importing `cmmeta` `github.com/cert-manager/cert-manager/pkg/apis/meta/v1`). `cluster` comes from
the package's `exampleCluster()` test helper — one node, one bundle, and in the layout package
two applications that each emit a ConfigMap — and `myConfig` is `pkg/stack`'s test
`ApplicationConfig`.

### Flux Integration

<!-- doc-example: pkg/kubernetes/fluxcd Example_agentsFlux -->
```go
ks := fluxcd.CreateKustomization("app", "default")
ks.Spec.Path = "./manifests"
ks.Spec.SourceRef = kustv1.CrossNamespaceSourceReference{
    Kind: "GitRepository",
    Name: "repo",
}
fmt.Println(ks.Spec.Path, ks.Spec.SourceRef.Kind+"/"+ks.Spec.SourceRef.Name)
```
<!-- doc-example:end -->

### ArgoCD Integration

<!-- doc-example: pkg/stack/argocd Example_agentsWorkflow -->
```go
cluster := exampleCluster()

// The provider registers itself from its init, so the package has to be
// imported: import _ "github.com/go-kure/kure/pkg/stack/argocd"
wf, err := stack.NewWorkflow("argocd")
if err != nil {
    panic(err)
}
// Application paths are the directories WalkCluster writes with the rules
// you pass, so pass the ones you write the tree with.
apps, err := wf.GenerateFromCluster(cluster, layout.DefaultLayoutRules())
if err != nil {
    panic(err)
}
fmt.Println(len(apps), apps[0].GetObjectKind().GroupVersionKind().Kind, apps[0].GetName())
```
<!-- doc-example:end -->

### Layout Generation

<!-- doc-example: pkg/stack/layout Example_agentsLayout -->
```go
cluster := exampleCluster()

rules := layout.LayoutRules{
    BundleGrouping:      layout.GroupFlat,
    ApplicationGrouping: layout.GroupFlat,
}
ml, err := layout.WalkCluster(cluster, rules)
if err != nil {
    panic(err)
}
// The root node's layout renders no bundle: bundle "web" has the directory
// inside it.
unit := ml.OriginUnit()
fmt.Println(ml.FullRepoPath(), len(ml.Resources))
fmt.Println(unit.FullRepoPath(), len(unit.Resources))
```
<!-- doc-example:end -->

See [OCI Artifact Layout](https://github.com/go-kure/.github/blob/main/docs/design/oci-layout.md)
for the directory structure and naming conventions that `ManifestLayout` and `WriteToTar` enforce.

## Fluent Builders

Kure provides fluent builders for ergonomic configuration:

<!-- doc-example: pkg/stack ExampleNewClusterBuilder -->
```go
appConfig := &myConfig{Port: 9090}

cluster, err := stack.NewClusterBuilder("production").
    WithNode("infrastructure").
    WithBundle("monitoring").
    WithApplication("prometheus", appConfig).
    End().
    End().
    Build()
if err != nil {
    panic(err)
}
fmt.Println(cluster.Name, cluster.Node.Name, cluster.Node.Bundle.Name)
```
<!-- doc-example:end -->

Fluent builders follow an immutable pattern - each `With*` method returns a new builder instance.

## Troubleshooting

### Common Issues

1. **Import Errors**: Check `go.mod` for correct versions
2. **Test Failures**: Ensure all required fields are set in constructors
3. **Layout Issues**: Verify LayoutRules configuration
4. **Doc Check Failures**: Run `make check-docs` (API references, site self-links, doc examples) and `mise run site:check` (code-to-docs mapping)
5. **golangci-lint version mismatch**: If lint fails with "Go language version used to build golangci-lint is lower than the targeted Go version", bump the version in `mise.toml` and run `scripts/sync-tool-versions.sh` to propagate it to `Makefile`, `.github/workflows/ci.yml` and `docs/github-workflows.md` — `scripts/check-tool-versions.sh` (run during `precommit`) requires all four to match. When bumping Go, always check that golangci-lint is built with a compatible Go version.
6. **Stale GOPATH binaries shadowing mise**: The `lint` target prepends `GOPATH/bin` to PATH so the golangci-lint version it just verified or reinstalled against `GOLANGCI_LINT_VERSION` is always the one that runs, even when a differently-versioned binary (e.g. mise-managed) is earlier on `PATH`. If you see unexpected tool versions elsewhere, check `which <tool>` vs `mise which <tool>`.

### Debugging Tips

- Check test output for validation errors
- Verify Kubernetes API versions in dependencies

## Dependencies

### Core Dependencies

- Kubernetes client libraries
- Flux controller APIs
- cert-manager
- External Secrets
- MetalLB
- controller-runtime for Kubernetes integration

Exact build versions and supported ranges live in the generated
[`docs/compatibility.md`](docs/compatibility.md) (sourced from `go.mod` + `versions.yaml`) —
never hardcode them here.

### Version Management

- Go version pinned via mise.toml
- Use `go mod tidy` to clean dependencies
- Pin specific versions for stability

## Documentation Synchronization

**Documentation sync is mandatory and CI-enforced.** This repo follows the go-kure
organization documentation-sync standard (`go-kure/.github` → `docs/standards.md`).

### Single source of truth

`site/docs-map.yaml` is the normative map of code→docs. Every public package appears
there exactly once (`mount:` to publish, or `mounted: false` + `reason:`). The site
mounts, the AGENTS reverse-mapping table below, and the `api-reference/_index.md` nav
are all generated from or validated against it — **never hand-edit them**. To change
what's published, edit `docs-map.yaml` and run `bash site/scripts/gen-docs-tables.sh`.

### Rule

**Code and documentation changes must be in the same PR.** If you change a package,
update its `README.md` (and any guides listed in the reverse mapping) in the same PR.
Removing/renaming a package or symbol must repoint every reference; a 404 in the
rendered site is a CI failure.

### Enforcement

CI runs the canonical scripts from `go-kure/.github` via composite actions (`check-doc-sync`,
`check-links`, `check-doc-gate` under `.github/actions/`); kure no longer vendors its own copies.
`mise run site:check` reads the canonical `check-doc-sync.sh` from the sibling `../dot-github`
checkout for local use.

- `check-doc-sync` — every public package is mapped; READMEs and mount targets exist;
  generated tables are current (blocking, `docs-build` job).
- `check-links` — all internal links resolve in a root-relative Hugo build of the site
  (lychee, blocking, `docs-build` job). It skips every `http(s)` URL, so link to another
  site page with a version-relative path (`/api-reference/kubernetes-builders/`), never
  `https://www.gokure.dev/kure/...`: the release root is rebuilt only by a `set_latest=true` deploy and
  lacks newer pages. Text also read on GitHub (`CHANGELOG.md`, `cliff.toml`) uses the dev
  slot, `https://www.gokure.dev/kure/dev/...`. Kure-local `scripts/check-site-self-links.sh`
  enforces this, and rejects a dev-slot link from any other page (blocking, `docs-build`
  job; `mise run site:check-self-links`).
- `check-doc-gate` — a mapped package's source change must touch its mapped docs
  (the `doc-gate` job). Bypass with the maintainer-restricted `docs-skip` label (adding it
  starts no run: re-run the failed jobs once the run has ended), or
  automatically for a generated-table row whose only change is a provenance field
  (`ModuleVersion` — pure version churn from a dependency bump); adding, removing, or
  re-scoping a kind is not exempt.
- `scripts/gen-doc-examples.sh --check` — on every documentation page, every
  ```` ```go ```` block is generated from an `Example` function in a test file of the
  package it demonstrates (between `<!-- doc-example: <pkgdir> <ExampleName> -->` and
  `<!-- doc-example:end -->`), or sits directly under
  `<!-- doc-example:excerpt <reason> -->`. To change such a block, edit the `Example` and run
  `scripts/gen-doc-examples.sh`. A new Markdown page goes into the script's `ENABLED_PAGES`
  (or `EXEMPT_PAGES`, with its reason); `--check` fails until it is listed (blocking,
  `docs-build` job; `mise run site:check-doc-examples`).

### Cross-cutting guides

Hand-authored guides in `site/content/guides/` describe multi-package workflows; use
the reverse mapping table below to know which to review. Full Go API reference lives
on pkg.go.dev.

### Reverse Mapping: Code to Docs

This table is generated from `site/docs-map.yaml`. Do not edit it by hand — edit
the map and run `bash site/scripts/gen-docs-tables.sh`.

<!-- BEGIN GENERATED: reverse-mapping (source: site/docs-map.yaml) -->
| Package Changed | Auto-Synced (README) | Guides to Review |
|-----------------|---------------------|------------------|
| `pkg/stack/` | `api-reference/stack` | `guides/flux-workflow`, `concepts/domain-model` |
| `pkg/stack/stacktest/` | `api-reference/stacktest` | `concepts/domain-model` |
| `pkg/stack/fluxcd/` | `api-reference/flux-engine` | `guides/flux-workflow`, `guides/flux-layout-rules`, `guides/flux-umbrella-bundles`, `guides/flux-augmenters-and-delivery`, `guides/flux-bootstrap` |
| `pkg/stack/layout/` | `api-reference/layout` | `guides/flux-workflow`, `guides/flux-layout-rules` |
| `pkg/io/` | `api-reference/io` | `guides/library-usage` |
| `pkg/manifest/` | `api-reference/manifest` | `guides/library-usage` |
| `pkg/kubernetes/` | `api-reference/kubernetes-builders` | `guides/library-usage` |
| `pkg/kubernetes/certmanager/` | `api-reference/certmanager-builders` | `guides/library-usage` |
| `pkg/kubernetes/cilium/` | `api-reference/cilium-builders` | `guides/library-usage` |
| `pkg/kubernetes/cnpg/` | `api-reference/cnpg-builders` | `guides/library-usage` |
| `pkg/kubernetes/externalsecrets/` | `api-reference/externalsecrets-builders` | `guides/library-usage` |
| `pkg/kubernetes/fluxcd/` | `api-reference/fluxcd-builders` | `guides/library-usage` |
| `pkg/kubernetes/metallb/` | `api-reference/metallb-builders` | `guides/library-usage` |
| `pkg/kubernetes/prometheus/` | `api-reference/prometheus-builders` | `guides/library-usage` |
| `pkg/kubernetes/volsync/` | `api-reference/volsync-builders` | `guides/library-usage` |
| `pkg/kubernetes/mariadb/` | `api-reference/mariadb-builders` | `guides/library-usage` |
| `pkg/kubernetes/victoriametrics/` | `api-reference/victoriametrics-builders` | `guides/library-usage` |
| `pkg/kubernetes/garage/` | `api-reference/garage-builders` | `guides/library-usage` |
| `pkg/errors/` | `api-reference/errors` | — |
| `pkg/logger/` | `api-reference/logger` | — |
| `pkg/versions/` | `api-reference/versions` | — |
| `.github/workflows/` | — | `contributing/github-workflows`, `contributing/shared-workflows`, `contributing/releasing` |
| `go.mod` / `versions.yaml` | — | `docs/dependency-updates`, `docs/compatibility` |
| `scripts/gen-versions-toml.sh` | — | `contributing/github-workflows` |
<!-- END GENERATED: reverse-mapping -->

## Implementation Workflow

When implementing a GitHub issue, follow this checklist in order:

1. **Branch** — create a feature branch from latest `main` before writing any code.
2. **Validate the issue** — compare the issue description against project standards (naming conventions, error handling, package placement). Question anything that conflicts before implementing.
3. **Implement with tests** — write or update tests next to every new or changed function.
4. **Update documentation** — update package READMEs, the reverse-mapping table, and any affected guides in the same changeset.
5. **Run all checks** — execute `make precommit` and fix any failures. When all checks pass, stop and ask for a user review.
6. **Iterate on review feedback** — address every comment, then return to step 5.
7. **Verify the diff** — before committing, review the full working-tree diff. If there are more changes than expected, ask the user what should be committed.
8. **Commit, push, PR** — commit with a conventional-commit message, push, and open a PR with `gh pr create`.

## Agent gates (A1–A7)

Process rules for AI agents (Claude Code, Codex, and any other). They constrain *how* work is
done and are independent of any particular tool, harness or machine — everything below is
checkable from a clone of this repository.

| Gate | Rule | Relation to the workflow above |
|---|---|---|
| **A1** | Every factual claim in a plan or review carries a `file:line` actually read this session; anything uncitable goes in an explicit `ASSUMPTIONS` list. Recompute every number from source. Never cite your own uncommitted change as evidence of existing convention — check the base branch. | Sharpens step 2 — validate the issue against real code, not against its own description |
| **A2** | Destructive operations require a *proven* dry-run, not an asserted one: print the exact command, then show the dry-run ran and what it output. A tool *accepting* `--dry-run` is not proof it honoured it. If it cannot be proven, say so and stop. | Rarely applies here (no live cluster in this repo's own scope), but binds any tooling change that touches one |
| **A3** | "Stop" / "wait" means make no further edits and no further tool calls. One-line acknowledgement only. | Step 5 already stops for review — honour it literally |
| **A4** | No merge-ready claim without per-item evidence. For kure: `mise run verify` (tidy, lint, test, coverage, pin parity, generated builders, offline docs checks) or `make precommit` (no coverage check), plus code-and-docs in the same PR per `docs/standards.md`. | Step 5, with output quoted rather than asserted |
| **A5** | Re-read your own diff for the recurring defect classes: `t.Cleanup` LIFO ordering, `$?` misuse around `if ! cmd`, partial `sed` block removals, cross-test contamination from undisposed resources, and a generated doc table (`site:gen`) left stale against `docs-map.yaml` after a package changes. | Step 7, with a named checklist instead of a general look |
| **A6** | Any time you touch a changeset with an open PR, check for new comments or reviews since you last looked, before calling a round done. Enumerate every review thread, not just the top-level review list — a forge can carry several independent reviews over time, and an inline thread carries separate resolved/unresolved state from the review it belongs to. Per comment: push a fix commit, or state why not — silence is not a response. Mark the thread resolved once addressed. | Sharpens step 6 — "iterate on review feedback" means every thread, checked again immediately before declaring the round done, not just what was open the first time you looked |
| **A7** | No bare internal identifier (gate ID, plan step, finding, round, run ID) in a plan, review, or comment without a short subject on first use. Every issue/PR reference is the full project path plus its sigil (`owner/repo#123`), never a bare number — except inside a comment posted on that same forge project, where the surrounding page already supplies the repo. **In this repo**, per the No Downstream References standard (`docs/standards.md`), a reference to any of the forbidden downstream repo names is never qualified even to resolve ambiguity — the qualified form is still a forbidden term. Reword to a generic functional reason and drop the number instead. | Applies wherever the workflow above cites an issue or PR — step 2's issue review through step 6's feedback thread |

## Organization Resources

The go-kure org governance, design documents, and community files are maintained in
[go-kure/.github](https://github.com/go-kure/.github).

- **Design documents** (`docs/design/`):
  - [OCI Artifact Layout](https://github.com/go-kure/.github/blob/main/docs/design/oci-layout.md) — layout tree conventions, layer structure
  - [API Stability Contract](https://github.com/go-kure/.github/blob/main/docs/design/api-stability.md) — versioning, pkg/ vs internal/, deprecation policy
  - [Package Structure](https://github.com/go-kure/.github/blob/main/docs/design/package-structure.md) — kure + launcher organization
  - [OAM Runtime](https://github.com/go-kure/.github/blob/main/docs/design/oam-runtime.md) — kurel design
- **Standards**: [docs/standards.md](https://github.com/go-kure/.github/blob/main/docs/standards.md)
- **Contributing**: [CONTRIBUTING.md](https://github.com/go-kure/.github/blob/main/CONTRIBUTING.md)
- **Reusable workflows**: release (`release.yml`, `release-publish.yml`, `release-state.yml`), pr-review, claude — all
  hosted in go-kure/.github. Releasing: `docs/releasing.md`, vendored from go-kure/.github's
  `standards/release-process.md` by `scripts/vendor-guard.sh` — edit it there, never here. Shared
  workflow behaviour: `docs/shared-workflows.md`, vendored from go-kure/.github's
  `standards/github-workflows.md` by the same script — edit it there, never here

## Questions?

Refer to:
1. `DEVELOPMENT.md` - Detailed development workflow
2. `docs/dependency-updates.md` - Dependency upgrade procedures
3. The organization API stability and package-structure design documents
