# VictoriaMetrics operator types

Package `v1beta1` holds kure's copy of the spec types of the VictoriaMetrics operator's
`operator.victoriametrics.com/v1beta1` kinds that start pods (`VMSingle`, `VMAgent`, `VMAlert`,
`VMAlertmanager`, `VMAuth` and `VMCluster`) and of `VMAlertmanagerConfig`, the configuration a
`VMAlertmanager` reads, with everything their specs reach, from operator v0.76.0 (Apache-2.0, as
this repository). `AddToScheme` (`register.go`) registers these kinds; kure's scheme calls it,
and the constructors are in the parent package, `pkg/kubernetes/victoriametrics`.

kure does not import the operator's API module: it pulls the whole VictoriaMetrics tree, with
the dependencies that tree needs, into the build of every consumer of kure. The module also
carries no defaulting code. So the types are copied, and a test keeps the copy true. The copy
imports nothing kure does not already require.

## What is copied, and what is not

- The struct and named types of each kind's spec, with their json tags, names unchanged, and
  the `UnmarshalJSON` and `MarshalJSON` methods that change how a value reads
  (`StringOrArray`, `TLSConfig`, `RelabelConfig`, `BytesString`), `RelabelConfig`'s with one
  change: it refuses an unknown key, where the operator's drops it, because `encoding/json` applies
  the strict decoder of the caller to no type that has its own method (`TLSConfig`'s already
  refuses one); `StringOrArray`'s returns on a null, which reads as absent, where the operator's
  panics; `BytesString`'s returns on a null, where the operator's writes `"0"`, and its `MarshalJSON`
writes `null` for an empty value, where the operator's returns no bytes, which `encoding/json`
refuses (a set pointer to `""` broke the encoding of the whole object). Doc comments,
  validation and defaulting methods, status, and fields tagged `json:"-"` are left out.
  `HTTPConfig`'s `UnmarshalJSON`, which already refuses an unknown key, is copied as it stands.
- The operator's predicates on the spec (`reloader.go`): whether it starts a config reloader
  (`HasConfigReloader`: `VMSingle`, `VMAgent`, `VMAlert`, `VMAlertmanager` and `VMAuth`) and
  whether it creates a ClusterRole (`CreatesClusterRBAC`: `VMSingle` and `VMAgent`; the operator
  creates none for the others). `VMAuth`'s reads `configSecret` as the operator does after it
  has turned it into `externalConfig.secretRef`.
- The types of Kubernetes and of the Gateway API are the ones kure already imports, not copies.
- `Image.Reference` (`image.go`) is the operator's, because a check of the registry or the image
  must read the string the kubelet will pull.
- `EmbeddedVPA` (`vpa.go`) is held as opaque JSON: its fields are the VerticalPodAutoscaler
  API, which kure does not link.
- The objects (`object.go`): identity, metadata and spec. Each carries the operator's
  `+kubebuilder:resource` marker, which is where kure's generator reads its scope, where the
  operator's type has one; `VMAlertmanagerConfig` and `VMAuth` have none, and their scope is
  read from the CRD in `crds/`. There are no list types and no status.
- The operator's `DeepCopyInto` and `DeepCopy` functions of every copied type (`deepcopy.go`),
  from its `zz_generated.deepcopy.go`, trimmed to these types. A copy is structural: it keeps
  every field as it is and runs none of the decoders above.

## What keeps the copy true

`TestTypesMatchCRD` reads each kind's CRD from `crds/`, one document of the release's
`crd.yaml` split with `yq` and pinned by digest (`TestCRDFilesArePinned`), and holds the
json paths of the spec type to the property paths of the CRD in both directions, with the
same JSON kind at each. The CRD leaves some nodes open (it preserves unknown fields there, and
may still list some): the test states, per kind, the open nodes below which the types go further
than the CRD lists, so one the CRD opens or closes at a version bump fails it. Where the spec
itself is open (`VMAuth`), the test also states the spec fields the CRD does not list. The same
CRD files back kure's schema validation of built objects in tests (`internal/kuretest`); they
sit in `crds/` and not `testdata/` because kure's CRD reader skips a `testdata` directory.

Two paths are not compared: `vpa`, held as opaque JSON, and the items of `VMCluster`
`vmselect.claimTemplates`. The latter is a gap in the operator's CRD at v0.76.0: the item is a
bare object that lists no property and preserves none, so the API server drops what is set there,
though the operator's type, and this copy, holds a whole claim.

## Values the operator overrides

The operator changes these when it reconciles an object (file and line in the operator repository
at v0.76.0); the types carry what a caller writes, and kure applies none of them:

- `VMCluster` `vmstorage.preStopSleepSeconds` is discarded
  (`internal/controller/operator/factory/build/defaults.go:555`).
- `VMCluster` `requestsLoadBalancer.spec.serviceSpec.useAsDefault` is forced to `true`
  (the same file, lines 523 to 525).
- `VMAuth` `configSecret` becomes `externalConfig.secretRef` with the key `config.yaml` (the same
  file, lines 318 to 326).

To add a kind, extract the closure of its spec type from the operator's source (the closure of
the types, the JSON methods, no comments), add its object to `object.go` and `register.go`, its
CRD file and digest to the table in `crd_test.go` and to `crds/SOURCE`, and fix what the test
names; copy the operator's deep-copy functions of the new types into `deepcopy.go` and add the
types to `copiedTypes` in `deepcopy_all_test.go`, which fails on a field a copy misses or shares.
To move to another release, take that release's `crd.yaml` (its digest is on the release
page), split the files again, copy the types and their deep-copy functions again, and repeat the
audit of the operator's defaulting code for every kind (`VMSingle`, `VMAgent`, `VMAlert`,
`VMAlertmanager`, `VMAlertmanagerConfig`, `VMAuth` and `VMCluster`): the predicates and the list
of overrides above rest on it.

```sh
yq 'select(.metadata.name == "vmsingles.operator.victoriametrics.com")' crd.yaml > crds/vmsingles.crd.yaml
```

The release is `https://github.com/VictoriaMetrics/operator/releases/download/v0.76.0/crd.yaml`
(6101924 bytes, sha256 `9362fcf82df73584aa6d97651090be324475345e8e48495eedf810557f00af84`).
