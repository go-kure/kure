package victoriametrics_test

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"

	"github.com/go-kure/kure/internal/kuretest"
	"github.com/go-kure/kure/pkg/kubernetes/victoriametrics"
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
