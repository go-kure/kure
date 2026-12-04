package mariadb_test

import (
	"fmt"

	mariadbv1alpha1 "github.com/mariadb-operator/mariadb-operator/v26/api/v1alpha1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/utils/ptr"

	"github.com/go-kure/kure/pkg/kubernetes"
	"github.com/go-kure/kure/pkg/kubernetes/mariadb"
)

// The README's Go blocks are generated from these functions
// (scripts/gen-doc-examples.sh); each prints what it built so go test checks
// the example as well as compiling it.

func ExampleCreateMariaDB() {
	db := mariadb.CreateMariaDB("mariadb", "databases")
	db.Spec.Replicas = 3
	db.Spec.Storage = mariadbv1alpha1.Storage{Size: ptr.To(resource.MustParse("10Gi"))}
	db.Spec.Galera = &mariadbv1alpha1.Galera{Enabled: true}

	kubernetes.AddLabel(db, "app", "shop")
	fmt.Println(db.APIVersion, db.Kind, db.Namespace+"/"+db.Name, db.Spec.Replicas, db.Spec.Storage.Size)
	// Output: k8s.mariadb.com/v1alpha1 MariaDB databases/mariadb 3 10Gi
}

func ExampleCreateDatabase() {
	ref := mariadbv1alpha1.MariaDBRef{ObjectReference: mariadbv1alpha1.ObjectReference{Name: "mariadb"}}

	database := mariadb.CreateDatabase("shop", "databases")
	database.Spec.MariaDBRef = ref

	user := mariadb.CreateUser("shop", "databases")
	user.Spec.MariaDBRef = ref
	user.Spec.PasswordSecretKeyRef = &mariadbv1alpha1.SecretKeySelector{
		LocalObjectReference: mariadbv1alpha1.LocalObjectReference{Name: "shop-db"},
		Key:                  "password",
	}

	grant := mariadb.CreateGrant("shop", "databases")
	grant.Spec.MariaDBRef = ref
	grant.Spec.Privileges = []string{"ALL PRIVILEGES"}
	grant.Spec.Database = "shop"
	grant.Spec.Username = "shop"

	fmt.Println(database.Kind, user.Kind, grant.Kind, grant.Spec.Privileges[0])
	// Output: Database User Grant ALL PRIVILEGES
}
