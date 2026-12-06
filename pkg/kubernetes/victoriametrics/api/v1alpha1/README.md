# VictoriaMetrics operator types, v1alpha1

Package `v1alpha1` holds kure's copy of the spec types of the VictoriaMetrics operator's
`operator.victoriametrics.com/v1alpha1` kinds `VMDistributed` and `VLDistributed`, from operator
v0.76.0 (Apache-2.0, as this repository). Neither starts pods: each composes, per zone, an agent and
a database, and one `VMAuth` in front of them unless `vmauth.enabled` is `false`. `AddToScheme` (`register.go`) registers them; kure's
scheme calls it, and the constructors are in the parent package, `pkg/kubernetes/victoriametrics`.

The copy is made as the [`v1beta1` types](/api-reference/victoriametrics-builders/) are, and for
the same reason: the operator's API module would pull the whole VictoriaMetrics tree into every
consumer's build.

## What is copied

- The struct and named types of each kind's spec, with their json tags, and the constants of the
  backend types and traffic modes. The composed specs (`VMClusterSpec`, `VMSingleSpec`,
  `VMAuthSpec`, `VLClusterSpec`, `VLSingleSpec`) are kure's copies in `api/v1beta1` and `api/v1`.
- One predicate, `CreatesClusterRBAC` on `VMDistributedSpec` (`rbac.go`). It over-approximates:
  false means the operator creates no ClusterRole for any object the `VMDistributed` composes.
  `VLDistributed` has none: no object it composes creates one.
- The objects (`object.go`): identity, metadata and spec, each with the operator's
  `+kubebuilder:resource` marker. There are no list types and no status.
- The operator's deep copies of every copied type (`deepcopy.go`), trimmed to these types.
- The operator's `Validate` rules are not copied.

## What keeps the copy true

`TestTypesMatchCRD` and `TestCRDFilesArePinned` hold each spec type to its CRD in `crds/` and each
CRD file to its digest, and `TestDeepCopyEveryType` the deep copies; the checks are shared with
`v1beta1` and `v1` (`internal/typecopytest`). The paths not compared are `vpa`, held as opaque JSON,
and what the CRDs leave open: the inline `vmauth.spec`, the composed cluster and single specs, whose
types their own packages hold to their own CRDs, and `remoteWrite` in `zoneCommon` and in each zone.
`TestZoneRemoteWriteMatchesAgent` holds each field of the two zone `remoteWrite` types to the
agent's remote write type, which its package holds to its CRD.

## Values the operator overrides

The operator builds each zone's objects from `zoneCommon` with the zone's own settings merged over
it, and sets some values itself; the parent package's README lists them with their file and line
in the operator repository at v0.76.0. kure applies none of them.

A move to another operator release repeats the audit of the operator's code for these two kinds:
the predicate and that list rest on it.
