package garage_test

import (
	"fmt"

	garagev1beta1 "github.com/rajsinghtech/garage-operator/api/v1beta1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"

	"github.com/go-kure/kure/pkg/kubernetes"
	"github.com/go-kure/kure/pkg/kubernetes/garage"
)

// The README's Go blocks are generated from these functions
// (scripts/gen-doc-examples.sh); each prints what it built so go test checks
// the example as well as compiling it.

func ExampleCreateGarageBucket() {
	bucket := garage.CreateGarageBucket("app-data", "storage")
	bucket.Spec.ClusterRef = garagev1beta1.ClusterReference{Name: "garage"}
	bucket.Spec.DeletionPolicy = garagev1beta1.BucketDeletionPolicyRetain
	bucket.Spec.Quotas = &garagev1beta1.BucketQuotas{MaxSize: ptr.To(resource.MustParse("10Gi"))}

	kubernetes.AddLabel(bucket, "app", "shop")
	fmt.Println(bucket.APIVersion, bucket.Kind, bucket.Namespace+"/"+bucket.Name, bucket.Spec.Quotas.MaxSize)
	// Output: garage.rajsingh.info/v1beta1 GarageBucket storage/app-data 10Gi
}

func ExampleCreateGarageKey() {
	key := garage.CreateGarageKey("app-key", "storage")
	key.Spec.ClusterRef = garagev1beta1.ClusterReference{Name: "garage"}
	key.Spec.BucketPermissions = []garagev1beta1.BucketPermission{{
		BucketRef: &garagev1beta1.BucketRef{Name: "app-data"},
		Read:      true,
		Write:     true,
	}}
	key.Spec.SecretTemplate = &garagev1beta1.SecretTemplate{Name: "app-s3"}

	fmt.Println(key.Kind, key.Spec.BucketPermissions[0].BucketRef.Name, key.Spec.SecretTemplate.Name)
	// Output: GarageKey app-data app-s3
}
