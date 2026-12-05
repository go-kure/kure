// Types copied from github.com/VictoriaMetrics/operator/api v0.76.0, operator/v1 (Apache-2.0); see doc.go.

package v1

import (
	"encoding/json"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/go-kure/kure/pkg/errors"
	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

// FieldsListString mirrors the operator's type of the same name.
type FieldsListString string

// UnmarshalJSON reads the value as a string and refuses one whose content does
// not decode into a []string, as the operator's does: an empty string and a JSON
// null value included. The strings "null" and "[null]" decode and are accepted.
func (sf *FieldsListString) UnmarshalJSON(src []byte) error {
	var str string
	if err := json.Unmarshal(src, &str); err != nil {
		return errors.Wrap(err, "cannot parse FieldsListString value as string")
	}
	*sf = FieldsListString(str)

	var a []string
	if err := json.Unmarshal([]byte(str), &a); err != nil {
		return errors.Wrap(err, "cannot unpack FieldsListString as array of strings")
	}
	return nil
}

// OAuth2 mirrors the operator's type of the same name.
type OAuth2 struct {
	ClientIDSecret *corev1.SecretKeySelector `json:"clientIDSecret,omitempty"`

	ClientIDFile string `json:"clientIDFile,omitempty"`

	ClientSecret *corev1.SecretKeySelector `json:"clientSecret,omitempty"`

	ClientSecretFile string `json:"clientSecretFile,omitempty"`

	TokenURL string `json:"tokenURL"`

	Scopes []string `json:"scopes,omitempty"`

	EndpointParams map[string]string `json:"endpointParams,omitempty"`
}

// OTLPGRPCSpec mirrors the operator's type of the same name.
type OTLPGRPCSpec struct {
	ListenPort int32 `json:"listenPort"`

	TLSConfig *TLSServerConfig `json:"tlsConfig,omitempty"`
}

// SyslogServerSpec mirrors the operator's type of the same name.
type SyslogServerSpec struct {
	TCPListeners []*SyslogTCPListener `json:"tcpListeners,omitempty"`

	UDPListeners []*SyslogUDPListener `json:"udpListeners,omitempty"`
}

// SyslogTCPListener mirrors the operator's type of the same name.
type SyslogTCPListener struct {
	ListenPort int32 `json:"listenPort"`

	StreamFields FieldsListString `json:"streamFields,omitempty"`

	IgnoreFields FieldsListString `json:"ignoreFields,omitempty"`

	DecolorizeFields FieldsListString `json:"decolorizeFields,omitempty"`

	TenantID string `json:"tenantID,omitempty"`

	CompressMethod string `json:"compressMethod,omitempty"`

	TLSConfig *TLSServerConfig `json:"tlsConfig,omitempty"`
}

// SyslogUDPListener mirrors the operator's type of the same name.
type SyslogUDPListener struct {
	ListenPort int32 `json:"listenPort"`

	StreamFields FieldsListString `json:"streamFields,omitempty"`

	IgnoreFields FieldsListString `json:"ignoreFields,omitempty"`

	DecolorizeFields FieldsListString `json:"decolorizeFields,omitempty"`

	TenantID string `json:"tenantID,omitempty"`

	CompressMethod string `json:"compressMethod,omitempty"`
}

// TLSConfig mirrors the operator's type of the same name.
type TLSConfig struct {
	CASecret *corev1.SecretKeySelector `json:"caSecretKeyRef,omitempty"`

	CAFile string `json:"caFile,omitempty"`

	CertSecret *corev1.SecretKeySelector `json:"certSecretKeyRef,omitempty"`

	CertFile string `json:"certFile,omitempty"`

	KeySecret *corev1.SecretKeySelector `json:"keySecretKeyRef,omitempty" yaml:"-"`

	KeyFile string `json:"keyFile,omitempty"`

	ServerName string `json:"serverName,omitempty"`

	InsecureSkipVerify bool `json:"insecureSkipVerify,omitempty"`
}

// TLSServerConfig mirrors the operator's type of the same name.
type TLSServerConfig struct {
	CertSecret *corev1.SecretKeySelector `json:"certSecret,omitempty"`

	CertFile string `json:"certFile,omitempty"`

	KeySecret *corev1.SecretKeySelector `json:"keySecret,omitempty"`

	KeyFile string `json:"keyFile,omitempty"`

	MinVersion string `json:"minVersion,omitempty"`

	CipherSuites []string `json:"cipherSuites,omitempty"`
}

// VLAgentK8sCollector mirrors the operator's type of the same name.
type VLAgentK8sCollector struct {
	Enabled bool `json:"enabled,omitempty"`

	LogsPath string `json:"logsPath,omitempty"`

	CheckpointsPath *string `json:"checkpointsPath,omitempty"`

	TenantID string `json:"tenantID,omitempty"`

	IgnoreFields []string `json:"ignoreFields,omitempty"`

	ExcludeFilter string `json:"excludeFilter,omitempty"`

	IncludePodLabels *bool `json:"includePodLabels,omitempty"`

	IncludePodAnnotations *bool `json:"includePodAnnotations,omitempty"`

	IncludeNodeLabels *bool `json:"includeNodeLabels,omitempty"`

	IncludeNodeAnnotations *bool `json:"includeNodeAnnotations,omitempty"`

	DecolorizeFields []string `json:"decolorizeFields,omitempty"`

	StreamFields []string `json:"streamFields,omitempty"`

	MsgFields []string `json:"msgFields,omitempty"`

	TimeFields []string `json:"timeFields,omitempty"`

	ExtraFields string `json:"extraFields,omitempty"`
}

// VLAgentRemoteWriteSettings mirrors the operator's type of the same name.
type VLAgentRemoteWriteSettings struct {
	MaxBlockSize *vmv1beta1.BytesString `json:"maxBlockSize,omitempty"`

	MaxDiskUsagePerURL *vmv1beta1.BytesString `json:"maxDiskUsagePerURL,omitempty"`

	Queues *int32 `json:"queues,omitempty"`

	ShowURL *bool `json:"showURL,omitempty"`

	TmpDataPath *string `json:"tmpDataPath,omitempty"`

	FlushInterval *string `json:"flushInterval,omitempty"`
}

// VLAgentRemoteWriteSpec mirrors the operator's type of the same name.
type VLAgentRemoteWriteSpec struct {
	URL string `json:"url"`

	BasicAuth *vmv1beta1.BasicAuth `json:"basicAuth,omitempty"`

	BearerTokenSecret *corev1.SecretKeySelector `json:"bearerTokenSecret,omitempty"`

	BearerTokenPath string `json:"bearerTokenPath,omitempty"`

	OAuth2 *OAuth2 `json:"oauth2,omitempty"`

	TLSConfig *TLSConfig `json:"tlsConfig,omitempty"`

	SendTimeout *string `json:"sendTimeout,omitempty"`

	Headers []string `json:"headers,omitempty"`

	MaxDiskUsage *vmv1beta1.BytesString `json:"maxDiskUsage,omitempty"`

	ProxyURL *string `json:"proxyURL,omitempty"`
}

// VLAgentSpec mirrors the operator's type of the same name.
type VLAgentSpec struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	RemoteWrite []VLAgentRemoteWriteSpec `json:"remoteWrite"`

	RemoteWriteSettings *VLAgentRemoteWriteSettings `json:"remoteWriteSettings,omitempty"`

	TmpDataPath *string `json:"tmpDataPath,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	Storage *vmv1beta1.StorageSpec `json:"storage,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	SyslogSpec *SyslogServerSpec `json:"syslogSpec,omitempty"`

	K8sCollector VLAgentK8sCollector `json:"k8sCollector,omitempty"`

	License *vmv1beta1.License `json:"license,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty"`

	VPA                        *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`
	vmv1beta1.CommonAppsParams `json:",inline,omitempty"`
}

// VLClusterSpec mirrors the operator's type of the same name.
type VLClusterSpec struct {
	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	ClusterVersion string `json:"clusterVersion,omitempty"`

	ClusterDomainName string `json:"clusterDomainName,omitempty"`

	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`

	VLInsert  *VLInsert  `json:"vlinsert,omitempty"`
	VLSelect  *VLSelect  `json:"vlselect,omitempty"`
	VLStorage *VLStorage `json:"vlstorage,omitempty"`

	License *vmv1beta1.License `json:"license,omitempty"`

	Paused bool `json:"paused,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty"`

	UseStrictSecurity *bool `json:"useStrictSecurity,omitempty"`

	RequestsLoadBalancer vmv1beta1.VMAuthLoadBalancer `json:"requestsLoadBalancer,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`
}

// VLInsert mirrors the operator's type of the same name.
type VLInsert struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	HPA *vmv1beta1.EmbeddedHPA `json:"hpa,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	SyslogSpec *SyslogServerSpec `json:"syslogSpec,omitempty"`

	UpdateStrategy *appsv1.DeploymentStrategyType `json:"updateStrategy,omitempty"`

	RollingUpdate *appsv1.RollingUpdateDeployment `json:"rollingUpdate,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline"`
}

// VLSelect mirrors the operator's type of the same name.
type VLSelect struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	HPA *vmv1beta1.EmbeddedHPA `json:"hpa,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	UpdateStrategy *appsv1.DeploymentStrategyType `json:"updateStrategy,omitempty"`

	RollingUpdate *appsv1.RollingUpdateDeployment `json:"rollingUpdate,omitempty"`

	ExtraStorageNodes []VLStorageNode `json:"extraStorageNodes,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline"`
}

// VLSingleSpec mirrors the operator's type of the same name.
type VLSingleSpec struct {
	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	StorageDataPath string `json:"storageDataPath,omitempty"`

	Storage *corev1.PersistentVolumeClaimSpec `json:"storage,omitempty"`

	StorageMetadata vmv1beta1.EmbeddedObjectMetadata `json:"storageMetadata,omitempty"`

	RemovePvcAfterDelete bool `json:"removePvcAfterDelete,omitempty"`

	RetentionPeriod string `json:"retentionPeriod,omitempty"`

	RetentionMaxDiskSpaceUsageBytes vmv1beta1.BytesString `json:"retentionMaxDiskSpaceUsageBytes,omitempty"`

	FutureRetention string `json:"futureRetention,omitempty"`

	License *vmv1beta1.License `json:"license,omitempty"`

	LogNewStreams bool `json:"logNewStreams,omitempty"`

	LogIngestedRows bool `json:"logIngestedRows,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty"`

	ComponentVersion string `json:"componentVersion,omitempty"`

	SyslogSpec *SyslogServerSpec `json:"syslogSpec,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`
}

// VLStorage mirrors the operator's type of the same name.
type VLStorage struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	RetentionPeriod string `json:"retentionPeriod,omitempty"`

	RetentionMaxDiskSpaceUsageBytes vmv1beta1.BytesString `json:"retentionMaxDiskSpaceUsageBytes,omitempty"`

	FutureRetention string `json:"futureRetention,omitempty"`

	LogNewStreams bool `json:"logNewStreams,omitempty"`

	LogIngestedRows bool `json:"logIngestedRows,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	HPA *vmv1beta1.EmbeddedHPA `json:"hpa,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	StorageDataPath string `json:"storageDataPath,omitempty"`

	Storage *vmv1beta1.StorageSpec `json:"storage,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	MaintenanceInsertNodeIDs []int32 `json:"maintenanceInsertNodeIDs,omitempty"`

	MaintenanceSelectNodeIDs []int32 `json:"maintenanceSelectNodeIDs,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline"`

	RollingUpdateStrategyBehavior *vmv1beta1.StatefulSetUpdateStrategyBehavior `json:"rollingUpdateStrategyBehavior,omitempty"`
}

// VLStorageNode mirrors the operator's type of the same name.
type VLStorageNode struct {
	Addr string `json:"addr"`
}

// VTAgentRemoteWriteSettings mirrors the operator's type of the same name.
type VTAgentRemoteWriteSettings struct {
	MaxBlockSize *vmv1beta1.BytesString `json:"maxBlockSize,omitempty"`

	MaxDiskUsagePerURL *vmv1beta1.BytesString `json:"maxDiskUsagePerURL,omitempty"`

	Queues *int32 `json:"queues,omitempty"`

	ShowURL *bool `json:"showURL,omitempty"`

	TmpDataPath *string `json:"tmpDataPath,omitempty"`

	FlushInterval *string `json:"flushInterval,omitempty"`
}

// VTAgentRemoteWriteSpec mirrors the operator's type of the same name.
type VTAgentRemoteWriteSpec struct {
	URL string `json:"url"`

	Format *string `json:"format,omitempty"`

	BasicAuth *vmv1beta1.BasicAuth `json:"basicAuth,omitempty"`

	BearerTokenSecret *corev1.SecretKeySelector `json:"bearerTokenSecret,omitempty"`

	BearerTokenPath string `json:"bearerTokenPath,omitempty"`

	OAuth2 *OAuth2 `json:"oauth2,omitempty"`

	TLSConfig *TLSConfig `json:"tlsConfig,omitempty"`

	SendTimeout *string `json:"sendTimeout,omitempty"`

	Headers []string `json:"headers,omitempty"`

	MaxDiskUsage *vmv1beta1.BytesString `json:"maxDiskUsage,omitempty"`

	ProxyURL *string `json:"proxyURL,omitempty"`
}

// VTAgentSpec mirrors the operator's type of the same name.
type VTAgentSpec struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	RemoteWrite []VTAgentRemoteWriteSpec `json:"remoteWrite"`

	RemoteWriteSettings *VTAgentRemoteWriteSettings `json:"remoteWriteSettings,omitempty"`

	TmpDataPath *string `json:"tmpDataPath,omitempty"`

	GRPCSpec *OTLPGRPCSpec `json:"grpcSpec,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	Storage *vmv1beta1.StorageSpec `json:"storage,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	VPA                        *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`
	vmv1beta1.CommonAppsParams `json:",inline,omitempty"`
}

// VTClusterSpec mirrors the operator's type of the same name.
type VTClusterSpec struct {
	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	ClusterVersion string `json:"clusterVersion,omitempty"`

	ClusterDomainName string `json:"clusterDomainName,omitempty"`

	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`

	Insert  *VTInsert  `json:"insert,omitempty"`
	Select  *VTSelect  `json:"select,omitempty"`
	Storage *VTStorage `json:"storage,omitempty"`

	Paused bool `json:"paused,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty"`

	UseStrictSecurity *bool `json:"useStrictSecurity,omitempty"`

	RequestsLoadBalancer vmv1beta1.VMAuthLoadBalancer `json:"requestsLoadBalancer,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`
}

// VTInsert mirrors the operator's type of the same name.
type VTInsert struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	GRPCSpec *OTLPGRPCSpec `json:"grpcSpec,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	HPA *vmv1beta1.EmbeddedHPA `json:"hpa,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	UpdateStrategy *appsv1.DeploymentStrategyType `json:"updateStrategy,omitempty"`

	RollingUpdate *appsv1.RollingUpdateDeployment `json:"rollingUpdate,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline"`
}

// VTSelect mirrors the operator's type of the same name.
type VTSelect struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	HPA *vmv1beta1.EmbeddedHPA `json:"hpa,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	UpdateStrategy *appsv1.DeploymentStrategyType `json:"updateStrategy,omitempty"`

	RollingUpdate *appsv1.RollingUpdateDeployment `json:"rollingUpdate,omitempty"`

	ExtraStorageNodes []VTStorageNode `json:"extraStorageNodes,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline"`
}

// VTSingleSpec mirrors the operator's type of the same name.
type VTSingleSpec struct {
	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	StorageDataPath string `json:"storageDataPath,omitempty"`

	Storage *corev1.PersistentVolumeClaimSpec `json:"storage,omitempty"`

	StorageMetadata vmv1beta1.EmbeddedObjectMetadata `json:"storageMetadata,omitempty"`

	RemovePvcAfterDelete bool `json:"removePvcAfterDelete,omitempty"`

	RetentionPeriod string `json:"retentionPeriod,omitempty"`

	RetentionMaxDiskSpaceUsageBytes vmv1beta1.BytesString `json:"retentionMaxDiskSpaceUsageBytes,omitempty"`

	FutureRetention string `json:"futureRetention,omitempty"`

	LogNewStreams bool `json:"logNewStreams,omitempty"`

	LogIngestedRows bool `json:"logIngestedRows,omitempty"`

	GRPCSpec *OTLPGRPCSpec `json:"grpcSpec,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty"`

	ComponentVersion string `json:"componentVersion,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`
}

// VTStorage mirrors the operator's type of the same name.
type VTStorage struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	RetentionPeriod string `json:"retentionPeriod,omitempty"`

	RetentionMaxDiskSpaceUsageBytes vmv1beta1.BytesString `json:"retentionMaxDiskSpaceUsageBytes,omitempty"`

	FutureRetention string `json:"futureRetention,omitempty"`

	LogNewStreams bool `json:"logNewStreams,omitempty"`

	LogIngestedRows bool `json:"logIngestedRows,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	HPA *vmv1beta1.EmbeddedHPA `json:"hpa,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	StorageDataPath string `json:"storageDataPath,omitempty"`

	Storage *vmv1beta1.StorageSpec `json:"storage,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	MaintenanceInsertNodeIDs []int32 `json:"maintenanceInsertNodeIDs,omitempty"`

	MaintenanceSelectNodeIDs []int32 `json:"maintenanceSelectNodeIDs,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline"`

	RollingUpdateStrategyBehavior *vmv1beta1.StatefulSetUpdateStrategyBehavior `json:"rollingUpdateStrategyBehavior,omitempty"`
}

// VTStorageNode mirrors the operator's type of the same name.
type VTStorageNode struct {
	Addr string `json:"addr"`
}
