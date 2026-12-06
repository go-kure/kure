package victoriametrics_test

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"

	"github.com/go-kure/kure/pkg/kubernetes/victoriametrics"
	vmv1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1"
	vmv1alpha1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1alpha1"
	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

// The README's Go blocks are generated from these functions
// (scripts/gen-doc-examples.sh); each prints what it built so go test checks
// the example as well as compiling it.

func ExampleCreateVMSingle() {
	obj := victoriametrics.CreateVMSingle("metrics", "monitoring")
	fmt.Println(obj.APIVersion, obj.Kind, obj.Namespace+"/"+obj.Name)
	// Output: operator.victoriametrics.com/v1beta1 VMSingle monitoring/metrics
}

func ExampleCreateVMSingle_storage() {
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
	// Output: 30d victoriametrics/victoria-metrics:v1.131.0
}

func ExampleCreateVMAgent() {
	vm := victoriametrics.CreateVMAgent("agent", "monitoring")
	vm.Spec.RemoteWrite = []vmv1beta1.VMAgentRemoteWriteSpec{
		{URL: "http://vmsingle-metrics.monitoring.svc:8428/api/v1/write"},
	}
	vm.Spec.SelectAllByDefault = true
	fmt.Println(len(vm.Spec.RemoteWrite), vm.Spec.HasConfigReloader())
	// Output: 1 true
}

func ExampleCreateVMAlert() {
	vm := victoriametrics.CreateVMAlert("alert", "monitoring")
	vm.Spec.Datasource = vmv1beta1.VMAlertDatasourceSpec{URL: "http://vmsingle-metrics.monitoring.svc:8428"}
	vm.Spec.Notifier = &vmv1beta1.VMAlertNotifierSpec{URL: "http://alertmanager.monitoring.svc:9093"}
	vm.Spec.EvaluationInterval = "1m"
	fmt.Println(vm.Spec.Datasource.URL)
	// Output: http://vmsingle-metrics.monitoring.svc:8428
}

func ExampleCreateVLSingle() {
	vl := victoriametrics.CreateVLSingle("logs", "monitoring")
	vl.Spec.RetentionPeriod = "30d"
	fmt.Println(vl.APIVersion, vl.Kind, vl.Spec.RetentionPeriod)
	// Output: operator.victoriametrics.com/v1 VLSingle 30d
}

func ExampleCreateVLAgent() {
	vl := victoriametrics.CreateVLAgent("logagent", "monitoring")
	vl.Spec.RemoteWrite = []vmv1.VLAgentRemoteWriteSpec{
		{URL: "http://vlsingle-logs.monitoring.svc:9428/internal/insert"},
	}
	vl.Spec.K8sCollector.Enabled = true
	fmt.Println(len(vl.Spec.RemoteWrite), vl.Spec.CreatesClusterRBAC())
	// Output: 1 true
}

func ExampleCreateVLCluster() {
	vl := victoriametrics.CreateVLCluster("logcluster", "monitoring")
	vl.Spec.VLStorage = &vmv1.VLStorage{RetentionPeriod: "30d"}
	vl.Spec.VLStorage.ReplicaCount = ptr.To[int32](2)
	fmt.Println(vl.Spec.VLStorage.RetentionPeriod, *vl.Spec.VLStorage.ReplicaCount)
	// Output: 30d 2
}

func ExampleCreateVTSingle() {
	vt := victoriametrics.CreateVTSingle("traces", "monitoring")
	vt.Spec.RetentionPeriod = "7d"
	fmt.Println(vt.APIVersion, vt.Kind, vt.Spec.RetentionPeriod)
	// Output: operator.victoriametrics.com/v1 VTSingle 7d
}

func ExampleCreateVTAgent() {
	vt := victoriametrics.CreateVTAgent("traceagent", "monitoring")
	vt.Spec.RemoteWrite = []vmv1.VTAgentRemoteWriteSpec{
		{URL: "http://vtsingle-traces.monitoring.svc:10428/internal/insert"},
	}
	fmt.Println(len(vt.Spec.RemoteWrite))
	// Output: 1
}

func ExampleCreateVTCluster() {
	vt := victoriametrics.CreateVTCluster("tracecluster", "monitoring")
	vt.Spec.Storage = &vmv1.VTStorage{RetentionPeriod: "7d"}
	vt.Spec.Storage.ReplicaCount = ptr.To[int32](2)
	fmt.Println(vt.Spec.Storage.RetentionPeriod, *vt.Spec.Storage.ReplicaCount)
	// Output: 7d 2
}

func ExampleCreateVMAnomaly() {
	vm := victoriametrics.CreateVMAnomaly("anomaly", "monitoring")
	vm.Spec.ConfigRawYaml = "schedulers: {}"
	vm.Spec.Reader = &vmv1.VMAnomalyReadersSpec{
		DatasourceURL:  "http://vmsingle-metrics.monitoring.svc:8428",
		SamplingPeriod: "1m",
	}
	vm.Spec.Writer = &vmv1.VMAnomalyWritersSpec{DatasourceURL: "http://vmsingle-metrics.monitoring.svc:8428"}
	fmt.Println(vm.APIVersion, vm.Kind, vm.Spec.Reader.SamplingPeriod)
	// Output: operator.victoriametrics.com/v1 VMAnomaly 1m
}

func ExampleCreateVMEstimator() {
	vm := victoriametrics.CreateVMEstimator("estimator", "monitoring")
	vm.Spec.Streams = []vmv1.VMEstimatorStream{{Interval: "5m", GroupBy: []string{"job"}}}
	vm.Spec.Select = &vmv1.VMEstimatorSelect{}
	fmt.Println(len(vm.Spec.Streams), vm.Spec.HasConfigReloader())
	// Output: 1 true
}

func ExampleCreateVMDistributed() {
	vm := victoriametrics.CreateVMDistributed("distributed", "monitoring")
	vm.Spec.BackendType = vmv1alpha1.VMDistributedBackendTypeVMCluster
	vm.Spec.ZoneCommon.VMCluster.Spec.VMSelect = &vmv1beta1.VMSelect{}
	vm.Spec.ZoneCommon.VMCluster.Spec.VMInsert = &vmv1beta1.VMInsert{}
	vm.Spec.Zones = []vmv1alpha1.VMDistributedZone{{Name: "east"}, {Name: "west"}}
	fmt.Println(vm.APIVersion, len(vm.Spec.Zones), vm.Spec.CreatesClusterRBAC())
	// Output: operator.victoriametrics.com/v1alpha1 2 false
}

func ExampleCreateVLDistributed() {
	vl := victoriametrics.CreateVLDistributed("logs-distributed", "monitoring")
	vl.Spec.BackendType = vmv1alpha1.VLDistributedBackendTypeVLSingle
	vl.Spec.ZoneCommon.VLSingle = &vmv1alpha1.VLDistributedZoneSingle{Spec: &vmv1.VLSingleSpec{RetentionPeriod: "30d"}}
	vl.Spec.Zones = []vmv1alpha1.VLDistributedZone{{Name: "east"}, {Name: "west"}}
	fmt.Println(vl.Kind, len(vl.Spec.Zones))
	// Output: VLDistributed 2
}

func ExampleCreateVMAlertmanager() {
	vm := victoriametrics.CreateVMAlertmanager("alertmanager", "monitoring")
	vm.Spec.ReplicaCount = ptr.To[int32](2)
	vm.Spec.SelectAllByDefault = true
	fmt.Println(*vm.Spec.ReplicaCount, vm.Spec.HasConfigReloader())
	// Output: 2 true
}

func ExampleCreateVMAlertmanagerConfig() {
	vm := victoriametrics.CreateVMAlertmanagerConfig("routes", "monitoring")
	vm.Spec.Route = &vmv1beta1.Route{Receiver: "team"}
	vm.Spec.Receivers = []vmv1beta1.Receiver{{
		Name:           "team",
		WebhookConfigs: []vmv1beta1.WebhookConfig{{URL: ptr.To("http://hooks.monitoring.svc/alerts")}},
	}}
	fmt.Println(vm.Spec.Route.Receiver, len(vm.Spec.Receivers))
	// Output: team 1
}

func ExampleCreateVMAuth() {
	vm := victoriametrics.CreateVMAuth("auth", "monitoring")
	vm.Spec.ConfigSecret = "auth-config"
	fmt.Println(vm.Spec.HasConfigReloader())
	// Output: false
}

func ExampleCreateVMCluster() {
	vm := victoriametrics.CreateVMCluster("cluster", "monitoring")
	vm.Spec.RetentionPeriod = "30d"
	vm.Spec.VMStorage = &vmv1beta1.VMStorage{}
	vm.Spec.VMStorage.ReplicaCount = ptr.To[int32](2)
	fmt.Println(vm.Spec.RetentionPeriod, *vm.Spec.VMStorage.ReplicaCount)
	// Output: 30d 2
}
