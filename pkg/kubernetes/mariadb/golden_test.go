package mariadb

import (
	"testing"
	"time"

	mariadbv1alpha1 "github.com/mariadb-operator/mariadb-operator/v26/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	"github.com/go-kure/kure/internal/kuretest"
)

// Each test builds its object on the generated constructor plus the upstream
// struct and must reproduce its fixture byte for byte. kuretest.Golden first
// validates the object against the CustomResourceDefinition the pinned
// mariadb-operator release ships, so a fixture can only hold an object that
// release's API server would admit. The five kinds are the ones a MariaDB
// component builds in Go: MariaDB, Backup, PhysicalBackup, Restore, SqlJob.

func mariaDBRef(name string) mariadbv1alpha1.MariaDBRef {
	return mariadbv1alpha1.MariaDBRef{
		ObjectReference: mariadbv1alpha1.ObjectReference{Name: name},
		WaitForIt:       true,
	}
}

func secretKey(name, key string) mariadbv1alpha1.SecretKeySelector {
	return mariadbv1alpha1.SecretKeySelector{
		LocalObjectReference: mariadbv1alpha1.LocalObjectReference{Name: name},
		Key:                  key,
	}
}

func s3Storage(prefix string) *mariadbv1alpha1.S3 {
	return &mariadbv1alpha1.S3{
		Bucket:                      "backups",
		Endpoint:                    "s3.example.com",
		Region:                      "eu-west-1",
		Prefix:                      prefix,
		AccessKeyIdSecretKeyRef:     ptr.To(secretKey("s3-creds", "access-key-id")),
		SecretAccessKeySecretKeyRef: ptr.To(secretKey("s3-creds", "secret-access-key")),
	}
}

func TestGolden_MariaDB(t *testing.T) {
	obj := CreateMariaDB("mariadb", "databases")
	obj.Spec.Image = "docker-registry1.mariadb.com/library/mariadb:11.8.2"
	obj.Spec.RootPasswordSecretKeyRef = mariadbv1alpha1.GeneratedSecretKeyRef{
		SecretKeySelector: secretKey("mariadb-root", "password"),
		Generate:          true,
	}
	obj.Spec.Database = ptr.To("app")
	obj.Spec.Username = ptr.To("app")
	obj.Spec.PasswordSecretKeyRef = &mariadbv1alpha1.GeneratedSecretKeyRef{
		SecretKeySelector: secretKey("mariadb-app", "password"),
		Generate:          true,
	}
	obj.Spec.Storage = mariadbv1alpha1.Storage{
		Size:             ptr.To(resource.MustParse("10Gi")),
		StorageClassName: "fast",
	}
	obj.Spec.Replicas = 3
	obj.Spec.Galera = &mariadbv1alpha1.Galera{Enabled: true}
	kuretest.Golden(t, "mariadb.yaml", obj)
}

func TestGolden_Backup(t *testing.T) {
	obj := CreateBackup("mariadb-backup", "databases")
	obj.Spec.MariaDBRef = mariaDBRef("mariadb")
	obj.Spec.Compression = mariadbv1alpha1.CompressGzip
	obj.Spec.Storage = mariadbv1alpha1.BackupStorage{S3: s3Storage("logical")}
	obj.Spec.Schedule = &mariadbv1alpha1.Schedule{Cron: "0 2 * * *"}
	obj.Spec.MaxRetention = metav1.Duration{Duration: 720 * time.Hour}
	obj.Spec.Databases = []string{"app"}
	kuretest.Golden(t, "backup.yaml", obj)
}

func TestGolden_PhysicalBackup(t *testing.T) {
	obj := CreatePhysicalBackup("mariadb-physical", "databases")
	obj.Spec.MariaDBRef = mariaDBRef("mariadb")
	obj.Spec.Target = ptr.To(mariadbv1alpha1.PhysicalBackupTargetReplica)
	obj.Spec.Storage = mariadbv1alpha1.PhysicalBackupStorage{S3: s3Storage("physical")}
	obj.Spec.Schedule = &mariadbv1alpha1.PhysicalBackupSchedule{Cron: "0 3 * * 0"}
	obj.Spec.MaxRetention = metav1.Duration{Duration: 2160 * time.Hour}
	kuretest.Golden(t, "physicalbackup.yaml", obj)
}

func TestGolden_Restore(t *testing.T) {
	obj := CreateRestore("mariadb-restore", "databases")
	obj.Spec.MariaDBRef = mariaDBRef("mariadb")
	obj.Spec.BackupRef = &mariadbv1alpha1.LocalObjectReference{Name: "mariadb-backup"}
	obj.Spec.Database = "app"
	obj.Spec.RestartPolicy = corev1.RestartPolicyOnFailure
	kuretest.Golden(t, "restore.yaml", obj)
}

func TestGolden_SqlJob(t *testing.T) {
	obj := CreateSqlJob("create-tables", "databases")
	obj.Spec.MariaDBRef = mariaDBRef("mariadb")
	obj.Spec.Username = "app"
	obj.Spec.PasswordSecretKeyRef = secretKey("mariadb-app", "password")
	obj.Spec.Database = ptr.To("app")
	obj.Spec.Sql = ptr.To("CREATE TABLE IF NOT EXISTS orders (id BIGINT PRIMARY KEY);")
	obj.Spec.DependsOn = []mariadbv1alpha1.LocalObjectReference{{Name: "create-schema"}}
	kuretest.Golden(t, "sqljob.yaml", obj)
}
