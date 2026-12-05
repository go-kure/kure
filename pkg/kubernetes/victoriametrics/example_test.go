package victoriametrics_test

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"

	"github.com/go-kure/kure/pkg/kubernetes/victoriametrics"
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
