package kubernetes

import (
	"sync"

	volsyncv1alpha1 "github.com/backube/volsync/api/v1alpha1"
	cmacme "github.com/cert-manager/cert-manager/pkg/apis/acme/v1"
	certv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	cmmeta "github.com/cert-manager/cert-manager/pkg/apis/meta/v1"
	ciliumv2 "github.com/cilium/cilium/pkg/k8s/apis/cilium.io/v2"
	cnpgv1 "github.com/cloudnative-pg/cloudnative-pg/api/v1"
	barmanv1 "github.com/cloudnative-pg/plugin-barman-cloud/api/v1"
	fluxv1 "github.com/controlplaneio-fluxcd/flux-operator/api/v1"
	esv1 "github.com/external-secrets/external-secrets/apis/externalsecrets/v1"
	helmv2 "github.com/fluxcd/helm-controller/api/v2"
	imagev1 "github.com/fluxcd/image-automation-controller/api/v1"
	reflectorv1 "github.com/fluxcd/image-reflector-controller/api/v1"
	kustv1 "github.com/fluxcd/kustomize-controller/api/v1"
	notificationv1 "github.com/fluxcd/notification-controller/api/v1"
	notificationv1beta3 "github.com/fluxcd/notification-controller/api/v1beta3" //nolint:staticcheck // SA1019: still registered so v1beta3 manifests parse; constructors build v1
	sourcev1 "github.com/fluxcd/source-controller/api/v1"
	sourceWatcherv1beta1 "github.com/fluxcd/source-watcher/api/v2/v1beta1"
	mariadbv1alpha1 "github.com/mariadb-operator/mariadb-operator/v26/api/v1alpha1"
	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	garagev1beta1 "github.com/rajsinghtech/garage-operator/api/v1beta1"
	metallbv1beta1 "go.universe.tf/metallb/api/v1beta1"
	metallbv1beta2 "go.universe.tf/metallb/api/v1beta2"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	flowcontrolv1 "k8s.io/api/flowcontrol/v1"
	netv1 "k8s.io/api/networking/v1"
	nodev1 "k8s.io/api/node/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	resourcev1 "k8s.io/api/resource/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	storv1 "k8s.io/api/storage/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
	apiregistrationv1 "k8s.io/kube-aggregator/pkg/apis/apiregistration/v1"
	gwapiv1 "sigs.k8s.io/gateway-api/apis/v1"

	vmv1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1"
	vmv1alpha1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1alpha1"
	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

var (
	Scheme       = runtime.NewScheme()
	Codecs       = serializer.NewCodecFactory(Scheme)
	registerOnce sync.Once
	registerErr  error
)

// addSchemeFunc is a function that adds types to a scheme
type addSchemeFunc func(*runtime.Scheme) error

// RegisterSchemes adds the Kubernetes built-in types and every custom resource
// family kure builds for to Scheme: Flux (source, source-watcher, kustomize,
// helm, notification, image and the Flux operator), cert-manager, External
// Secrets, Gateway API, MetalLB, the Prometheus Operator, VolSync,
// CloudNativePG, plugin-barman-cloud, Cilium, the MariaDB operator (all of
// k8s.mariadb.com/v1alpha1 but MaxScale), the Garage operator (GarageBucket and
// GarageKey of garage.rajsingh.info/v1beta1 only) and the VictoriaMetrics
// operator (kure's own copy of its types,
// pkg/kubernetes/victoriametrics/api/v1beta1, api/v1 and api/v1alpha1).
// The registration is performed only once. The first non-nil error returned by
// any AddToScheme call is cached and returned on subsequent invocations.
func RegisterSchemes() error {
	registerOnce.Do(func() {
		registerErr = registerAllSchemes()
	})
	return registerErr
}

// addMariaDBToScheme registers the k8s.mariadb.com/v1alpha1 kinds with their
// list types, all but MaxScale. The upstream AddToScheme registers MaxScale too,
// so this lists the types itself; TestScheme_MariaDBMatchesUpstreamLessMaxScale
// fails when an upstream release adds a kind this list does not name.
func addMariaDBToScheme(s *runtime.Scheme) error {
	gv := mariadbv1alpha1.GroupVersion
	s.AddKnownTypes(gv,
		&mariadbv1alpha1.Backup{}, &mariadbv1alpha1.BackupList{},
		&mariadbv1alpha1.Connection{}, &mariadbv1alpha1.ConnectionList{},
		&mariadbv1alpha1.Database{}, &mariadbv1alpha1.DatabaseList{},
		&mariadbv1alpha1.ExternalMariaDB{}, &mariadbv1alpha1.ExternalMariaDBList{},
		&mariadbv1alpha1.Grant{}, &mariadbv1alpha1.GrantList{},
		&mariadbv1alpha1.MariaDB{}, &mariadbv1alpha1.MariaDBList{},
		&mariadbv1alpha1.PhysicalBackup{}, &mariadbv1alpha1.PhysicalBackupList{},
		&mariadbv1alpha1.PointInTimeRecovery{}, &mariadbv1alpha1.PointInTimeRecoveryList{},
		&mariadbv1alpha1.Restore{}, &mariadbv1alpha1.RestoreList{},
		&mariadbv1alpha1.SqlJob{}, &mariadbv1alpha1.SqlJobList{},
		&mariadbv1alpha1.User{}, &mariadbv1alpha1.UserList{},
	)
	metav1.AddToGroupVersion(s, gv)
	return nil
}

// addGarageToScheme registers GarageBucket and GarageKey of
// garage.rajsingh.info/v1beta1 with their list types. The upstream AddToScheme
// also registers the operator's cluster, node, admin token, replication and
// reference grant kinds, which kure does not cover, so this lists the types.
func addGarageToScheme(s *runtime.Scheme) error {
	gv := garagev1beta1.GroupVersion
	s.AddKnownTypes(gv,
		&garagev1beta1.GarageBucket{}, &garagev1beta1.GarageBucketList{},
		&garagev1beta1.GarageKey{}, &garagev1beta1.GarageKeyList{},
	)
	metav1.AddToGroupVersion(s, gv)
	return nil
}

// addBarmanToScheme adapts plugin-barman-cloud's AddKnownTypes, which has no
// error return, to the addSchemeFunc signature the registration loop expects.
func addBarmanToScheme(s *runtime.Scheme) error {
	barmanv1.AddKnownTypes(s)
	return nil
}

// registerAllSchemes registers all schemes and returns the first error encountered
func registerAllSchemes() error {
	// List of all AddToScheme functions to register
	schemeFuncs := []addSchemeFunc{
		corev1.AddToScheme,
		appsv1.AddToScheme,
		autoscalingv2.AddToScheme,
		rbacv1.AddToScheme,
		batchv1.AddToScheme,
		policyv1.AddToScheme,
		netv1.AddToScheme,
		storv1.AddToScheme,
		schedulingv1.AddToScheme,
		discoveryv1.AddToScheme,
		coordinationv1.AddToScheme,
		nodev1.AddToScheme,
		resourcev1.AddToScheme,
		flowcontrolv1.AddToScheme,
		admissionregistrationv1.AddToScheme,
		apiextensionsv1.AddToScheme,
		apiregistrationv1.AddToScheme,
		cmacme.AddToScheme,
		certv1.AddToScheme,
		cmmeta.AddToScheme,
		fluxv1.AddToScheme,
		helmv2.AddToScheme,
		imagev1.AddToScheme,
		reflectorv1.AddToScheme,
		kustv1.AddToScheme,
		notificationv1.AddToScheme,
		notificationv1beta3.AddToScheme,
		sourcev1.AddToScheme,
		sourceWatcherv1beta1.AddToScheme,
		esv1.AddToScheme,
		metallbv1beta1.AddToScheme,
		metallbv1beta2.AddToScheme,
		gwapiv1.Install,
		monitoringv1.AddToScheme,
		volsyncv1alpha1.AddToScheme,
		cnpgv1.AddToScheme,
		addBarmanToScheme,
		ciliumv2.AddToScheme,
		addMariaDBToScheme,
		addGarageToScheme,
		vmv1beta1.AddToScheme,
		vmv1.AddToScheme,
		vmv1alpha1.AddToScheme,
	}

	// Register each scheme, returning the first error
	for _, addScheme := range schemeFuncs {
		if err := addScheme(Scheme); err != nil {
			return err
		}
	}

	return nil
}
