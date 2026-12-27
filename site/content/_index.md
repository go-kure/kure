+++
title = "Kure"
type = "home"
+++

**A GitOps domain model and layout engine, on a thin Kubernetes foundation.**

Kure helps platform teams describe a cluster in Go and write it out as plain Kubernetes YAML for GitOps workflows — without Helm templates, runtime controllers, or fragile string-based YAML manipulation.

{{< button href="/getting-started/quickstart/" >}}Get Started{{< /button >}} {{< button href="https://github.com/go-kure/kure" >}}View on GitHub{{< /button >}}

## Why Kure?

Building Kubernetes manifests for GitOps can be challenging:

- **YAML templating** is error-prone and hard to maintain at scale
- **Helm charts** add complexity with their templating language and release lifecycle
- **Raw manifests** lead to duplication and inconsistency across clusters

Kure answers this in three layers. A **domain model** says what a cluster contains. A **layout engine** turns that into a reconcilable directory tree. Underneath both, a deliberately **thin Kubernetes foundation** hands you the upstream Go struct with its identity filled in and then gets out of the way — so what you write is checked by the compiler against the real API types, not against kure's idea of them.

## Quick Example

Go code generates plain Kubernetes YAML — no templates, no runtime. The Go block after the
imports is the body of `Example_siteIndex` in `pkg/kubernetes`, which `go test` runs and checks
against the Example's own `// Output:` comment. The YAML tab reproduces that output by hand; it is
not generated.

{{< tabs >}}
{{% tab title="Go" %}}
<!-- doc-example:excerpt the import block alone, which the example below uses -->
```go
import (
    "os"
    "github.com/go-kure/kure/pkg/io"
    "github.com/go-kure/kure/pkg/kubernetes"
)
```

<!-- doc-example: pkg/kubernetes Example_siteIndex -->
```go
cm := kubernetes.CreateConfigMap("app-config", "default")
kubernetes.AddConfigMapData(cm, "DATABASE_HOST", "postgres.db.svc")
kubernetes.AddConfigMapData(cm, "DATABASE_PORT", "5432")

if err := io.Marshal(os.Stdout, cm); err != nil {
    panic(err)
}
```
<!-- doc-example:end -->
{{% /tab %}}
{{% tab title="YAML Output" %}}
```yaml
apiVersion: v1
data:
  DATABASE_HOST: postgres.db.svc
  DATABASE_PORT: "5432"
kind: ConfigMap
metadata:
  name: app-config
  namespace: default
```
{{% /tab %}}
{{< /tabs >}}

## How It Fits GitOps

```
Go program  →  Kure builders  →  YAML files  →  Git repository  →  FluxCD reconciles
```

Kure is a code-time tool. It runs during your build step, outputs plain YAML, and exits. It has no runtime presence in your cluster.

## Core Model

Kure organises cluster configuration into a four-level hierarchy:

```
Cluster  →  Node  →  Bundle  →  Application
```

| Level | Purpose |
|-------|---------|
| **Cluster** | Root; holds GitOps engine config (Flux or ArgoCD) |
| **Node** | Subdirectory tree; logical grouping of bundles |
| **Bundle** | Deployment unit; maps to a Flux Kustomization or ArgoCD Application |
| **Application** | Individual workload; generates Kubernetes manifests |

See [Domain Model](/concepts/domain-model) for the full reference.

## What Kure Is and Is Not

**Kure is:**
- A domain model and layout engine for GitOps repositories, on a thin Kubernetes foundation
- A compile-time tool — it runs in your build step, not in your cluster
- FluxCD-first for GitOps workflow integration
- Designed to output plain, readable YAML

**Kure is not:**
- A runtime controller or operator
- A wrapper around the Kubernetes API types — the upstream struct is the construction API, and kure adds identity, not a parallel vocabulary
- A package manager by itself
- A replacement for every Helm chart use case
- Required to run inside your target cluster

## Related Projects

Kure is the manifest-generation library. Related tooling:

- **[go-kure/launcher](https://github.com/go-kure/launcher)**: An OAM-native package manager built on kure. Optional: you need it only if you want packages rather than a Go program. "kurel" is the launcher's command-line tool; kure itself ships no CLI. See [how the two models relate](/concepts/#how-the-kure-and-launcher-models-relate). Older kure docs that describe a kurel package system describe a prototype that preceded the launcher.

## Current Status

- **FluxCD** workflow is the primary supported path, with bootstrap generation
- **Argo CD** generates Applications; bootstrap is not implemented
- No stable release yet: the published prereleases and the development docs can both change

The [package status](/concepts/package-status/) page lists every package as supported, limited, consumer-provided, not implemented or proposed.

## Start Here

By task: [Start](/start/) takes you from nothing to a cluster on disk, [Deliver with Flux](/deliver-with-flux/)
turns it into a GitOps repository, and [Reference](/reference/) is for looking things up.

Recommended reading order:

1. [Quickstart](/getting-started/quickstart/) — generate your first Kubernetes manifest
2. [Domain Model](/concepts/domain-model) — understand the Cluster → Node → Bundle → Application hierarchy
3. [Builder Contract](/concepts/builder-contract/) — what a constructor sets, when a helper exists, how to read the maturity table
4. [Using Kure as a Library](/guides/library-usage/) — import paths, creating resources, generating YAML
5. [Generating Flux Manifests](/guides/flux-workflow/) — end-to-end GitOps layout generation
6. [Examples](/examples/) — the cluster-to-disk program and patch samples
7. [API Reference](/api-reference/) — package documentation

## Get Involved

Kure is open source.

- [GitHub Repository](https://github.com/go-kure/kure)
- [Issue Tracker](https://github.com/go-kure/kure/issues)
- [Discussions](https://github.com/go-kure/kure/discussions)
