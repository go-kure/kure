package garage

import (
	"testing"

	garagev1beta1 "github.com/rajsinghtech/garage-operator/api/v1beta1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"

	"github.com/go-kure/kure/internal/kuretest"
)

// Each test builds its object on the generated constructor plus the upstream
// struct and must reproduce its fixture byte for byte. kuretest.Golden first
// validates the object against the CustomResourceDefinition the pinned
// garage-operator release ships. The operator's webhooks apply rules that
// definition does not state, so each test also runs the spec validator the
// operator exports. Neither reads a cluster: reference grants are not checked.

func TestGolden_GarageBucket(t *testing.T) {
	obj := CreateGarageBucket("app-data", "storage")
	obj.Spec.ClusterRef = garagev1beta1.ClusterReference{Name: "garage"}
	obj.Spec.DeletionPolicy = garagev1beta1.BucketDeletionPolicyRetain
	obj.Spec.Quotas = &garagev1beta1.BucketQuotas{
		MaxSize:    ptr.To(resource.MustParse("10Gi")),
		MaxObjects: ptr.To(int64(100000)),
	}
	obj.Spec.KeyPermissions = []garagev1beta1.KeyPermission{{
		KeyRef: garagev1beta1.KeyRef{Name: "app-key"},
		Read:   true,
		Write:  true,
	}}
	if err := garagev1beta1.ValidateGarageBucketSpec(obj); err != nil {
		t.Fatalf("operator spec rules: %v", err)
	}
	kuretest.Golden(t, "garagebucket.yaml", obj)
}

func TestGolden_GarageKey(t *testing.T) {
	obj := CreateGarageKey("app-key", "storage")
	obj.Spec.ClusterRef = garagev1beta1.ClusterReference{Name: "garage"}
	obj.Spec.BucketPermissions = []garagev1beta1.BucketPermission{{
		BucketRef: &garagev1beta1.BucketRef{Name: "app-data"},
		Read:      true,
		Write:     true,
	}}
	obj.Spec.SecretTemplate = &garagev1beta1.SecretTemplate{
		Name:              "app-s3",
		IncludeBucketName: ptr.To(true),
	}
	if err := garagev1beta1.ValidateGarageKeySpec(obj); err != nil {
		t.Fatalf("operator spec rules: %v", err)
	}
	kuretest.Golden(t, "garagekey.yaml", obj)
}
