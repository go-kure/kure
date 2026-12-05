// Types copied from github.com/VictoriaMetrics/operator/api v0.76.0, operator/v1 (Apache-2.0); see doc.go.

package v1

import (
	"encoding/json"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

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

// VMAnomalyHTTPClientSpec mirrors the operator's type of the same name.
type VMAnomalyHTTPClientSpec struct {
	HealthPath string `json:"healthPath,omitempty" yaml:"health_path,omitempty"`

	Timeout string `json:"timeout,omitempty" yaml:"timeout,omitempty"`

	TenantID string `json:"tenantID,omitempty" yaml:"tenant_id,omitempty"`

	BasicAuth *vmv1beta1.BasicAuth `json:"basicAuth,omitempty" yaml:"-"`

	TLSConfig *vmv1beta1.TLSConfig `json:"tlsConfig,omitempty" yaml:"-"`

	BearerAuth *vmv1beta1.BearerAuth `json:"bearer,omitempty" yaml:"-"`
}

// VMAnomalyMonitoringPullSpec mirrors the operator's type of the same name.
type VMAnomalyMonitoringPullSpec struct {
	Port string `json:"port"`
}

// VMAnomalyMonitoringPushSpec mirrors the operator's type of the same name.
type VMAnomalyMonitoringPushSpec struct {
	URL string `json:"url" yaml:"url"`

	PushFrequency string `json:"pushFrequency,omitempty" yaml:"push_frequency,omitempty"`

	ExtraLabels map[string]string `json:"extraLabels,omitempty" yaml:"extra_labels,omitempty"`

	VMAnomalyHTTPClientSpec `json:",inline" yaml:",inline"`
}

// VMAnomalyMonitoringSpec mirrors the operator's type of the same name.
type VMAnomalyMonitoringSpec struct {
	Pull *VMAnomalyMonitoringPullSpec `json:"pull,omitempty" yaml:"pull,omitempty"`

	Push *VMAnomalyMonitoringPushSpec `json:"push,omitempty" yaml:"push,omitempty"`
}

// VMAnomalyReadersSpec mirrors the operator's type of the same name.
type VMAnomalyReadersSpec struct {
	Class string `json:"class,omitempty" yaml:"class,omitempty"`

	DatasourceURL string `json:"datasourceURL" yaml:"datasource_url,omitempty"`

	SamplingPeriod string `json:"samplingPeriod" yaml:"sampling_period,omitempty"`

	QueryRangePath string `json:"queryRangePath,omitempty" yaml:"query_range_path,omitempty"`

	ExtraFilters []string `json:"extraFilters,omitempty" yaml:"extra_filters,omitempty"`

	FetchTimeout string `json:"fetchTimeout,omitempty" yaml:"fetch_timeout,omitempty"`

	ProcessingTimeout string `json:"processingTimeout,omitempty" yaml:"processing_timeout,omitempty"`

	QueryFromLastSeenTimestamp bool `json:"queryFromLastSeenTimestamp,omitempty" yaml:"query_from_last_seen_timestamp,omitempty"`

	QueryLastSeenMaxLookback string `json:"queryLastSeenMaxLookback,omitempty" yaml:"query_last_seen_max_lookback,omitempty"`

	LatencyOffset string `json:"latencyOffset,omitempty" yaml:"latency_offset,omitempty"`

	Offset string `json:"offset,omitempty" yaml:"offset,omitempty"`

	MaxPointsPerQuery int `json:"maxPointsPerQuery,omitempty" yaml:"max_points_per_query,omitempty"`

	SeriesProcessingBatchSize int `json:"seriesProcessingBatchSize,omitempty" yaml:"series_processing_batch_size,omitempty"`

	Workers int `json:"workers,omitempty" yaml:"workers,omitempty"`

	Timezone string `json:"tz,omitempty" yaml:"tz,omitempty"`

	DataRange []string `json:"dataRange,omitempty" yaml:"data_range,omitempty"`

	VMAnomalyHTTPClientSpec `json:",inline" yaml:",inline"`
}

// VMAnomalyServerSpec mirrors the operator's type of the same name.
type VMAnomalyServerSpec struct {
	Addr string `json:"addr,omitempty" yaml:"addr,omitempty"`

	Port string `json:"port,omitempty" yaml:"port,omitempty"`

	PathPrefix string `json:"pathPrefix,omitempty" yaml:"path_prefix,omitempty"`

	MaxConcurrentTasks int `json:"maxConcurrentTasks,omitempty" yaml:"max_concurrent_tasks,omitempty"`

	UIDefaultState string `json:"uiDefaultState,omitempty" yaml:"ui_default_state,omitempty"`

	UseReaderConnectionSettings bool `json:"useReaderConnectionSettings,omitempty" yaml:"use_reader_connection_settings,omitempty"`

	TLSConfig *vmv1beta1.TLSConfig `json:"tlsConfig,omitempty" yaml:"-"`
}

// VMAnomalySpec mirrors the operator's type of the same name.
type VMAnomalySpec struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	ShardCount *int32 `json:"shardCount,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	ConfigRawYaml string `json:"configRawYaml,omitempty"`

	ConfigSecret *corev1.SecretKeySelector `json:"configSecret,omitempty"`

	Reader *VMAnomalyReadersSpec `json:"reader"`

	Writer *VMAnomalyWritersSpec `json:"writer"`

	Storage *vmv1beta1.StorageSpec `json:"storage,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	Monitoring *VMAnomalyMonitoringSpec `json:"monitoring,omitempty"`

	Server *VMAnomalyServerSpec `json:"server,omitempty"`

	SelectAllByDefault bool `json:"selectAllByDefault,omitempty"`

	ConfigSelector *metav1.LabelSelector `json:"configSelector,omitempty"`

	ConfigNamespaceSelector *metav1.LabelSelector `json:"configNamespaceSelector,omitempty"`

	License *vmv1beta1.License `json:"license,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline,omitempty"`
}

// VMAnomalyVMWriterMetricFormatSpec mirrors the operator's type of the same
// name.
type VMAnomalyVMWriterMetricFormatSpec struct {
	Name string `json:"__name__" yaml:"__name__"`

	For string `json:"for" yaml:"for"`

	ExtraLabels map[string]string `json:"extraLabels,omitempty" yaml:"extra_labels,omitempty"`
}

// VMAnomalyWritersSpec mirrors the operator's type of the same name.
type VMAnomalyWritersSpec struct {
	DatasourceURL string `json:"datasourceURL" yaml:"datasource_url,omitempty"`

	MetricFormat VMAnomalyVMWriterMetricFormatSpec `json:"metricFormat,omitempty" yaml:"metric_format,omitempty"`

	ConnectionRetryAttempts int `json:"connectionRetryAttempts,omitempty" yaml:"connection_retry_attempts,omitempty"`

	BatchMaxSeries int `json:"batchMaxSeries,omitempty" yaml:"batch_max_series,omitempty"`

	BatchMaxBytes int `json:"batchMaxBytes,omitempty" yaml:"batch_max_bytes,omitempty"`

	MetricPrefixCacheMaxEntries *int `json:"metricPrefixCacheMaxEntries,omitempty" yaml:"metric_prefix_cache_max_entries,omitempty"`

	VMAnomalyHTTPClientSpec `json:",inline,omitempty" yaml:",inline,omitempty"`
}

// VMEstimatorSelect mirrors the operator's type of the same name.
type VMEstimatorSelect struct {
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

	vmv1beta1.CommonAppsParams `json:",inline"`
}

// VMEstimatorSpec mirrors the operator's type of the same name.
type VMEstimatorSpec struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	ClusterDomainName string `json:"clusterDomainName,omitempty"`

	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	UseStrictSecurity *bool `json:"useStrictSecurity,omitempty"`

	Paused bool `json:"paused,omitempty"`

	Streams []VMEstimatorStream `json:"streams,omitempty"`

	StreamsConfigMap *corev1.ConfigMapKeySelector `json:"streamsConfigMap,omitempty"`

	Storage *VMEstimatorStorage `json:"storage,omitempty"`

	Select *VMEstimatorSelect `json:"select,omitempty"`
}

// VMEstimatorStorage mirrors the operator's type of the same name.
type VMEstimatorStorage struct {
	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	ServiceSpec *vmv1beta1.AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *vmv1beta1.VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *vmv1beta1.EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	RollingUpdateStrategyBehavior *vmv1beta1.StatefulSetUpdateStrategyBehavior `json:"rollingUpdateStrategyBehavior,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline"`

	vmv1beta1.CommonConfigReloaderParams `json:",inline"`
}

// VMEstimatorStream mirrors the operator's type of the same name.
type VMEstimatorStream struct {
	Interval string `json:"interval,omitempty" yaml:"interval,omitempty"`

	CalculateChurn bool `json:"calculate_churn,omitempty" yaml:"calculate_churn,omitempty"`

	Filter string `json:"filter,omitempty" yaml:"filter,omitempty"`

	GroupBy []string `json:"group_by,omitempty" yaml:"group_by,omitempty"`

	GroupLimit int32 `json:"group_limit,omitempty" yaml:"group_limit,omitempty"`

	Buckets int32 `json:"buckets,omitempty" yaml:"buckets,omitempty"`

	HLLPrecision int32 `json:"hll_precision,omitempty" yaml:"hll_precision,omitempty"`

	HLLSparse *bool `json:"hll_sparse,omitempty" yaml:"hll_sparse,omitempty"`

	Labels map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`

	MinCardinality int64 `json:"min_cardinality,omitempty" yaml:"min_cardinality,omitempty"`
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
