# VictoriaMetrics operator types

Package `v1beta1` (internal to `pkg/oam`) holds launcher's copy of the spec types of the
VictoriaMetrics operator's `operator.victoriametrics.com/v1beta1` kinds that the `vm-*` kind
components decode into (go-kure/launcher#1820). Today it carries `VMSingleSpec`, `VMAgentSpec`
and `VMAlertSpec` and everything those types reach, from operator v0.76.0 (Apache-2.0, as this
repository).

launcher does not import the operator's API module. Adding it to `go.mod` adds 25 modules and
316 compiled packages to the build, measured against the module graph and `./...` of launcher
at the time: the VictoriaMetrics monorepo, the AWS SDK, OpenTelemetry exporters, a Kafka
client. The module also carries no defaulting code. So the types are copied, and a test keeps
the copy true.

## What is copied, and what is not

- The struct and named types of each kind's spec, with their json tags, names unchanged, and
  the `UnmarshalJSON` and `MarshalJSON` methods that change how a value reads
  (`StringOrArray`, `TLSConfig`, `RelabelConfig`, `BytesString`), `RelabelConfig`'s with one
  change: it refuses an unknown key, where the operator's drops it, because `encoding/json` applies
  the strict decoder of the caller to no type that has its own method (`TLSConfig`'s already
  refuses one); `StringOrArray`'s returns on a null, which reads as absent, where the operator's
  panics; `BytesString`'s returns on a null, where the operator's writes `"0"`. Doc comments,
  validation and defaulting methods, status, and fields tagged `json:"-"` are left out.
- The operator's predicates the build reads (`reloader.go`): whether it starts a config reloader
  (`HasConfigReloader`) and whether it creates a ClusterRole (`CreatesClusterRBAC`), on the spec.
- The types of Kubernetes (`corev1`, `metav1`, `networkingv1`) are the ones launcher already
  imports, not copies.
- `Image.Reference` (`image.go`) is the operator's, because the registry and image-level
  checks must read the string the kubelet will pull.
- `EmbeddedVPA` (`vpa.go`) is held as opaque JSON: its fields are the VerticalPodAutoscaler
  API, which launcher does not link.
- `VMSingle`, `VMAgent` and `VMAlert` (`object.go`) are the objects: identity, metadata and
  spec, with a JSON deep copy because the generated ones are not copied.

## What keeps the copy true

`TestTypesMatchCRD` reads each kind's CRD from `testdata/`, one document of the release's
`crd.yaml` split with `yq` and pinned by digest (`TestCRDFilesArePinned`), and holds the
json paths of the spec type to the property paths of the CRD in both directions, with the
same JSON kind at each. The CRD leaves some nodes open (it preserves unknown fields and lists
none below): the test states them per kind, so one the CRD opens or closes at a version bump
fails it.

To add a kind, extract the closure of its spec type from the operator's source (the closure of
the types, the JSON methods, no comments), add its CRD file and digest to the table in
`crd_test.go`, and fix what the test names. To move to another release, take that release's
`crd.yaml` (its digest is on the release page), split the files again, copy the types again, and
repeat the audit of the operator's defaulting code for every kind.

```sh
yq 'select(.metadata.name == "vmsingles.operator.victoriametrics.com")' crd.yaml > testdata/vmsingles.crd.yaml
```

The release is `https://github.com/VictoriaMetrics/operator/releases/download/v0.76.0/crd.yaml`
(6101924 bytes, sha256 `9362fcf82df73584aa6d97651090be324475345e8e48495eedf810557f00af84`).
