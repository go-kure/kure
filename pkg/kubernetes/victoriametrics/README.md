# VictoriaMetrics Builders - metrics, logs, traces, alerting and access

[![Go Reference](https://pkg.go.dev/badge/github.com/go-kure/kure/pkg/kubernetes/victoriametrics.svg)](https://pkg.go.dev/github.com/go-kure/kure/pkg/kubernetes/victoriametrics)

The `victoriametrics` package provides the generated constructors for the VictoriaMetrics operator's `operator.victoriametrics.com/v1beta1` kinds that start pods (`VMSingle`, `VMAgent`, `VMAlert`, `VMAlertmanager`, `VMAuth` and `VMCluster`) and for `VMAlertmanagerConfig`, the configuration a `VMAlertmanager` reads; and for its `operator.victoriametrics.com/v1` kinds that start pods (`VLSingle`, `VLAgent`, `VLCluster`, `VTSingle`, `VTAgent`, `VTCluster`, `VMAnomaly` and `VMEstimator`); and for its `operator.victoriametrics.com/v1alpha1` kinds `VMDistributed` and `VLDistributed`, which compose those instances across zones. It is the entry point for building those objects in kure.

## Overview

The Go types are kure's own copy of the operator's, at operator v0.76.0, in the subpackages `api/v1beta1`, `api/v1` and `api/v1alpha1` (their READMEs, `pkg/kubernetes/victoriametrics/api/v1beta1/README.md` and the `README.md` of `api/v1` and `api/v1alpha1` beside it, say what is copied and what is not). kure does not import the operator's API module, because that module pulls the whole VictoriaMetrics tree into a consumer's build. A test in each subpackage holds the copy to the operator's CRDs, and this package's golden tests validate the objects they build against those CRDs.

Each block on this page is the body of an `Example` function in `example_test.go`, which `go test`
runs: it imports this package as `victoriametrics`, the types as
`vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"` and
`vmv1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1"`,
`vmv1alpha1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1alpha1"`,
`corev1 "k8s.io/api/core/v1"`, `k8s.io/apimachinery/pkg/api/resource`, and `fmt` for the line
that prints what the example built.

## Constructors

Every kind this package registers has a generated `Create<Kind>` wrapper in `zz_generated_create.go`, produced from the scheme by `pkg/kubernetes/internal/gen` (`make gen-builders`, checked by `make check-builders` in CI). A wrapper delegates to `kubernetes.Create[T]` and emits **TypeMeta and identity only**: no default, no label, no spec value. All of them are namespaced and take `(name, namespace)`.

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMSingle -->
```go
obj := victoriametrics.CreateVMSingle("metrics", "monitoring")
fmt.Println(obj.APIVersion, obj.Kind, obj.Namespace+"/"+obj.Name)
```
<!-- doc-example:end -->

The kinds this package registers, their scope, and what stated that scope are rows in the generated [Supported kinds and field maturity](/api-reference/api-tables/) tables; their module is `github.com/go-kure/kure`, with no version, because kure holds the types itself.

See the [Kubernetes Builders](/api-reference/kubernetes-builders/) page for the full builder contract: construction, sugar admission classes, purity and the migration ledgers.

## Supported Resources

| Resource | What it starts |
|---|---|
| `VMSingle` | A single-node VictoriaMetrics database |
| `VMAgent` | An agent that scrapes targets and writes to remote storage |
| `VMAlert` | A rule evaluator that queries a datasource and sends alerts to a notifier |
| `VMAlertmanager` | An Alertmanager that receives alerts and notifies |
| `VMAlertmanagerConfig` | Nothing: routes and receivers a `VMAlertmanager` reads |
| `VMAuth` | An authenticating proxy in front of other components |
| `VMCluster` | A clustered database: storage, select and insert components |
| `VLSingle` | A single-node VictoriaLogs database |
| `VLAgent` | A log agent that writes to remote storage, or collects the cluster's container logs |
| `VLCluster` | A clustered log database |
| `VTSingle` | A single-node VictoriaTraces database |
| `VTAgent` | A trace agent that writes to remote storage |
| `VTCluster` | A clustered trace database |
| `VMAnomaly` | An anomaly detector that reads series and writes anomaly scores (an enterprise component: it needs a license) |
| `VMEstimator` | A cardinality estimator: storage nodes, and optional select nodes that merge their estimates |
| `VMDistributed` | No pods of its own: per zone a `VMAgent` and a `VMCluster` or `VMSingle`, and by default one `VMAuth` in front of them, which it rolls out zone by zone |
| `VLDistributed` | No pods of its own: the same for VictoriaLogs, per zone a `VLAgent` and a `VLCluster` or `VLSingle`, and by default one `VMAuth` |

## VMSingle

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMSingle_storage -->
```go
vm := victoriametrics.CreateVMSingle("metrics", "monitoring")
vm.Spec.RetentionPeriod = "30d"
vm.Spec.Storage = &corev1.PersistentVolumeClaimSpec{
    AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
    Resources: corev1.VolumeResourceRequirements{
        Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("20Gi")},
    },
}
vm.Spec.Image = vmv1beta1.Image{Repository: "victoriametrics/victoria-metrics", Tag: "v1.131.0"}
fmt.Println(vm.Spec.RetentionPeriod, vm.Spec.Image.Reference())
```
<!-- doc-example:end -->

`Image.Reference` returns the image string the operator starts, `repository:tag`, or `repository@tag` for a digest.

## VMAgent

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMAgent -->
```go
vm := victoriametrics.CreateVMAgent("agent", "monitoring")
vm.Spec.RemoteWrite = []vmv1beta1.VMAgentRemoteWriteSpec{
    {URL: "http://vmsingle-metrics.monitoring.svc:8428/api/v1/write"},
}
vm.Spec.SelectAllByDefault = true
fmt.Println(len(vm.Spec.RemoteWrite), vm.Spec.HasConfigReloader())
```
<!-- doc-example:end -->

`HasConfigReloader` and `CreatesClusterRBAC` answer, from the spec, whether the operator will start a config-reloader container and whether it will create a ClusterRole for the object.

## VMAlert

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMAlert -->
```go
vm := victoriametrics.CreateVMAlert("alert", "monitoring")
vm.Spec.Datasource = vmv1beta1.VMAlertDatasourceSpec{URL: "http://vmsingle-metrics.monitoring.svc:8428"}
vm.Spec.Notifier = &vmv1beta1.VMAlertNotifierSpec{URL: "http://alertmanager.monitoring.svc:9093"}
vm.Spec.EvaluationInterval = "1m"
fmt.Println(vm.Spec.Datasource.URL)
```
<!-- doc-example:end -->

## VMAlertmanager and VMAlertmanagerConfig

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMAlertmanager -->
```go
vm := victoriametrics.CreateVMAlertmanager("alertmanager", "monitoring")
vm.Spec.ReplicaCount = ptr.To[int32](2)
vm.Spec.SelectAllByDefault = true
fmt.Println(*vm.Spec.ReplicaCount, vm.Spec.HasConfigReloader())
```
<!-- doc-example:end -->

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMAlertmanagerConfig -->
```go
vm := victoriametrics.CreateVMAlertmanagerConfig("routes", "monitoring")
vm.Spec.Route = &vmv1beta1.Route{Receiver: "team"}
vm.Spec.Receivers = []vmv1beta1.Receiver{{
    Name:           "team",
    WebhookConfigs: []vmv1beta1.WebhookConfig{{URL: ptr.To("http://hooks.monitoring.svc/alerts")}},
}}
fmt.Println(vm.Spec.Route.Receiver, len(vm.Spec.Receivers))
```
<!-- doc-example:end -->

The operator always starts a config-reloader container beside a `VMAlertmanager`.

## VMAuth

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMAuth -->
```go
vm := victoriametrics.CreateVMAuth("auth", "monitoring")
vm.Spec.ConfigSecret = "auth-config"
fmt.Println(vm.Spec.HasConfigReloader())
```
<!-- doc-example:end -->

`HasConfigReloader` is true where the operator writes the auth config itself: none of `externalConfig.secretRef`, `configSecret` and `externalConfig.localPath` is set. The `VMAuth` CRD leaves the spec itself open, so the API server does not check the inline user options (`default_url`, `ip_filters`, `headers` and the like): a misspelt one is accepted.

## VMCluster

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMCluster -->
```go
vm := victoriametrics.CreateVMCluster("cluster", "monitoring")
vm.Spec.RetentionPeriod = "30d"
vm.Spec.VMStorage = &vmv1beta1.VMStorage{}
vm.Spec.VMStorage.ReplicaCount = ptr.To[int32](2)
fmt.Println(vm.Spec.RetentionPeriod, *vm.Spec.VMStorage.ReplicaCount)
```
<!-- doc-example:end -->

Do not set `vmselect.claimTemplates`: at operator v0.76.0 the CRD lists no field of the claim and preserves none, so the API server drops what is set there. `vmstorage.claimTemplates` is kept.

## VictoriaLogs: VLSingle, VLAgent and VLCluster

These and the VictoriaTraces kinds are in the types subpackage `api/v1`.

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVLSingle -->
```go
vl := victoriametrics.CreateVLSingle("logs", "monitoring")
vl.Spec.RetentionPeriod = "30d"
fmt.Println(vl.APIVersion, vl.Kind, vl.Spec.RetentionPeriod)
```
<!-- doc-example:end -->

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVLAgent -->
```go
vl := victoriametrics.CreateVLAgent("logagent", "monitoring")
vl.Spec.RemoteWrite = []vmv1.VLAgentRemoteWriteSpec{
    {URL: "http://vlsingle-logs.monitoring.svc:9428/internal/insert"},
}
vl.Spec.K8sCollector.Enabled = true
fmt.Println(len(vl.Spec.RemoteWrite), vl.Spec.CreatesClusterRBAC())
```
<!-- doc-example:end -->

`CreatesClusterRBAC` is true for a `VLAgent` that collects container logs (`k8sCollector.enabled`) under a service account the operator owns; it assumes an operator that watches every namespace, which a spec cannot show. The operator starts no config reloader for the VictoriaLogs and VictoriaTraces kinds, and creates a ClusterRole for no other `v1` kind.

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVLCluster -->
```go
vl := victoriametrics.CreateVLCluster("logcluster", "monitoring")
vl.Spec.VLStorage = &vmv1.VLStorage{RetentionPeriod: "30d"}
vl.Spec.VLStorage.ReplicaCount = ptr.To[int32](2)
fmt.Println(vl.Spec.VLStorage.RetentionPeriod, *vl.Spec.VLStorage.ReplicaCount)
```
<!-- doc-example:end -->

## VictoriaTraces: VTSingle, VTAgent and VTCluster

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVTSingle -->
```go
vt := victoriametrics.CreateVTSingle("traces", "monitoring")
vt.Spec.RetentionPeriod = "7d"
fmt.Println(vt.APIVersion, vt.Kind, vt.Spec.RetentionPeriod)
```
<!-- doc-example:end -->

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVTAgent -->
```go
vt := victoriametrics.CreateVTAgent("traceagent", "monitoring")
vt.Spec.RemoteWrite = []vmv1.VTAgentRemoteWriteSpec{
    {URL: "http://vtsingle-traces.monitoring.svc:10428/internal/insert"},
}
fmt.Println(len(vt.Spec.RemoteWrite))
```
<!-- doc-example:end -->

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVTCluster -->
```go
vt := victoriametrics.CreateVTCluster("tracecluster", "monitoring")
vt.Spec.Storage = &vmv1.VTStorage{RetentionPeriod: "7d"}
vt.Spec.Storage.ReplicaCount = ptr.To[int32](2)
fmt.Println(vt.Spec.Storage.RetentionPeriod, *vt.Spec.Storage.ReplicaCount)
```
<!-- doc-example:end -->

## VMAnomaly and VMEstimator

These are `v1` kinds too, in the types subpackage `api/v1`.

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMAnomaly -->
```go
vm := victoriametrics.CreateVMAnomaly("anomaly", "monitoring")
vm.Spec.ConfigRawYaml = "schedulers: {}"
vm.Spec.Reader = &vmv1.VMAnomalyReadersSpec{
    DatasourceURL:  "http://vmsingle-metrics.monitoring.svc:8428",
    SamplingPeriod: "1m",
}
vm.Spec.Writer = &vmv1.VMAnomalyWritersSpec{DatasourceURL: "http://vmsingle-metrics.monitoring.svc:8428"}
fmt.Println(vm.APIVersion, vm.Kind, vm.Spec.Reader.SamplingPeriod)
```
<!-- doc-example:end -->

The `VMAnomaly` CRD requires `reader` and `writer`, and the operator needs a configuration in `configRawYaml` or `configSecret`. Its validation also requires a license (`license.acceptEULA`, `key` or `keyRef`).

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMEstimator -->
```go
vm := victoriametrics.CreateVMEstimator("estimator", "monitoring")
vm.Spec.Streams = []vmv1.VMEstimatorStream{{Interval: "5m", GroupBy: []string{"job"}}}
vm.Spec.Select = &vmv1.VMEstimatorSelect{}
fmt.Println(len(vm.Spec.Streams), vm.Spec.HasConfigReloader())
```
<!-- doc-example:end -->

A `VMEstimator` needs `streams` or `streamsConfigMap`, not both. `HasConfigReloader` is true for every one: the operator creates the storage section where it is unset, and the storage pod runs a reloader.

## VMDistributed and VLDistributed

These are `v1alpha1` kinds, in the types subpackage `api/v1alpha1`. They start no pods themselves: the operator creates, per zone, an agent and a database (a cluster, or a single node under `backendType: VMSingle` or `VLSingle`), and one `VMAuth` in front of them unless `vmauth.enabled` is `false` (`internal/controller/operator/factory/vmdistributed/vmauth.go:34`, `vldistributed/vmauth.go:34`), and it rolls a change out one zone at a time. Settings in `zoneCommon` apply to every zone, `%ZONE%` in them stands for the zone's name, and a zone's own settings are merged over them.

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVMDistributed -->
```go
vm := victoriametrics.CreateVMDistributed("distributed", "monitoring")
vm.Spec.BackendType = vmv1alpha1.VMDistributedBackendTypeVMCluster
vm.Spec.ZoneCommon.VMCluster.Spec.VMSelect = &vmv1beta1.VMSelect{}
vm.Spec.ZoneCommon.VMCluster.Spec.VMInsert = &vmv1beta1.VMInsert{}
vm.Spec.Zones = []vmv1alpha1.VMDistributedZone{{Name: "east"}, {Name: "west"}}
fmt.Println(vm.APIVersion, len(vm.Spec.Zones), vm.Spec.CreatesClusterRBAC())
```
<!-- doc-example:end -->

`CreatesClusterRBAC` is true where the operator can create a ClusterRole for an object the `VMDistributed` composes: a zone's `VMAgent` with no `serviceAccountName` where any `remoteWrite` names a Secret, or a zone's `VMSingle` with no `serviceAccountName` and `ingestOnlyMode: false`. It reads each zone's value and falls back to `zoneCommon`, and it can answer true where the operator would not; false means none. A `VLDistributed` creates none: its agents cannot enable the container log collector.

<!-- doc-example: pkg/kubernetes/victoriametrics ExampleCreateVLDistributed -->
```go
vl := victoriametrics.CreateVLDistributed("logs-distributed", "monitoring")
vl.Spec.BackendType = vmv1alpha1.VLDistributedBackendTypeVLSingle
vl.Spec.ZoneCommon.VLSingle = &vmv1alpha1.VLDistributedZoneSingle{Spec: &vmv1.VLSingleSpec{RetentionPeriod: "30d"}}
vl.Spec.Zones = []vmv1alpha1.VLDistributedZone{{Name: "east"}, {Name: "west"}}
fmt.Println(vl.Kind, len(vl.Spec.Zones))
```
<!-- doc-example:end -->

The operator's own checks are not copied: a cluster backend needs `vminsert` and `vmselect` (`vlinsert` and `vlselect`) in `zoneCommon` or in each zone, and zone names must be unique.

## Values the operator overrides

The operator changes these when it reconciles an object (file and line in the operator repository at v0.76.0). kure applies none of them: an object keeps what the caller writes.

- `VMCluster` `vmstorage.preStopSleepSeconds` is discarded (`internal/controller/operator/factory/build/defaults.go:555`).
- `VMCluster` `requestsLoadBalancer.spec.serviceSpec.useAsDefault` is forced to `true` where `requestsLoadBalancer.enabled` is set and a `serviceSpec` is given (the same file, lines 523 to 525).
- `VMAuth` `configSecret` becomes `externalConfig.secretRef` with the key `config.yaml` (the same file, lines 318 to 326).
- `VLCluster` `vlstorage.preStopSleepSeconds` is discarded (the same file, line 782).
- `VTCluster` `storage.preStopSleepSeconds` is discarded (the same file, line 737).
- `VLCluster` and `VTCluster` `requestsLoadBalancer.spec.serviceSpec.useAsDefault` is forced to `true` under the same two conditions (the same file, lines 523 to 525).
- `VMAnomaly`: the operator rewrites the configuration in `configRawYaml` or `configSecret` (`configSecret` is read where both are set), and what it replaces depends on that configuration's `preset` (`internal/controller/operator/factory/vmanomaly/config/config.go:65-73` and `179-297`). Under every preset the `server` section comes from the spec and the `monitoring` section is replaced; the operator fills the spec's `server` and `monitoring.pull` where unset (the same defaults file, lines 451 to 465).
  The operator lowercases the preset before it compares it, so `UI` and `Ui` count as `ui`.
  - Preset not starting with `ui`: `reader`, `writer` and `monitoring` come from the spec, and of the configuration's `reader` only `queries` are kept.
  - Preset starting with `ui`: the operator sets its own placeholder `reader`, `writer`, `schedulers` and `models`, and pull monitoring on `monitoring.pull.port`. The spec's `reader`, `writer` and `monitoring.push`, and the configuration's `queries`, are not used.
- `VMAnomaly` with `shardCount` above 0: the variables `VMANOMALY_MEMBERS_COUNT` and `VMANOMALY_MEMBER_NUM` of the `vmanomaly` container are set by the operator, whatever `extraEnvs` says (`internal/controller/operator/factory/vmanomaly/statefulset.go:123-147`).
- `VMEstimator` without `storage` gets one (the defaults file, lines 838 to 840).
- `VMDistributed` and `VLDistributed`: each zone's agent and database is built from `zoneCommon` with `%ZONE%` replaced by the zone's name, then the zone's own settings merged over it: an object is merged key by key, a value the zone sets replaces the common one, and a list replaces the common list whole (`internal/podutil/util.go:257-268`, `internal/controller/operator/factory/build/build.go:328-344`). Every zone's agent gets one remote write per zone, the zone's `remoteWrite` merged over the common one, with the URL the operator sets (`internal/controller/operator/factory/vmdistributed/zone.go:164-177`; `vldistributed/zone.go:161-173`). On a `VMDistributed` the operator also forces each VMAgent's `ingestOnlyMode: true` and `remoteWriteSettings.useMultiTenantMode: true` (`vmdistributed/zone.go:159-163`). In a zone whose `trafficMode` is `read-only` or `maintenance`, the cluster's insert component runs 0 replicas (`vmdistributed/zone.go:229-232`; `vldistributed/zone.go:227`). The operator sets the VMAuth's `defaultTargetRefs` itself, and on a `VMDistributed` also `waitForConfigReload: true` (`vmdistributed/vmauth.go:73-76`; `vldistributed/vmauth.go:74`).
- Every kind that starts pods: where the operator is configured with a container registry (`VM_CONTAINERREGISTRY`), an image the object names with fewer than two `/` (`image.repository`, of each cluster component too, `configReloaderImage`, `vmBackup.image.repository`) is prefixed with that registry (the same file, lines 605, 669 and 683; `internal/controller/operator/factory/build/container.go:263-279`).

## Encoded output

`encoding/json` does not drop an empty struct under `omitempty`, so a built object encodes a few struct-valued fields as `{}` (among them `image`, `resources`, `configReloaderResources`, `arbitraryFSAccessThroughSMs`, and on `VMAuth` `externalConfig` and `ip_filters`; a `VMCluster`, `VLCluster` or `VTCluster` also carries `requestsLoadBalancer.spec` holding `image: {}` and `resources: {}`). The operator's CRDs accept them, and the operator reads `{}` as unset. A `VMAnomaly` `writer` likewise encodes `metricFormat` with an empty `__name__` and `for`, which the operator reads as unset. A `VMDistributed` or `VLDistributed` encodes an empty `vmauth.spec`, `remoteWrite`, agent spec and cluster spec in `zoneCommon` and in every zone, under a single-node backend too: the operator reads each as unset, so none overrides a `zoneCommon` value or counts as cluster settings under a single-node backend.

## Related Packages

- [kubernetes-builders](/api-reference/kubernetes-builders/) — broader resource builder family
- [stack](/api-reference/stack/) — domain model that produces Kubernetes resources
