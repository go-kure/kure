// Package mariadb exposes the generated constructors for the MariaDB operator
// kinds of k8s.mariadb.com/v1alpha1: MariaDB, Backup, PhysicalBackup, Restore,
// SqlJob, Database, User, Grant, Connection, PointInTimeRecovery and
// ExternalMariaDB. Each constructor returns a controller-runtime object
// carrying identity only; the upstream struct of
// github.com/mariadb-operator/mariadb-operator/v26/api/v1alpha1 is the
// construction API.
//
// ## Constructors
//
// Create<Kind> is generated from the registered scheme and emits apiVersion,
// kind, metadata.name and metadata.namespace. Spec fields are the caller's own
// assignments:
//
//	db := mariadb.CreateMariaDB("mariadb", "databases")
//	db.Spec.Replicas = 3
//	db.Spec.Storage = mariadbv1alpha1.Storage{Size: ptr.To(resource.MustParse("10Gi"))}
//
// The package has no Set or Add helpers: no field of these kinds needs one the
// builder contract admits. Labels and annotations use the generic
// kubernetes.AddLabel / kubernetes.AddAnnotation over metav1.Object.
//
// ## MaxScale
//
// MaxScale, the other kind of the group, is not registered in kure's scheme and
// has no constructor. A caller that needs one builds the upstream type directly.
package mariadb
