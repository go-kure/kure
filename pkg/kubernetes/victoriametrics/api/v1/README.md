# VictoriaMetrics operator types, v1

Package `v1` holds kure's copy of the spec types of the VictoriaMetrics operator's
`operator.victoriametrics.com/v1` kinds that start pods: `VLSingle`, `VLAgent`, `VLCluster`,
`VTSingle`, `VTAgent` and `VTCluster`, from operator v0.76.0 (Apache-2.0, as this repository).
`AddToScheme` (`register.go`) registers them; kure's scheme calls it, and the constructors are in
the parent package, `pkg/kubernetes/victoriametrics`.

The copy is made as the [`v1beta1` types](/api-reference/victoriametrics-builders/) are, and for
the same reason: the operator's API module would pull the whole VictoriaMetrics tree into every
consumer's build.

## What is copied

- The struct and named types of each kind's spec, with their json tags. What the operator takes
  from its `v1beta1` package, this package takes from kure's copy of it (`api/v1beta1`).
- `FieldsListString`'s `UnmarshalJSON`, as the operator ships it: it takes a string whose content
  decodes into a list of strings, and refuses any other, an empty string and a JSON `null` value
  included. The strings `"null"` and `"[null]"` decode and are accepted. An unset field is left
  out of an encoding, so what kure builds decodes again.
- One predicate, `CreatesClusterRBAC` on `VLAgentSpec` (`rbac.go`). The operator starts no config
  reloader for any of these kinds, and creates a ClusterRole for `VLAgent` alone.
- The objects (`object.go`): identity, metadata and spec. Each carries the operator's
  `+kubebuilder:resource` marker, which is where kure's generator reads its scope, where the
  operator's type has one; `VLCluster` and `VTCluster` have none, and their scope is read from the
  CRD in `crds/`. There are no list types and no status.
- The operator's deep copies of every copied type (`deepcopy.go`), trimmed to these types.

## What keeps the copy true

`TestTypesMatchCRD` and `TestCRDFilesArePinned` hold each spec type to its CRD in `crds/` and each
CRD file to its digest, and `TestDeepCopyEveryType` the deep copies; the checks are shared with
`v1beta1` (`internal/typecopytest`). The one path not compared is `vpa`, held as opaque JSON.

## Values the operator overrides

The operator changes these when it reconciles an object (file and line in the operator repository
at v0.76.0); the types carry what a caller writes, and kure applies none of them:

- `VLCluster` `vlstorage.preStopSleepSeconds` is discarded
  (`internal/controller/operator/factory/build/defaults.go:782`).
- `VTCluster` `storage.preStopSleepSeconds` is discarded (the same file, line 737).
- `VLCluster` and `VTCluster` `requestsLoadBalancer.spec.serviceSpec.useAsDefault` is forced to
  `true` where `requestsLoadBalancer.enabled` is set and a `serviceSpec` is given (the same file,
  lines 523 to 525).
- All six kinds: where the operator is configured with a container registry
  (`VM_CONTAINERREGISTRY`), an `image.repository` with fewer than two `/`, of each cluster
  component too, is prefixed with that registry (the same file, line 605;
  `internal/controller/operator/factory/build/container.go:263-279`).

A move to another operator release repeats the audit of the operator's defaulting code for these
six kinds: the predicate and the list above rest on it.
