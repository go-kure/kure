package victoriametrics_test

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"

	"github.com/go-kure/kure/internal/kuretest"
	"github.com/go-kure/kure/pkg/kubernetes/victoriametrics"
	vmv1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1"
	vmv1alpha1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1alpha1"
	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

// Each test builds an object on the generated constructor plus the copied
// operator types, holds its YAML to the operator's own CRD (kuretest validates
// before it compares) and to the fixture under testdata.

func TestGolden_VMSingle(t *testing.T) {
	vm := victoriametrics.CreateVMSingle("metrics", "monitoring")
	vm.Spec.RetentionPeriod = "30d"
	vm.Spec.Storage = &corev1.PersistentVolumeClaimSpec{
		AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
		Resources: corev1.VolumeResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("20Gi")},
		},
	}
	vm.Spec.Image = vmv1beta1.Image{Repository: "victoriametrics/victoria-metrics", Tag: "v1.131.0"}
	vm.Spec.ReplicaCount = ptr.To[int32](1)
	kuretest.Golden(t, "vmsingle.yaml", vm)
}

func TestGolden_VMAgent(t *testing.T) {
	vm := victoriametrics.CreateVMAgent("agent", "monitoring")
	vm.Spec.RemoteWrite = []vmv1beta1.VMAgentRemoteWriteSpec{
		{URL: "http://vmsingle-metrics.monitoring.svc:8428/api/v1/write"},
	}
	vm.Spec.SelectAllByDefault = true
	vm.Spec.ScrapeInterval = "30s"
	kuretest.Golden(t, "vmagent.yaml", vm)
}

func TestGolden_VMAlert(t *testing.T) {
	vm := victoriametrics.CreateVMAlert("alert", "monitoring")
	vm.Spec.Datasource = vmv1beta1.VMAlertDatasourceSpec{URL: "http://vmsingle-metrics.monitoring.svc:8428"}
	vm.Spec.Notifier = &vmv1beta1.VMAlertNotifierSpec{URL: "http://alertmanager.monitoring.svc:9093"}
	vm.Spec.EvaluationInterval = "1m"
	vm.Spec.SelectAllByDefault = true
	kuretest.Golden(t, "vmalert.yaml", vm)
}

func TestGolden_VLSingle(t *testing.T) {
	vl := victoriametrics.CreateVLSingle("logs", "monitoring")
	vl.Spec.RetentionPeriod = "30d"
	vl.Spec.ReplicaCount = ptr.To[int32](1)
	kuretest.Golden(t, "vlsingle.yaml", vl)
}

func TestGolden_VLAgent(t *testing.T) {
	vl := victoriametrics.CreateVLAgent("logagent", "monitoring")
	vl.Spec.RemoteWrite = []vmv1.VLAgentRemoteWriteSpec{{URL: "http://vlsingle-logs.monitoring.svc:9428/internal/insert"}}
	vl.Spec.K8sCollector.Enabled = true
	kuretest.Golden(t, "vlagent.yaml", vl)
}

func TestGolden_VLCluster(t *testing.T) {
	vl := victoriametrics.CreateVLCluster("logcluster", "monitoring")
	vl.Spec.VLStorage = &vmv1.VLStorage{RetentionPeriod: "30d"}
	vl.Spec.VLStorage.ReplicaCount = ptr.To[int32](2)
	vl.Spec.VLSelect = &vmv1.VLSelect{}
	vl.Spec.VLInsert = &vmv1.VLInsert{}
	kuretest.Golden(t, "vlcluster.yaml", vl)
}

func TestGolden_VTSingle(t *testing.T) {
	vt := victoriametrics.CreateVTSingle("traces", "monitoring")
	vt.Spec.RetentionPeriod = "7d"
	vt.Spec.ReplicaCount = ptr.To[int32](1)
	kuretest.Golden(t, "vtsingle.yaml", vt)
}

func TestGolden_VTAgent(t *testing.T) {
	vt := victoriametrics.CreateVTAgent("traceagent", "monitoring")
	vt.Spec.RemoteWrite = []vmv1.VTAgentRemoteWriteSpec{{URL: "http://vtsingle-traces.monitoring.svc:10428/internal/insert"}}
	kuretest.Golden(t, "vtagent.yaml", vt)
}

func TestGolden_VTCluster(t *testing.T) {
	vt := victoriametrics.CreateVTCluster("tracecluster", "monitoring")
	vt.Spec.Storage = &vmv1.VTStorage{RetentionPeriod: "7d"}
	vt.Spec.Storage.ReplicaCount = ptr.To[int32](2)
	vt.Spec.Select = &vmv1.VTSelect{}
	vt.Spec.Insert = &vmv1.VTInsert{}
	kuretest.Golden(t, "vtcluster.yaml", vt)
}

func TestGolden_VMAnomaly(t *testing.T) {
	vm := victoriametrics.CreateVMAnomaly("anomaly", "monitoring")
	vm.Spec.License = &vmv1beta1.License{KeyRef: &corev1.SecretKeySelector{
		LocalObjectReference: corev1.LocalObjectReference{Name: "vm-license"}, Key: "key",
	}}
	vm.Spec.ConfigRawYaml = "schedulers: {}"
	vm.Spec.Reader = &vmv1.VMAnomalyReadersSpec{
		DatasourceURL:  "http://vmsingle-metrics.monitoring.svc:8428",
		SamplingPeriod: "1m",
	}
	vm.Spec.Writer = &vmv1.VMAnomalyWritersSpec{DatasourceURL: "http://vmsingle-metrics.monitoring.svc:8428"}
	kuretest.Golden(t, "vmanomaly.yaml", vm)
}

func TestGolden_VMEstimator(t *testing.T) {
	vm := victoriametrics.CreateVMEstimator("estimator", "monitoring")
	vm.Spec.Streams = []vmv1.VMEstimatorStream{{Interval: "5m", GroupBy: []string{"job"}}}
	vm.Spec.Storage = &vmv1.VMEstimatorStorage{}
	vm.Spec.Storage.ReplicaCount = ptr.To[int32](2)
	vm.Spec.Select = &vmv1.VMEstimatorSelect{}
	kuretest.Golden(t, "vmestimator.yaml", vm)
}

func TestGolden_VMDistributed(t *testing.T) {
	vm := victoriametrics.CreateVMDistributed("distributed", "monitoring")
	vm.Spec.BackendType = vmv1alpha1.VMDistributedBackendTypeVMCluster
	vm.Spec.ZoneCommon.VMCluster.Name = "cluster-%ZONE%"
	vm.Spec.ZoneCommon.VMCluster.Spec.RetentionPeriod = "30d"
	vm.Spec.ZoneCommon.VMCluster.Spec.VMStorage = &vmv1beta1.VMStorage{}
	vm.Spec.ZoneCommon.VMCluster.Spec.VMSelect = &vmv1beta1.VMSelect{}
	vm.Spec.ZoneCommon.VMCluster.Spec.VMInsert = &vmv1beta1.VMInsert{}
	vm.Spec.Zones = []vmv1alpha1.VMDistributedZone{{Name: "east"}, {Name: "west"}}
	kuretest.Golden(t, "vmdistributed.yaml", vm)
}

func TestGolden_VLDistributed(t *testing.T) {
	vl := victoriametrics.CreateVLDistributed("logs-distributed", "monitoring")
	vl.Spec.BackendType = vmv1alpha1.VLDistributedBackendTypeVLSingle
	vl.Spec.ZoneCommon.VLSingle = &vmv1alpha1.VLDistributedZoneSingle{Spec: &vmv1.VLSingleSpec{RetentionPeriod: "30d"}}
	vl.Spec.Zones = []vmv1alpha1.VLDistributedZone{{Name: "east"}, {Name: "west"}}
	kuretest.Golden(t, "vldistributed.yaml", vl)
}

func TestGolden_VMAlertmanager(t *testing.T) {
	vm := victoriametrics.CreateVMAlertmanager("alertmanager", "monitoring")
	vm.Spec.ReplicaCount = ptr.To[int32](2)
	vm.Spec.Retention = "120h"
	vm.Spec.SelectAllByDefault = true
	kuretest.Golden(t, "vmalertmanager.yaml", vm)
}

func TestGolden_VMAlertmanagerConfig(t *testing.T) {
	vm := victoriametrics.CreateVMAlertmanagerConfig("routes", "monitoring")
	vm.Spec.Route = &vmv1beta1.Route{Receiver: "team", GroupBy: []string{"alertname"}}
	vm.Spec.Receivers = []vmv1beta1.Receiver{{
		Name:           "team",
		WebhookConfigs: []vmv1beta1.WebhookConfig{{URL: ptr.To("http://hooks.monitoring.svc/alerts")}},
	}}
	kuretest.Golden(t, "vmalertmanagerconfig.yaml", vm)
}

func TestGolden_VMAuth(t *testing.T) {
	vm := victoriametrics.CreateVMAuth("auth", "monitoring")
	vm.Spec.UnauthorizedUserAccessSpec = &vmv1beta1.VMAuthUnauthorizedUserAccessSpec{
		URLPrefix: vmv1beta1.StringOrArray{"http://vmsingle-metrics.monitoring.svc:8428"},
	}
	kuretest.Golden(t, "vmauth.yaml", vm)
}

func TestGolden_VMCluster(t *testing.T) {
	vm := victoriametrics.CreateVMCluster("cluster", "monitoring")
	vm.Spec.RetentionPeriod = "30d"
	vm.Spec.ReplicationFactor = ptr.To[int32](2)
	vm.Spec.VMStorage = &vmv1beta1.VMStorage{}
	vm.Spec.VMStorage.ReplicaCount = ptr.To[int32](2)
	vm.Spec.VMSelect = &vmv1beta1.VMSelect{}
	vm.Spec.VMSelect.ReplicaCount = ptr.To[int32](2)
	vm.Spec.VMInsert = &vmv1beta1.VMInsert{}
	vm.Spec.VMInsert.ReplicaCount = ptr.To[int32](2)
	kuretest.Golden(t, "vmcluster.yaml", vm)
}
