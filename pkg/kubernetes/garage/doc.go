// Package garage exposes the generated constructors for the bucket and key
// kinds of the Garage operator (github.com/rajsinghtech/garage-operator),
// garage.rajsingh.info/v1beta1: GarageBucket and GarageKey. Each constructor
// returns a controller-runtime object carrying identity only; the upstream
// struct of github.com/rajsinghtech/garage-operator/api/v1beta1 is the
// construction API.
//
// ## Constructors
//
// Create<Kind> is generated from the registered scheme and emits apiVersion,
// kind, metadata.name and metadata.namespace. Spec fields are the caller's own
// assignments:
//
//	bucket := garage.CreateGarageBucket("app-data", "storage")
//	bucket.Spec.ClusterRef = garagev1beta1.ClusterReference{Name: "garage"}
//
// The package has no Set or Add helpers: no field of these kinds needs one the
// builder contract admits. Labels and annotations use the generic
// kubernetes.AddLabel / kubernetes.AddAnnotation over metav1.Object.
//
// ## Kinds not covered
//
// The operator's cluster, node, admin token, replication and reference grant
// kinds are not registered in kure's scheme and have no constructor.
package garage
