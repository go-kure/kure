// Types copied from github.com/VictoriaMetrics/operator/api v0.76.0, operator/v1beta1 (Apache-2.0); see doc.go.

package v1beta1

import (
	"bytes"
	"encoding/json"
	"reflect"
	"regexp"
	"strconv"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	gwapiv1 "sigs.k8s.io/gateway-api/apis/v1"

	"github.com/go-kure/kure/pkg/errors"
)

// APIServerConfig mirrors the operator's type of the same name.
type APIServerConfig struct {
	Host            string         `json:"host"`
	BasicAuth       *BasicAuth     `json:"basicAuth,omitempty"`
	BearerToken     string         `json:"bearerToken,omitempty"`
	BearerTokenFile string         `json:"bearerTokenFile,omitempty"`
	TLSConfig       *TLSConfig     `json:"tlsConfig,omitempty"`
	Authorization   *Authorization `json:"authorization,omitempty"`
}

// AWS mirrors the operator's type of the same name.
type AWS struct {
	EC2Endpoint string `json:"ec2Endpoint,omitempty"`
	Region      string `json:"region,omitempty"`
	RoleARN     string `json:"roleARN,omitempty"`
	Service     string `json:"service,omitempty"`
	STSEndpoint string `json:"stsEndpoint,omitempty"`
	UseSigv4    bool   `json:"useSigv4,omitempty"`
}

// AdditionalServiceSpec mirrors the operator's type of the same name.
type AdditionalServiceSpec struct {
	UseAsDefault           bool `json:"useAsDefault,omitempty"`
	EmbeddedObjectMetadata `json:"metadata,omitempty"`
	Spec                   corev1.ServiceSpec `json:"spec"`
}

// ArbitraryFSAccessThroughSMsConfig mirrors the operator's type of the same name.
type ArbitraryFSAccessThroughSMsConfig struct {
	Deny bool `json:"deny,omitempty"`
}

// AttachMetadata mirrors the operator's type of the same name.
type AttachMetadata struct {
	Node      *bool `json:"node,omitempty"`
	Namespace *bool `json:"namespace,omitempty"`
}

// Authorization mirrors the operator's type of the same name.
type Authorization struct {
	Type            string                    `json:"type,omitempty"`
	Credentials     *corev1.SecretKeySelector `json:"credentials,omitempty"`
	CredentialsFile string                    `json:"credentialsFile,omitempty" yaml:"credentials_file,omitempty"`
}

// BasicAuth mirrors the operator's type of the same name.
type BasicAuth struct {
	Username     corev1.SecretKeySelector `json:"username,omitempty"`
	Password     corev1.SecretKeySelector `json:"password,omitempty"`
	PasswordFile string                   `json:"password_file,omitempty" yaml:"password_file,omitempty"`
}

// BearerAuth mirrors the operator's type of the same name.
type BearerAuth struct {
	TokenFilePath string                    `json:"bearerTokenFile,omitempty"`
	TokenSecret   *corev1.SecretKeySelector `json:"bearerTokenSecret,omitempty"`
}

// BytesString mirrors the operator's type of the same name.
type BytesString string

var bytesStringRe = regexp.MustCompile(`^[0-9]+(kb|mb|gb|tb|KB|MB|GB|TB|KiB|MiB|GiB|TiB)?$`)

func (bs *BytesString) UnmarshalJSON(data []byte) error {
	// A null reads as absent. The operator's method parses it as the integer 0:
	// see doc.go.
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return nil
	}
	if data[0] == '"' {
		var strV string
		if err := json.Unmarshal(data, &strV); err != nil {
			return errors.Wrap(err, "cannot parse string value")
		}
		if !bytesStringRe.MatchString(strV) {
			return errors.Errorf("bytes value=%q must match pattern=%q", strV, bytesStringRe)
		}
		*bs = BytesString(strV)
		return nil
	}

	var iv int64
	if err := json.Unmarshal(data, &iv); err != nil {
		return errors.Wrap(err, "cannot parse BytesString as integer or string")
	}
	sv := strconv.FormatInt(iv, 10)
	*bs = BytesString(sv)
	return nil
}

func (bs *BytesString) MarshalJSON() ([]byte, error) {
	// An empty value writes null, which UnmarshalJSON reads back as absent. The
	// operator's method returns no bytes here, which encoding/json refuses, so
	// a set pointer to "" broke the encoding of the whole object: see doc.go.
	if bs == nil || len(*bs) == 0 {
		return []byte("null"), nil
	}
	bsStr := string(*bs)
	iv, err := strconv.ParseInt(bsStr, 10, 64)
	if err == nil {
		return json.Marshal(iv)
	}
	return json.Marshal(bsStr)
}

// CRDRef mirrors the operator's type of the same name.
type CRDRef struct {
	Kind           string `json:"kind"`
	NamespacedName `json:",inline"`

	Objects []NamespacedName `json:"objects,omitempty"`
}

// Certs mirrors the operator's type of the same name.
type Certs struct {
	CertSecretRef *corev1.SecretKeySelector `json:"cert_secret_ref,omitempty"`

	CertFile string `json:"cert_file,omitempty"`

	KeySecretRef *corev1.SecretKeySelector `json:"key_secret_ref,omitempty"`

	KeyFile string `json:"key_file,omitempty"`
}

// CommonAppsParams mirrors the operator's type of the same name.
type CommonAppsParams struct {
	Affinity                            *corev1.Affinity                  `json:"affinity,omitempty"`
	Tolerations                         []corev1.Toleration               `json:"tolerations,omitempty"`
	SchedulerName                       string                            `json:"schedulerName,omitempty"`
	RuntimeClassName                    *string                           `json:"runtimeClassName,omitempty"`
	HostAliases                         []corev1.HostAlias                `json:"hostAliases,omitempty"`
	HostAliasesUnderScore               []corev1.HostAlias                `json:"host_aliases,omitempty"`
	PriorityClassName                   string                            `json:"priorityClassName,omitempty"`
	HostNetwork                         bool                              `json:"hostNetwork,omitempty"`
	DNSPolicy                           corev1.DNSPolicy                  `json:"dnsPolicy,omitempty"`
	DNSConfig                           *corev1.PodDNSConfig              `json:"dnsConfig,omitempty"`
	EnableServiceLinks                  *bool                             `json:"enableServiceLinks,omitempty"`
	NodeSelector                        map[string]string                 `json:"nodeSelector,omitempty"`
	SecurityContext                     *SecurityContext                  `json:"securityContext,omitempty"`
	TopologySpreadConstraints           []corev1.TopologySpreadConstraint `json:"topologySpreadConstraints,omitempty"`
	ImagePullSecrets                    []corev1.LocalObjectReference     `json:"imagePullSecrets,omitempty"`
	ReadinessGates                      []corev1.PodReadinessGate         `json:"readinessGates,omitempty"`
	MinReadySeconds                     int32                             `json:"minReadySeconds,omitempty"`
	ReplicaCount                        *int32                            `json:"replicaCount,omitempty"`
	RevisionHistoryLimitCount           *int32                            `json:"revisionHistoryLimitCount,omitempty"`
	Containers                          []corev1.Container                `json:"containers,omitempty"`
	InitContainers                      []corev1.Container                `json:"initContainers,omitempty"`
	Secrets                             []string                          `json:"secrets,omitempty"`
	ConfigMaps                          []string                          `json:"configMaps,omitempty"`
	Volumes                             []corev1.Volume                   `json:"volumes,omitempty"`
	VolumeMounts                        []corev1.VolumeMount              `json:"volumeMounts,omitempty"`
	ExtraArgs                           map[string]string                 `json:"extraArgs,omitempty"`
	ExtraEnvs                           []corev1.EnvVar                   `json:"extraEnvs,omitempty"`
	Paused                              bool                              `json:"paused,omitempty"`
	DisableAutomountServiceAccountToken bool                              `json:"disableAutomountServiceAccountToken,omitempty"`
	ExtraEnvsFrom                       []corev1.EnvFromSource            `json:"extraEnvsFrom,omitempty"`
	Image                               Image                             `json:"image,omitempty"`
	Resources                           corev1.ResourceRequirements       `json:"resources,omitempty"`
	UseDefaultResources                 *bool                             `json:"useDefaultResources,omitempty"`
	Port                                string                            `json:"port,omitempty"`
	UseStrictSecurity                   *bool                             `json:"useStrictSecurity,omitempty"`
	DisableSelfServiceScrape            *bool                             `json:"disableSelfServiceScrape,omitempty"`
	TerminationGracePeriodSeconds       *int64                            `json:"terminationGracePeriodSeconds,omitempty"`
	PreStopSleepSeconds                 *int32                            `json:"preStopSleepSeconds,omitempty"`
	LivenessProbe                       *corev1.Probe                     `json:"livenessProbe,omitempty"`
	ReadinessProbe                      *corev1.Probe                     `json:"readinessProbe,omitempty"`
	StartupProbe                        *corev1.Probe                     `json:"startupProbe,omitempty"`
}

// CommonConfigReloaderParams mirrors the operator's type of the same name.
type CommonConfigReloaderParams struct {
	UseVMConfigReloader       *bool                       `json:"useVMConfigReloader,omitempty"`
	ConfigReloaderImageTag    string                      `json:"configReloaderImageTag,omitempty"`
	ConfigReloaderImage       string                      `json:"configReloaderImage,omitempty"`
	ConfigReloaderResources   corev1.ResourceRequirements `json:"configReloaderResources,omitempty"`
	ConfigReloaderExtraArgs   map[string]string           `json:"configReloaderExtraArgs,omitempty"`
	ConfigReloadAuthKeySecret *corev1.SecretKeySelector   `json:"configReloadAuthKeySecret,omitempty"`
}

// CommonRelabelParams mirrors the operator's type of the same name.
type CommonRelabelParams struct {
	RelabelConfig       *corev1.ConfigMapKeySelector `json:"relabelConfig,omitempty"`
	InlineRelabelConfig []*RelabelConfig             `json:"inlineRelabelConfig,omitempty"`
}

// CommonScrapeParams mirrors the operator's type of the same name.
type CommonScrapeParams struct {
	GlobalScrapeMetricRelabelConfigs []*RelabelConfig          `json:"globalScrapeMetricRelabelConfigs,omitempty"`
	GlobalScrapeRelabelConfigs       []*RelabelConfig          `json:"globalScrapeRelabelConfigs,omitempty"`
	ScrapeInterval                   string                    `json:"scrapeInterval,omitempty"`
	ScrapeTimeout                    string                    `json:"scrapeTimeout,omitempty"`
	SampleLimit                      int                       `json:"sampleLimit,omitempty"`
	SelectAllByDefault               bool                      `json:"selectAllByDefault,omitempty"`
	ServiceScrapeSelector            *metav1.LabelSelector     `json:"serviceScrapeSelector,omitempty"`
	ServiceScrapeNamespaceSelector   *metav1.LabelSelector     `json:"serviceScrapeNamespaceSelector,omitempty"`
	PodScrapeSelector                *metav1.LabelSelector     `json:"podScrapeSelector,omitempty"`
	PodScrapeNamespaceSelector       *metav1.LabelSelector     `json:"podScrapeNamespaceSelector,omitempty"`
	ProbeSelector                    *metav1.LabelSelector     `json:"probeSelector,omitempty"`
	ProbeNamespaceSelector           *metav1.LabelSelector     `json:"probeNamespaceSelector,omitempty"`
	NodeScrapeSelector               *metav1.LabelSelector     `json:"nodeScrapeSelector,omitempty"`
	NodeScrapeNamespaceSelector      *metav1.LabelSelector     `json:"nodeScrapeNamespaceSelector,omitempty"`
	StaticScrapeSelector             *metav1.LabelSelector     `json:"staticScrapeSelector,omitempty"`
	StaticScrapeNamespaceSelector    *metav1.LabelSelector     `json:"staticScrapeNamespaceSelector,omitempty"`
	ScrapeConfigSelector             *metav1.LabelSelector     `json:"scrapeConfigSelector,omitempty"`
	ScrapeConfigNamespaceSelector    *metav1.LabelSelector     `json:"scrapeConfigNamespaceSelector,omitempty"`
	InlineScrapeConfig               string                    `json:"inlineScrapeConfig,omitempty"`
	AdditionalScrapeConfigs          *corev1.SecretKeySelector `json:"additionalScrapeConfigs,omitempty"`
	ServiceScrapeRelabelTemplate     []*RelabelConfig          `json:"serviceScrapeRelabelTemplate,omitempty"`
	PodScrapeRelabelTemplate         []*RelabelConfig          `json:"podScrapeRelabelTemplate,omitempty"`
	NodeScrapeRelabelTemplate        []*RelabelConfig          `json:"nodeScrapeRelabelTemplate,omitempty"`
	StaticScrapeRelabelTemplate      []*RelabelConfig          `json:"staticScrapeRelabelTemplate,omitempty"`
	ProbeScrapeRelabelTemplate       []*RelabelConfig          `json:"probeScrapeRelabelTemplate,omitempty"`
	ScrapeConfigRelabelTemplate      []*RelabelConfig          `json:"scrapeConfigRelabelTemplate,omitempty"`
	MinScrapeInterval                *string                   `json:"minScrapeInterval,omitempty"`
	ScrapeClasses                    []ScrapeClass             `json:"scrapeClasses,omitempty"`
	MaxScrapeInterval                *string                   `json:"maxScrapeInterval,omitempty"`
	VMAgentExternalLabelName         *string                   `json:"vmAgentExternalLabelName,omitempty"`
	ExternalLabelName                *string                   `json:"externalLabelName,omitempty"`
	ExternalLabels                   map[string]string         `json:"externalLabels,omitempty"`
	IngestOnlyMode                   *bool                     `json:"ingestOnlyMode,omitempty"`
	EnableKubernetesAPISelectors     bool                      `json:"enableKubernetesAPISelectors,omitempty"`
	CommonScrapeSecurityEnforcements `json:",inline,omitempty"`
}

// CommonScrapeSecurityEnforcements mirrors the operator's type of the same name.
type CommonScrapeSecurityEnforcements struct {
	OverrideHonorLabels         bool                              `json:"overrideHonorLabels,omitempty"`
	OverrideHonorTimestamps     bool                              `json:"overrideHonorTimestamps,omitempty"`
	IgnoreNamespaceSelectors    bool                              `json:"ignoreNamespaceSelectors,omitempty"`
	EnforcedNamespaceLabel      string                            `json:"enforcedNamespaceLabel,omitempty"`
	ArbitraryFSAccessThroughSMs ArbitraryFSAccessThroughSMsConfig `json:"arbitraryFSAccessThroughSMs,omitempty"`
}

// ConfigMapKeyReference mirrors the operator's type of the same name.
type ConfigMapKeyReference struct {
	corev1.LocalObjectReference `json:",inline"`

	Key string `json:"key"`
}

// ContainerSecurityContext mirrors the operator's type of the same name.
type ContainerSecurityContext struct {
	Privileged               *bool                 `json:"privileged,omitempty"`
	Capabilities             *corev1.Capabilities  `json:"capabilities,omitempty"`
	ReadOnlyRootFilesystem   *bool                 `json:"readOnlyRootFilesystem,omitempty"`
	AllowPrivilegeEscalation *bool                 `json:"allowPrivilegeEscalation,omitempty"`
	ProcMount                *corev1.ProcMountType `json:"procMount,omitempty"`
}

// DiscordConfig mirrors the operator's type of the same name.
type DiscordConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	URL *string `json:"webhook_url,omitempty" yaml:"webhook_url,omitempty"`

	URLSecret *corev1.SecretKeySelector `json:"webhook_url_secret,omitempty" yaml:"webhook_url_secret,omitempty"`

	Title string `json:"title,omitempty"`

	Message string `json:"message,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`

	Content string `json:"content,omitempty"`

	Username string `json:"username,omitempty" yaml:"username"`

	AvatarURL string `json:"avatar_url,omitempty" yaml:"avatar_url,omitempty"`
}

// DiscoverySelector mirrors the operator's type of the same name.
type DiscoverySelector struct {
	Namespace *NamespaceSelector    `json:"namespaceSelector,omitempty"`
	Labels    *metav1.LabelSelector `json:"labelSelector,omitempty"`
}

// DownsamplingConfig mirrors the operator's type of the same name.
type DownsamplingConfig struct {
	Rules         []DownsamplingRule `json:"rules,omitempty"`
	DedupInterval string             `json:"dedupInterval,omitempty"`
}

// DownsamplingPeriod mirrors the operator's type of the same name.
type DownsamplingPeriod struct {
	Offset   string `json:"offset"`
	Interval string `json:"interval"`
}

// DownsamplingRule mirrors the operator's type of the same name.
type DownsamplingRule struct {
	Filter  string               `json:"filter,omitempty"`
	Periods []DownsamplingPeriod `json:"periods"`
}

// EmailConfig mirrors the operator's type of the same name.
type EmailConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	To string `json:"to,omitempty"`

	From string `json:"from,omitempty"`

	Hello string `json:"hello,omitempty"`

	Smarthost string `json:"smarthost,omitempty"`

	AuthUsername string `json:"auth_username,omitempty" yaml:"auth_username,omitempty"`

	AuthPassword *corev1.SecretKeySelector `json:"auth_password,omitempty" yaml:"auth_password,omitempty"`

	AuthSecret *corev1.SecretKeySelector `json:"auth_secret,omitempty" yaml:"auth_secret,omitempty"`

	AuthIdentity string `json:"auth_identity,omitempty" yaml:"auth_identity,omitempty"`

	Headers map[string]string `json:"headers,omitempty" yaml:"headers,omitempty"`

	HTML string `json:"html,omitempty"`

	Text string `json:"text,omitempty"`

	RequireTLS *bool `json:"require_tls,omitempty" yaml:"require_tls,omitempty"`

	TLSConfig *TLSConfig `json:"tls_config,omitempty" yaml:"tls_config,omitempty"`
}

// EmbeddedHPA mirrors the operator's type of the same name.
type EmbeddedHPA struct {
	MinReplicas *int32                                         `json:"minReplicas,omitempty"`
	MaxReplicas int32                                          `json:"maxReplicas,omitempty"`
	Metrics     []autoscalingv2.MetricSpec                     `json:"metrics,omitempty"`
	Behaviour   *autoscalingv2.HorizontalPodAutoscalerBehavior `json:"behaviour,omitempty"`
}

// EmbeddedHTTPRoute mirrors the operator's type of the same name.
type EmbeddedHTTPRoute struct {
	EmbeddedObjectMetadata `json:",inline"`

	Hostnames []gwapiv1.Hostname `json:"hostnames,omitempty"`

	ParentRefs []gwapiv1.ParentReference `json:"parentRefs,omitempty"`

	ExtraRules []runtime.RawExtension `json:"extraRules,omitempty"`
}

// EmbeddedIngress mirrors the operator's type of the same name.
type EmbeddedIngress struct {
	ClassName *string `json:"class_name,omitempty" yaml:"class_name,omitempty"`

	EmbeddedObjectMetadata `json:",inline"`

	TlsHosts []string `json:"tlsHosts,omitempty" yaml:"tlsHosts,omitempty"`

	TlsSecretName string `json:"tlsSecretName,omitempty" yaml:"tlsSecretName,omitempty"`

	ExtraRules []networkingv1.IngressRule `json:"extraRules,omitempty" yaml:"extraRules,omitempty"`

	ExtraTLS []networkingv1.IngressTLS `json:"extraTls,omitempty" yaml:"extraTls,omitempty"`

	Host string `json:"host,omitempty"`

	Paths []string `json:"paths,omitempty" yaml:"paths,omitempty"`
}

// EmbeddedNetworkPolicy mirrors the operator's type of the same name.
type EmbeddedNetworkPolicy struct {
	Ingress []networkingv1.NetworkPolicyIngressRule `json:"ingress,omitempty"`
	Egress  []networkingv1.NetworkPolicyEgressRule  `json:"egress,omitempty"`
}

// EmbeddedObjectMetadata mirrors the operator's type of the same name.
type EmbeddedObjectMetadata struct {
	Name        string            `json:"name,omitempty" protobuf:"bytes,1,opt,name=name"`
	Labels      map[string]string `json:"labels,omitempty" protobuf:"bytes,11,rep,name=labels"`
	Annotations map[string]string `json:"annotations,omitempty" protobuf:"bytes,12,rep,name=annotations"`
}

// EmbeddedPersistentVolumeClaim mirrors the operator's type of the same name.
type EmbeddedPersistentVolumeClaim struct {
	metav1.TypeMeta        `json:",inline"`
	EmbeddedObjectMetadata `json:"metadata,omitempty" protobuf:"bytes,1,opt,name=metadata"`
	Spec                   corev1.PersistentVolumeClaimSpec   `json:"spec,omitempty" protobuf:"bytes,2,opt,name=spec"`
	Status                 corev1.PersistentVolumeClaimStatus `json:"status,omitempty" protobuf:"bytes,3,opt,name=status"`
}

// EmbeddedPodDisruptionBudgetSpec mirrors the operator's type of the same name.
type EmbeddedPodDisruptionBudgetSpec struct {
	MinAvailable               *intstr.IntOrString `json:"minAvailable,omitempty"`
	MaxUnavailable             *intstr.IntOrString `json:"maxUnavailable,omitempty"`
	SelectorLabels             map[string]string   `json:"selectorLabels,omitempty"`
	UnhealthyPodEvictionPolicy string              `json:"unhealthyPodEvictionPolicy,omitempty"`
}

// Endpoint mirrors the operator's type of the same name.
type Endpoint struct {
	Port                 string              `json:"port,omitempty"`
	TargetPort           *intstr.IntOrString `json:"targetPort,omitempty"`
	EndpointRelabelings  `json:",inline"`
	EndpointScrapeParams `json:",inline"`
	AttachMetadata       AttachMetadata `json:"attach_metadata,omitempty"`
}

// EndpointAuth mirrors the operator's type of the same name.
type EndpointAuth struct {
	OAuth2            *OAuth2                   `json:"oauth2,omitempty"`
	TLSConfig         *TLSConfig                `json:"tlsConfig,omitempty"`
	BearerTokenFile   string                    `json:"bearerTokenFile,omitempty"`
	BearerTokenSecret *corev1.SecretKeySelector `json:"bearerTokenSecret,omitempty"`
	BasicAuth         *BasicAuth                `json:"basicAuth,omitempty"`
	Authorization     *Authorization            `json:"authorization,omitempty"`
}

// EndpointRelabelings mirrors the operator's type of the same name.
type EndpointRelabelings struct {
	MetricRelabelConfigs []*RelabelConfig `json:"metricRelabelConfigs,omitempty"`
	RelabelConfigs       []*RelabelConfig `json:"relabelConfigs,omitempty"`
}

// EndpointScrapeParams mirrors the operator's type of the same name.
type EndpointScrapeParams struct {
	Path            string              `json:"path,omitempty"`
	Scheme          string              `json:"scheme,omitempty"`
	Params          map[string][]string `json:"params,omitempty"`
	FollowRedirects *bool               `json:"follow_redirects,omitempty"`
	SampleLimit     int                 `json:"sampleLimit,omitempty"`
	SeriesLimit     int                 `json:"seriesLimit,omitempty"`
	Interval        string              `json:"interval,omitempty"`
	ScrapeInterval  string              `json:"scrape_interval,omitempty"`
	ScrapeTimeout   string              `json:"scrapeTimeout,omitempty"`
	ProxyURL        *string             `json:"proxyURL,omitempty"`
	HonorLabels     bool                `json:"honorLabels,omitempty"`
	HonorTimestamps *bool               `json:"honorTimestamps,omitempty"`
	MaxScrapeSize   string              `json:"max_scrape_size,omitempty"`
	VMScrapeParams  *VMScrapeParams     `json:"vm_scrape_params,omitempty"`
	EndpointAuth    `json:",inline"`
}

// ExternalConfig mirrors the operator's type of the same name.
type ExternalConfig struct {
	SecretRef *corev1.SecretKeySelector `json:"secretRef,omitempty" yaml:"secretRef,omitempty"`

	LocalPath string `json:"localPath,omitempty" yaml:"localPath,omitempty"`
}

// HTTPAuth mirrors the operator's type of the same name.
type HTTPAuth struct {
	BasicAuth   *BasicAuth `json:"basicAuth,omitempty"`
	OAuth2      *OAuth2    `json:"oauth2,omitempty"`
	TLSConfig   *TLSConfig `json:"tlsConfig,omitempty"`
	*BearerAuth `json:",inline,omitempty"`
	Headers     []string `json:"headers,omitempty"`
}

// HTTPConfig mirrors the operator's type of the same name.
type HTTPConfig struct {
	BasicAuth *BasicAuth `json:"basic_auth,omitempty" yaml:"basic_auth,omitempty"`

	BearerTokenSecret *corev1.SecretKeySelector `json:"bearer_token_secret,omitempty" yaml:"bearer_token_secret,omitempty"`

	BearerTokenFile string `json:"bearer_token_file,omitempty" yaml:"bearer_token_file,omitempty"`

	TLSConfig *TLSConfig `json:"tls_config,omitempty" yaml:"tls_config,omitempty"`

	Authorization *Authorization `json:"authorization,omitempty"`

	OAuth2 *OAuth2 `json:"oauth2,omitempty"`

	FollowRedirects *bool `json:"follow_redirects,omitempty"`

	HTTPHeaders map[string]HTTPHeaderConfig `json:"http_headers,omitempty" yaml:"http_headers,omitempty"`

	ProxyConfig `json:",inline"`
}

// UnmarshalJSON implements json.Unmarshaller interface
func (c *HTTPConfig) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	type pc HTTPConfig
	if err := decoder.Decode((*pc)(c)); err != nil {
		return err
	}

	return nil
}

// HTTPHeaderConfig mirrors the operator's type of the same name.
type HTTPHeaderConfig struct {
	Values []string `json:"values,omitempty" yaml:"values,omitempty"`

	Secrets []corev1.SecretKeySelector `json:"secrets,omitempty" yaml:"secrets,omitempty"`

	Files []string `json:"files,omitempty" yaml:"files,omitempty"`
}

// Image mirrors the operator's type of the same name.
type Image struct {
	Repository string            `json:"repository,omitempty"`
	Tag        string            `json:"tag,omitempty"`
	PullPolicy corev1.PullPolicy `json:"pullPolicy,omitempty"`
}

// ImageConfig mirrors the operator's type of the same name.
type ImageConfig struct {
	Href   string `json:"href,omitempty"`
	Source string `json:"source"`

	Alt string `json:"alt,omitempty"`
}

// IncidentioConfig mirrors the operator's type of the same name.
type IncidentioConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	URL string `json:"url,omitempty" yaml:"url,omitempty"`

	URLFile string `json:"url_file,omitempty" yaml:"url_file,omitempty"`

	AlertSourceToken *corev1.SecretKeySelector `yaml:"alert_source_token,omitempty" json:"alert_source_token,omitempty"`

	AlertSourceTokenFile string `json:"alert_source_token_file,omitempty" yaml:"alert_source_token_file,omitempty"`

	MaxAlerts int `json:"max_alerts,omitempty" yaml:"max_alerts,omitempty"`

	Timeout string `json:"timeout,omitempty" yaml:"timeout,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// InhibitRule mirrors the operator's type of the same name.
type InhibitRule struct {
	TargetMatchers []string `json:"target_matchers,omitempty"`

	SourceMatchers []string `json:"source_matchers,omitempty"`

	Equal []string `json:"equal,omitempty"`
}

// InsertPorts mirrors the operator's type of the same name.
type InsertPorts struct {
	GraphitePort     string `json:"graphitePort,omitempty"`
	InfluxPort       string `json:"influxPort,omitempty"`
	OpenTSDBHTTPPort string `json:"openTSDBHTTPPort,omitempty"`
	OpenTSDBPort     string `json:"openTSDBPort,omitempty"`
}

// JiraConfig mirrors the operator's type of the same name.
type JiraConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	APIURL *string `json:"api_url,omitempty" yaml:"api_url,omitempty"`

	Project string `json:"project" yaml:"project"`

	Summary string `json:"summary,omitempty" yaml:"summary,omitempty"`

	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	Labels []string `json:"labels,omitempty" yaml:"labels,omitempty"`

	Priority string `json:"priority,omitempty" yaml:"priority,omitempty"`

	IssueType string `json:"issue_type" yaml:"issue_type"`

	ReopenTransition string `json:"reopen_transition,omitempty" yaml:"reopen_transition,omitempty"`

	ResolveTransition string `json:"resolve_transition,omitempty" yaml:"resolve_transition,omitempty"`

	WontFixResolution string `json:"wont_fix_resolution,omitempty" yaml:"wont_fix_resolution,omitempty"`

	ReopenDuration string `json:"reopen_duration,omitempty" yaml:"reopen_duration,omitempty"`

	Fields map[string]apiextensionsv1.JSON `json:"custom_fields,omitempty" yaml:"fields,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// License mirrors the operator's type of the same name.
type License struct {
	AcceptEULA     bool                      `json:"acceptEULA,omitempty"`
	Key            *string                   `json:"key,omitempty"`
	KeyRef         *corev1.SecretKeySelector `json:"keyRef,omitempty"`
	ForceOffline   *bool                     `json:"forceOffline,omitempty"`
	ReloadInterval *string                   `json:"reloadInterval,omitempty"`
}

// LinkConfig mirrors the operator's type of the same name.
type LinkConfig struct {
	Href string `json:"href"`
	Text string `json:"text,omitempty"`
}

// MSTeamsConfig mirrors the operator's type of the same name.
type MSTeamsConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	URL *string `json:"webhook_url,omitempty" yaml:"webhook_url,omitempty"`

	URLSecret *corev1.SecretKeySelector `json:"webhook_url_secret,omitempty" yaml:"webhook_url_secret,omitempty"`

	Title string `json:"title,omitempty"`

	Text string `json:"text,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// MSTeamsV2Config mirrors the operator's type of the same name.
type MSTeamsV2Config struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	URL *string `json:"webhook_url,omitempty" yaml:"webhook_url,omitempty"`

	URLSecret *corev1.SecretKeySelector `json:"webhook_url_secret,omitempty" yaml:"webhook_url_secret,omitempty"`

	Title string `json:"title,omitempty" yaml:"title,omitempty"`

	Text string `json:"text,omitempty" yaml:"text,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// ManagedObjectsMetadata mirrors the operator's type of the same name.
type ManagedObjectsMetadata struct {
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

// MattermostAttachment mirrors the operator's type of the same name.
type MattermostAttachment struct {
	Fallback   string            `json:"fallback,omitempty" yaml:"fallback,omitempty"`
	Color      string            `json:"color,omitempty" yaml:"color,omitempty"`
	Pretext    string            `json:"pretext,omitempty" yaml:"pretext,omitempty"`
	Text       string            `json:"text,omitempty" yaml:"text,omitempty"`
	AuthorName string            `json:"author_name,omitempty" yaml:"author_name,omitempty"`
	AuthorLink string            `json:"author_link,omitempty" yaml:"author_link,omitempty"`
	AuthorIcon string            `json:"author_icon,omitempty" yaml:"author_icon,omitempty"`
	Title      string            `json:"title,omitempty" yaml:"title,omitempty"`
	TitleLink  string            `json:"title_link,omitempty" yaml:"title_link,omitempty"`
	Fields     []MattermostField `json:"fields,omitempty" yaml:"fields,omitempty"`
	ThumbURL   string            `json:"thumb_url,omitempty" yaml:"thumb_url,omitempty"`
	Footer     string            `json:"footer,omitempty" yaml:"footer,omitempty"`
	FooterIcon string            `json:"footer_icon,omitempty" yaml:"footer_icon,omitempty"`
	ImageURL   string            `json:"image_url,omitempty" yaml:"image_url,omitempty"`
}

// MattermostConfig mirrors the operator's type of the same name.
type MattermostConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	Username string `json:"username,omitempty" yaml:"username,omitempty"`

	Channel string `json:"channel,omitempty" yaml:"channel,omitempty"`

	Text string `json:"text"`

	IconURL string `json:"icon_url,omitempty" yaml:"icon_url,omitempty"`

	IconEmoji string `json:"icon_emoji,omitempty" yaml:"icon_emoji,omitempty"`

	URL *string `json:"url,omitempty"`

	URLSecret *corev1.SecretKeySelector `json:"url_secret,omitempty" yaml:"url_secret,omitempty"`

	Attachments []*MattermostAttachment `json:"attachments,omitempty" yaml:"attachments,omitempty"`

	Props *MattermostProps `json:"props,omitempty" yaml:"props,omitempty"`

	Priority *MattermostPriority `json:"priority,omitempty" yaml:"priority,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// MattermostField mirrors the operator's type of the same name.
type MattermostField struct {
	Title string `json:"title,omitempty" yaml:"title,omitempty"`
	Value string `json:"value,omitempty" yaml:"value,omitempty"`
	Short bool   `json:"short,omitempty" yaml:"short,omitempty"`
}

// MattermostPriority mirrors the operator's type of the same name.
type MattermostPriority struct {
	Priority                string `json:"priority,omitempty" yaml:"priority,omitempty"`
	RequestedAck            *bool  `json:"requested_ack,omitempty" yaml:"requested_ack,omitempty"`
	PersistentNotifications *bool  `json:"persistent_notifications,omitempty" yaml:"persistent_notifications,omitempty"`
}

// MattermostProps mirrors the operator's type of the same name.
type MattermostProps struct {
	Card *string `json:"card,omitempty" yaml:"card,omitempty"`
}

// NamespaceSelector mirrors the operator's type of the same name.
type NamespaceSelector struct {
	Any        bool     `json:"any,omitempty"`
	MatchNames []string `json:"matchNames,omitempty"`
}

// NamespacedName mirrors the operator's type of the same name.
type NamespacedName struct {
	Name string `json:"name"`

	Namespace string `json:"namespace"`

	UseExtraService bool `json:"useExtraService,omitempty"`
}

// OAuth2 mirrors the operator's type of the same name.
type OAuth2 struct {
	ClientID         SecretOrConfigMap         `json:"client_id" yaml:"client_id,omitempty"`
	ClientSecret     *corev1.SecretKeySelector `json:"client_secret,omitempty" yaml:"client_secret,omitempty"`
	ClientSecretFile string                    `json:"client_secret_file,omitempty" yaml:"client_secret_file,omitempty"`
	TokenURL         string                    `json:"token_url" yaml:"token_url"`
	Scopes           []string                  `json:"scopes,omitempty"`
	EndpointParams   map[string]string         `json:"endpoint_params,omitempty" yaml:"endpoint_params"`
	ProxyURL         string                    `json:"proxy_url,omitempty"`
	TLSConfig        *TLSConfig                `json:"tls_config,omitempty"`
}

// OpsGenieConfig mirrors the operator's type of the same name.
type OpsGenieConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	APIKey *corev1.SecretKeySelector `json:"api_key,omitempty" yaml:"api_key,omitempty"`

	APIURL string `json:"apiURL,omitempty" yaml:"apiURL,omitempty"`

	Message string `json:"message,omitempty"`

	Description string `json:"description,omitempty"`

	Source string `json:"source,omitempty"`

	Tags string `json:"tags,omitempty"`

	Note string `json:"note,omitempty"`

	Priority string `json:"priority,omitempty"`

	Details map[string]string `json:"details,omitempty"`

	Responders []OpsGenieConfigResponder `json:"responders,omitempty"`

	Entity string `json:"entity,omitempty"`

	Actions string `json:"actions,omitempty"`

	UpdateAlerts bool `json:"update_alerts,omitempty" yaml:"update_alerts,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// OpsGenieConfigResponder mirrors the operator's type of the same name.
type OpsGenieConfigResponder struct {
	ID string `json:"id,omitempty"`

	Name string `json:"name,omitempty"`

	Username string `json:"username,omitempty"`

	Type string `json:"type"`
}

// PagerDutyConfig mirrors the operator's type of the same name.
type PagerDutyConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	RoutingKey *corev1.SecretKeySelector `json:"routing_key,omitempty" yaml:"routing_key,omitempty"`

	ServiceKey *corev1.SecretKeySelector `json:"service_key,omitempty" yaml:"service_key,omitempty"`

	URL string `json:"url,omitempty"`

	Client string `json:"client,omitempty"`

	ClientURL string `json:"client_url,omitempty" yaml:"client_url,omitempty"`

	Images []ImageConfig `json:"images,omitempty"`

	Links []LinkConfig `json:"links,omitempty"`

	Description string `json:"description,omitempty"`

	Severity string `json:"severity,omitempty"`

	Class string `json:"class,omitempty"`

	Group string `json:"group,omitempty"`

	Component string `json:"component,omitempty"`

	Details map[string]string `json:"details,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// ProxyClientConfig mirrors the operator's type of the same name.
type ProxyClientConfig struct {
	OAuth2          *OAuth2                   `json:"oauth2,omitempty"`
	BasicAuth       *BasicAuth                `json:"basic_auth,omitempty"`
	BearerToken     *corev1.SecretKeySelector `json:"bearer_token,omitempty"`
	BearerTokenFile string                    `json:"bearer_token_file,omitempty"`
	TLSConfig       *TLSConfig                `json:"tls_config,omitempty"`
	Authorization   *Authorization            `json:"authorization,omitempty"`
}

// ProxyConfig mirrors the operator's type of the same name.
type ProxyConfig struct {
	ProxyURL string `json:"proxyURL,omitempty" yaml:"proxy_url,omitempty"`

	NoProxy string `json:"noProxy,omitempty" yaml:"no_proxy,omitempty"`

	ProxyFromEnvironment bool `json:"proxyFromEnvironment,omitempty" yaml:"proxy_from_environment,omitempty"`

	ProxyConnectHeader map[string][]corev1.SecretKeySelector `json:"proxyConnectHeader,omitempty" yaml:"proxy_connect_header,omitempty"`
}

// PushoverConfig mirrors the operator's type of the same name.
type PushoverConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	UserKey *corev1.SecretKeySelector `json:"user_key,omitempty" yaml:"user_key,omitempty"`

	Token *corev1.SecretKeySelector `json:"token,omitempty"`

	Title string `json:"title,omitempty"`

	Message string `json:"message,omitempty"`

	URL string `json:"url,omitempty"`

	URLTitle string `json:"url_title,omitempty" yaml:"url_title,omitempty"`

	Sound string `json:"sound,omitempty"`

	Priority string `json:"priority,omitempty"`

	Retry string `json:"retry,omitempty"`

	Expire string `json:"expire,omitempty"`

	HTML bool `json:"html,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// QueryArg mirrors the operator's type of the same name.
type QueryArg struct {
	Name string `json:"name"`

	Values []string `json:"values"`
}

// Receiver mirrors the operator's type of the same name.
type Receiver struct {
	Name string `json:"name"`

	EmailConfigs []EmailConfig `json:"email_configs,omitempty" yaml:"email_configs,omitempty"`

	PagerDutyConfigs []PagerDutyConfig `json:"pagerduty_configs,omitempty" yaml:"pagerduty_configs,omitempty"`

	PushoverConfigs []PushoverConfig `json:"pushover_configs,omitempty" yaml:"pushover_configs,omitempty"`

	SlackConfigs []SlackConfig `json:"slack_configs,omitempty" yaml:"slack_configs,omitempty"`

	OpsGenieConfigs []OpsGenieConfig `json:"opsgenie_configs,omitempty" yaml:"opsgenie_configs,omitempty"`

	WebhookConfigs []WebhookConfig `json:"webhook_configs,omitempty" yaml:"webhook_configs,omitempty"`

	MattermostConfigs []MattermostConfig `json:"mattermost_configs,omitempty" yaml:"mattermost_configs,omitempty"`

	VictorOpsConfigs []VictorOpsConfig `json:"victorops_configs,omitempty" yaml:"victorops_configs,omitempty"`

	WechatConfigs []WechatConfig `json:"wechat_configs,omitempty" yaml:"wechat_configs,omitempty"`

	TelegramConfigs []TelegramConfig `json:"telegram_configs,omitempty" yaml:"telegram_configs,omitempty"`

	MSTeamsConfigs []MSTeamsConfig `json:"msteams_configs,omitempty" yaml:"msteams_configs,omitempty"`

	DiscordConfigs []DiscordConfig `json:"discord_configs,omitempty" yaml:"discord_configs,omitempty"`

	SNSConfigs []SNSConfig `json:"sns_configs,omitempty" yaml:"sns_configs,omitempty"`

	WebexConfigs []WebexConfig `json:"webex_configs,omitempty" yaml:"webex_configs,omitempty"`

	JiraConfigs []JiraConfig `json:"jira_configs,omitempty" yaml:"jira_configs,omitempty"`

	IncidentioConfigs []IncidentioConfig `json:"incidentio_configs,omitempty" yaml:"incidentio_configs,omitempty"`

	RocketchatConfigs []RocketchatConfig `json:"rocketchat_configs,omitempty" yaml:"rocketchat_configs,omitempty"`

	MSTeamsV2Configs []MSTeamsV2Config `json:"msteamsv2_configs,omitempty" yaml:"msteamsv2_configs,omitempty"`
}

// RelabelConfig mirrors the operator's type of the same name.
type RelabelConfig struct {
	UnderScoreSourceLabels []string          `json:"source_labels,omitempty" yaml:"source_labels,omitempty"`
	UnderScoreTargetLabel  string            `json:"target_label,omitempty" yaml:"target_label,omitempty"`
	SourceLabels           []string          `json:"sourceLabels,omitempty" yaml:"-"`
	Separator              *string           `json:"separator,omitempty" yaml:"separator,omitempty"`
	TargetLabel            string            `json:"targetLabel,omitempty" yaml:"-"`
	Regex                  StringOrArray     `json:"regex,omitempty" yaml:"regex,omitempty"`
	Modulus                uint64            `json:"modulus,omitempty" yaml:"modulus,omitempty"`
	Replacement            *string           `json:"replacement,omitempty" yaml:"replacement,omitempty"`
	Action                 string            `json:"action,omitempty" yaml:"action,omitempty"`
	If                     StringOrArray     `json:"if,omitempty" yaml:"if,omitempty"`
	Match                  string            `json:"match,omitempty" yaml:"match,omitempty"`
	Labels                 map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`
}

func (rc *RelabelConfig) UnmarshalJSON(src []byte) error {
	type rcfg RelabelConfig
	// Stricter than the operator's copy of this method, which reads with
	// json.Unmarshal and so drops a misspelt key: encoding/json applies the
	// strict decoder of the caller (DisallowUnknownFields) to no type that has its
	// own UnmarshalJSON, so the method refuses unknown keys itself, as TLSConfig's
	// does. See doc.go.
	decoder := json.NewDecoder(bytes.NewReader(src))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode((*rcfg)(rc)); err != nil {
		return errors.Wrap(err, "cannot parse relabelConfig")
	}

	if len(rc.SourceLabels) == 0 && len(rc.UnderScoreSourceLabels) > 0 {
		rc.SourceLabels = append(rc.SourceLabels, rc.UnderScoreSourceLabels...)
	}
	if len(rc.UnderScoreSourceLabels) == 0 && len(rc.SourceLabels) > 0 {
		rc.UnderScoreSourceLabels = append(rc.UnderScoreSourceLabels, rc.SourceLabels...)
	}
	if rc.TargetLabel == "" && rc.UnderScoreTargetLabel != "" {
		rc.TargetLabel = rc.UnderScoreTargetLabel
	}
	if rc.UnderScoreTargetLabel == "" && rc.TargetLabel != "" {
		rc.UnderScoreTargetLabel = rc.TargetLabel
	}
	return nil
}

// RetentionFilter mirrors the operator's type of the same name.
type RetentionFilter struct {
	Filter    string `json:"filter"`
	Retention string `json:"retention"`
}

// RetentionFiltersConfig mirrors the operator's type of the same name.
type RetentionFiltersConfig []RetentionFilter

// RocketchatAttachmentAction mirrors the operator's type of the same name.
type RocketchatAttachmentAction struct {
	Type string `json:"type,omitempty"`

	Text string `json:"text,omitempty"`

	URL string `json:"url,omitempty"`

	Msg string `json:"msg,omitempty"`
}

// RocketchatAttachmentField mirrors the operator's type of the same name.
type RocketchatAttachmentField struct {
	Short *bool `json:"short"`

	Title string `json:"title,omitempty"`

	Value string `json:"value,omitempty"`
}

// RocketchatConfig mirrors the operator's type of the same name.
type RocketchatConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	APIURL *string `json:"api_url,omitempty" yaml:"api_url,omitempty"`

	TokenID *corev1.SecretKeySelector `yaml:"token_id,omitempty" json:"token_id,omitempty"`

	Token *corev1.SecretKeySelector `yaml:"token,omitempty" json:"token,omitempty"`

	Channel string `yaml:"channel,omitempty" json:"channel,omitempty"`

	Color string `json:"color,omitempty" yaml:"color,omitempty"`

	Title string `json:"title,omitempty" yaml:"title,omitempty"`

	TitleLink string `json:"title_link,omitempty" yaml:"title_link,omitempty"`

	Text string `json:"text,omitempty" yaml:"text,omitempty"`

	Fields []RocketchatAttachmentField `json:"fields,omitempty" yaml:"fields,omitempty"`

	ShortFields bool `json:"short_fields,omitempty" yaml:"short_fields,omitempty"`

	Emoji string `json:"emoji,omitempty" yaml:"emoji,omitempty"`

	IconURL string `json:"icon_url,omitempty" yaml:"icon_url,omitempty"`

	ImageURL string `json:"image_url,omitempty" yaml:"image_url,omitempty"`

	ThumbURL string `json:"thumb_url,omitempty" yaml:"thumb_url,omitempty"`

	LinkNames bool `json:"link_names,omitempty" yaml:"link_names"`

	Actions []RocketchatAttachmentAction `json:"actions,omitempty" yaml:"actions,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// Route mirrors the operator's type of the same name.
type Route struct {
	Receiver string `json:"receiver"`

	GroupBy []string `json:"group_by,omitempty"`

	GroupWait string `json:"group_wait,omitempty"`

	GroupInterval string `json:"group_interval,omitempty"`

	RepeatInterval string `json:"repeat_interval,omitempty"`

	Matchers []string `json:"matchers,omitempty"`

	Continue bool `json:"continue,omitempty"`

	RawRoutes []apiextensionsv1.JSON `json:"routes,omitempty" yaml:"routes,omitempty"`

	MuteTimeIntervals []string `json:"mute_time_intervals,omitempty" yaml:"mute_time_intervals,omitempty"`

	ActiveTimeIntervals []string `json:"active_time_intervals,omitempty" yaml:"active_time_intervals,omitempty"`
}

// SNSConfig mirrors the operator's type of the same name.
type SNSConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	URL string `json:"api_url,omitempty" yaml:"api_url,omitempty"`

	Sigv4 *Sigv4Config `json:"sigv4,omitempty"`

	TopicArn string `json:"topic_arn,omitempty" yaml:"topic_arn,omitempty"`

	Subject string `json:"subject,omitempty"`

	PhoneNumber string `json:"phone_number,omitempty" yaml:"phone_number,omitempty"`

	TargetArn string `json:"target_arn,omitempty" yaml:"target_arn,omitempty"`

	Message string `json:"message,omitempty"`

	Attributes map[string]string `json:"attributes,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// ScrapeClass mirrors the operator's type of the same name.
type ScrapeClass struct {
	Name                string `json:"name"`
	Default             *bool  `json:"default,omitempty"`
	EndpointAuth        `json:",inline"`
	EndpointRelabelings `json:",inline"`
	AttachMetadata      *AttachMetadata `json:"attachMetadata,omitempty"`
}

// SecretOrConfigMap mirrors the operator's type of the same name.
type SecretOrConfigMap struct {
	Secret    *corev1.SecretKeySelector    `json:"secret,omitempty"`
	ConfigMap *corev1.ConfigMapKeySelector `json:"configMap,omitempty"`
}

// SecurityContext mirrors the operator's type of the same name.
type SecurityContext struct {
	*corev1.PodSecurityContext `json:",inline"`
	*ContainerSecurityContext  `json:",inline"`
}

// Sigv4Config mirrors the operator's type of the same name.
type Sigv4Config struct {
	Region string `json:"region,omitempty"`

	AccessKey string `json:"access_key,omitempty" yaml:"access_key,omitempty"`

	AccessKeySelector *corev1.SecretKeySelector `json:"access_key_selector,omitempty" yaml:"access_key_selector,omitempty"`

	SecretKey *corev1.SecretKeySelector `json:"secret_key_selector,omitempty" yaml:"secret_key_selector,omitempty"`

	Profile string `json:"profile,omitempty"`

	RoleArn string `json:"role_arn,omitempty" yaml:"role_arn,omitempty"`
}

// SlackAction mirrors the operator's type of the same name.
type SlackAction struct {
	Type string `json:"type"`

	Text string `json:"text"`

	URL string `json:"url,omitempty"`

	Style string `json:"style,omitempty"`

	Name string `json:"name,omitempty"`

	Value string `json:"value,omitempty"`

	ConfirmField *SlackConfirmationField `json:"confirm,omitempty"`
}

// SlackConfig mirrors the operator's type of the same name.
type SlackConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	APIURL *corev1.SecretKeySelector `json:"api_url,omitempty" yaml:"api_url,omitempty"`

	Channel string `json:"channel,omitempty"`

	Username string `json:"username,omitempty"`

	Color string `json:"color,omitempty"`

	Title string `json:"title,omitempty"`

	TitleLink string `json:"title_link,omitempty" yaml:"title_link,omitempty"`

	Pretext string `json:"pretext,omitempty"`

	Text string `json:"text,omitempty"`

	Fields []SlackField `json:"fields,omitempty"`

	ShortFields bool `json:"short_fields,omitempty" yaml:"short_fields,omitempty"`

	Footer string `json:"footer,omitempty"`

	Fallback string `json:"fallback,omitempty"`

	CallbackID string `json:"callback_id,omitempty" yaml:"callback_id,omitempty"`

	IconEmoji string `json:"icon_emoji,omitempty" yaml:"icon_emoji,omitempty"`

	IconURL string `json:"icon_url,omitempty" yaml:"icon_url,omitempty"`

	ImageURL string `json:"image_url,omitempty" yaml:"image_url,omitempty"`

	ThumbURL string `json:"thumb_url,omitempty" yaml:"thumb_url,omitempty"`

	LinkNames bool `json:"link_names,omitempty" yaml:"link_names,omitempty"`

	MrkdwnIn []string `json:"mrkdwn_in,omitempty" yaml:"mrkdwn_in,omitempty"`

	Actions []SlackAction `json:"actions,omitempty"`

	UpdateMessage *bool `json:"update_message,omitempty" yaml:"update_message,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// SlackConfirmationField mirrors the operator's type of the same name.
type SlackConfirmationField struct {
	Text string `json:"text"`

	Title string `json:"title,omitempty"`

	OkText string `json:"ok_text,omitempty" yaml:"ok_text,omitempty"`

	DismissText string `json:"dismiss_text,omitempty" yaml:"dismiss_text,omitempty"`
}

// SlackField mirrors the operator's type of the same name.
type SlackField struct {
	Title string `json:"title"`

	Value string `json:"value"`

	Short *bool `json:"short,omitempty"`
}

// StatefulSetUpdateStrategyBehavior mirrors the operator's type of the same name.
type StatefulSetUpdateStrategyBehavior struct {
	MaxUnavailable *intstr.IntOrString `json:"maxUnavailable,omitempty"`
}

// StaticRef mirrors the operator's type of the same name.
type StaticRef struct {
	URL string `json:"url,omitempty"`

	URLs []string `json:"urls,omitempty"`
}

// StorageSpec mirrors the operator's type of the same name.
type StorageSpec struct {
	EmptyDir            *corev1.EmptyDirVolumeSource  `json:"emptyDir,omitempty"`
	VolumeClaimTemplate EmbeddedPersistentVolumeClaim `json:"volumeClaimTemplate,omitempty"`
}

// StreamAggrConfig mirrors the operator's type of the same name.
type StreamAggrConfig struct {
	Rules                     []StreamAggrRule             `json:"rules"`
	RuleConfigMap             *corev1.ConfigMapKeySelector `json:"configmap,omitempty"`
	KeepInput                 bool                         `json:"keepInput,omitempty"`
	DropInput                 bool                         `json:"dropInput,omitempty"`
	DedupInterval             string                       `json:"dedupInterval,omitempty"`
	DropInputLabels           []string                     `json:"dropInputLabels,omitempty"`
	IgnoreFirstIntervals      int                          `json:"ignoreFirstIntervals,omitempty"`
	IgnoreFirstSampleInterval string                       `json:"ignoreFirstSampleInterval,omitempty"`
	IgnoreOldSamples          bool                         `json:"ignoreOldSamples,omitempty"`
	EnableWindows             bool                         `json:"enableWindows,omitempty"`
}

// StreamAggrRule mirrors the operator's type of the same name.
type StreamAggrRule struct {
	Match                     StringOrArray   `json:"match,omitempty" yaml:"match,omitempty"`
	Interval                  string          `json:"interval" yaml:"interval"`
	NoAlignFlushToInterval    *bool           `json:"no_align_flush_to_interval,omitempty" yaml:"no_align_flush_to_interval,omitempty"`
	FlushOnShutdown           bool            `json:"flush_on_shutdown,omitempty" yaml:"flush_on_shutdown,omitempty"`
	DedupInterval             string          `json:"dedup_interval,omitempty" yaml:"dedup_interval,omitempty"`
	StalenessInterval         string          `json:"staleness_interval,omitempty" yaml:"staleness_interval,omitempty"`
	Outputs                   []string        `json:"outputs"`
	KeepMetricNames           *bool           `json:"keep_metric_names,omitempty" yaml:"keep_metric_names,omitempty"`
	IgnoreOldSamples          *bool           `json:"ignore_old_samples,omitempty" yaml:"ignore_old_samples,omitempty"`
	By                        []string        `json:"by,omitempty" yaml:"by,omitempty"`
	Without                   []string        `json:"without,omitempty" yaml:"without,omitempty"`
	IgnoreFirstIntervals      *int            `json:"ignore_first_intervals,omitempty" yaml:"ignore_first_intervals,omitempty"`
	IgnoreFirstSampleInterval string          `json:"ignoreFirstSampleInterval,omitempty" yaml:"ignore_first_sample_interval,omitempty"`
	DropInputLabels           *[]string       `json:"drop_input_labels,omitempty" yaml:"drop_input_labels,omitempty"`
	InputRelabelConfigs       []RelabelConfig `json:"input_relabel_configs,omitempty" yaml:"input_relabel_configs,omitempty"`
	OutputRelabelConfigs      []RelabelConfig `json:"output_relabel_configs,omitempty" yaml:"output_relabel_configs,omitempty"`
	EnableWindows             bool            `json:"enable_windows,omitempty" yaml:"enable_windows,omitempty"`
}

// StringOrArray mirrors the operator's type of the same name.
type StringOrArray []string

func (m *StringOrArray) UnmarshalJSON(data []byte) error {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return errors.Wrap(err, "cannot unmarshal match")
	}
	// A null reads as absent. The operator's method goes on to take the kind of
	// the nil value it decoded and panics, so the copy returns first: see doc.go.
	if raw == nil {
		return nil
	}
	rawType := reflect.TypeOf(raw)
	switch rawType.Kind() {
	case reflect.String:
		var match string
		if err := json.Unmarshal(data, &match); err != nil {
			return err
		}
		*m = []string{match}
		return nil
	case reflect.Slice, reflect.Array:
		var match []string
		if err := json.Unmarshal(data, &match); err != nil {
			return err
		}
		*m = match
		return nil
	default:
		return &json.UnmarshalTypeError{Value: string(data), Type: rawType}
	}
}

func (m *StringOrArray) MarshalJSON() ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	ms := *m
	switch {
	case len(ms) == 0:
		return json.Marshal("")
	case len(ms) == 1:
		return json.Marshal(ms[0])
	default:
		return json.Marshal([]string(ms))
	}
}

// TLSClientConfig mirrors the operator's type of the same name.
type TLSClientConfig struct {
	CASecretRef *corev1.SecretKeySelector `json:"ca_secret_ref,omitempty"`

	CAFile string `json:"ca_file,omitempty"`

	InsecureSkipVerify bool `json:"insecure_skip_verify,omitempty"`

	ServerName string `json:"server_name,omitempty"`

	Certs `json:",inline"`
}

// TLSConfig mirrors the operator's type of the same name.
type TLSConfig struct {
	CAFile             string                    `json:"caFile,omitempty" yaml:"-"`
	CA                 SecretOrConfigMap         `json:"ca,omitempty" yaml:"-"`
	CertFile           string                    `json:"certFile,omitempty" yaml:"cert_file,omitempty"`
	Cert               SecretOrConfigMap         `json:"cert,omitempty" yaml:"-"`
	KeyFile            string                    `json:"keyFile,omitempty" yaml:"key_file,omitempty"`
	KeySecret          *corev1.SecretKeySelector `json:"keySecret,omitempty" yaml:"-"`
	ServerName         string                    `json:"serverName,omitempty" yaml:"server_name,omitempty"`
	InsecureSkipVerify bool                      `json:"insecureSkipVerify,omitempty" yaml:"-"`
}

func (c *TLSConfig) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	type pc TLSConfig
	if err := decoder.Decode((*pc)(c)); err != nil {
		return err
	}

	return nil
}

// TLSServerConfig mirrors the operator's type of the same name.
type TLSServerConfig struct {
	ClientCASecretRef *corev1.SecretKeySelector `json:"client_ca_secret_ref,omitempty"`

	ClientCAFile string `json:"client_ca_file,omitempty"`

	ClientAuthType string `json:"client_auth_type,omitempty"`

	MinVersion string `json:"min_version,omitempty"`

	MaxVersion string `json:"max_version,omitempty"`

	CipherSuites []string `json:"cipher_suites,omitempty"`

	CurvePreferences []string `json:"curve_preferences,omitempty"`

	PreferServerCipherSuites *bool `json:"prefer_server_cipher_suites,omitempty"`

	Certs `json:",inline"`
}

// TargetRef mirrors the operator's type of the same name.
type TargetRef struct {
	Name string `json:"name,omitempty"`

	CRD *CRDRef `json:"crd,omitempty"`

	Static *StaticRef `json:"static,omitempty"`

	Paths []string `json:"paths,omitempty"`
	Hosts []string `json:"hosts,omitempty"`

	URLMapCommon `json:",omitempty"`

	TargetPathSuffix string `json:"target_path_suffix,omitempty"`

	QueryArgs []QueryArg `json:"query_args,omitempty"`

	TargetRefBasicAuth *TargetRefBasicAuth `json:"targetRefBasicAuth,omitempty"`
}

// TargetRefBasicAuth mirrors the operator's type of the same name.
type TargetRefBasicAuth struct {
	Username corev1.SecretKeySelector `json:"username"`

	Password corev1.SecretKeySelector `json:"password"`
}

// TelegramConfig mirrors the operator's type of the same name.
type TelegramConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	APIUrl string `json:"api_url,omitempty" yaml:"api_url,omitempty"`

	BotToken *corev1.SecretKeySelector `json:"bot_token" yaml:"bot_token"`

	ChatID int `json:"chat_id" yaml:"chat_id"`

	MessageThreadID int `json:"message_thread_id,omitempty"`

	Message string `json:"message,omitempty"`

	DisableNotifications *bool `json:"disable_notifications,omitempty" yaml:"disable_notifications,omitempty"`

	ParseMode string `json:"parse_mode,omitempty" yaml:"parse_mode"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// TimeInterval mirrors the operator's type of the same name.
type TimeInterval struct {
	Times []TimeRange `json:"times,omitempty"`

	Weekdays []string `json:"weekdays,omitempty"`

	DaysOfMonth []string `json:"days_of_month,omitempty" yaml:"days_of_month,omitempty"`

	Months []string `json:"months,omitempty"`

	Years []string `json:"years,omitempty"`

	Location string `json:"location,omitempty"`
}

// TimeIntervals mirrors the operator's type of the same name.
type TimeIntervals struct {
	Name string `json:"name,omitempty"`

	TimeIntervals []TimeInterval `json:"time_intervals" yaml:"time_intervals"`
}

// TimeRange mirrors the operator's type of the same name.
type TimeRange struct {
	StartTime string `json:"start_time" yaml:"start_time"`

	EndTime string `json:"end_time" yaml:"end_time"`
}

// URLMapCommon mirrors the operator's type of the same name.
type URLMapCommon struct {
	SrcQueryArgs []string `json:"src_query_args,omitempty" yaml:"src_query_args,omitempty"`

	SrcHeaders []string `json:"src_headers,omitempty" yaml:"src_headers,omitempty"`

	DiscoverBackendIPs *bool `json:"discover_backend_ips,omitempty" yaml:"discover_backend_ips,omitempty"`

	RequestHeaders []string `json:"headers,omitempty" yaml:"headers,omitempty"`

	ResponseHeaders []string `json:"response_headers,omitempty" yaml:"response_headers,omitempty"`

	RetryStatusCodes []int `json:"retry_status_codes,omitempty" yaml:"retry_status_codes,omitempty"`

	LoadBalancingPolicy *string `json:"load_balancing_policy,omitempty" yaml:"load_balancing_policy,omitempty"`

	DropSrcPathPrefixParts *int `json:"drop_src_path_prefix_parts,omitempty" yaml:"drop_src_path_prefix_parts,omitempty"`
}

// UnauthorizedAccessConfigURLMap mirrors the operator's type of the same name.
type UnauthorizedAccessConfigURLMap struct {
	SrcPaths []string `json:"src_paths,omitempty" yaml:"src_paths,omitempty"`

	SrcHosts []string `json:"src_hosts,omitempty" yaml:"src_hosts,omitempty"`

	URLPrefix StringOrArray `json:"url_prefix,omitempty" yaml:"url_prefix,omitempty"`

	URLMapCommon `json:",omitempty" yaml:",inline"`
}

// VMAgentRemoteWriteSettings mirrors the operator's type of the same name.
type VMAgentRemoteWriteSettings struct {
	MaxBlockSize       *int32            `json:"maxBlockSize,omitempty"`
	MaxDiskUsagePerURL *BytesString      `json:"maxDiskUsagePerURL,omitempty"`
	Queues             *int32            `json:"queues,omitempty"`
	ShowURL            *bool             `json:"showURL,omitempty"`
	TmpDataPath        *string           `json:"tmpDataPath,omitempty"`
	FlushInterval      *string           `json:"flushInterval,omitempty"`
	Labels             map[string]string `json:"label,omitempty"`
	UseMultiTenantMode bool              `json:"useMultiTenantMode,omitempty"`
}

// VMAgentRemoteWriteSpec mirrors the operator's type of the same name.
type VMAgentRemoteWriteSpec struct {
	URL                    string                       `json:"url"`
	BasicAuth              *BasicAuth                   `json:"basicAuth,omitempty"`
	BearerTokenSecret      *corev1.SecretKeySelector    `json:"bearerTokenSecret,omitempty"`
	UrlRelabelConfig       *corev1.ConfigMapKeySelector `json:"urlRelabelConfig,omitempty"`
	InlineUrlRelabelConfig []*RelabelConfig             `json:"inlineUrlRelabelConfig,omitempty"`
	OAuth2                 *OAuth2                      `json:"oauth2,omitempty"`
	TLSConfig              *TLSConfig                   `json:"tlsConfig,omitempty"`
	SendTimeout            *string                      `json:"sendTimeout,omitempty"`
	Headers                []string                     `json:"headers,omitempty"`
	StreamAggrConfig       *StreamAggrConfig            `json:"streamAggrConfig,omitempty"`
	MaxDiskUsage           *BytesString                 `json:"maxDiskUsage,omitempty"`
	ForceVMProto           bool                         `json:"forceVMProto,omitempty"`
	ProxyURL               *string                      `json:"proxyURL,omitempty"`
	AWS                    *AWS                         `json:"aws,omitempty"`
	Queues                 *int32                       `json:"queues,omitempty"`
}

// VMAgentSpec mirrors the operator's type of the same name.
type VMAgentSpec struct {
	PodMetadata                            *EmbeddedObjectMetadata                                 `json:"podMetadata,omitempty"`
	ManagedMetadata                        *ManagedObjectsMetadata                                 `json:"managedMetadata,omitempty"`
	LogLevel                               string                                                  `json:"logLevel,omitempty"`
	LogFormat                              string                                                  `json:"logFormat,omitempty"`
	APIServerConfig                        *APIServerConfig                                        `json:"apiServerConfig,omitempty"`
	RemoteWrite                            []VMAgentRemoteWriteSpec                                `json:"remoteWrite"`
	RemoteWriteSettings                    *VMAgentRemoteWriteSettings                             `json:"remoteWriteSettings,omitempty"`
	StreamAggrConfig                       *StreamAggrConfig                                       `json:"streamAggrConfig,omitempty"`
	InsertPorts                            *InsertPorts                                            `json:"insertPorts,omitempty"`
	ServiceSpec                            *AdditionalServiceSpec                                  `json:"serviceSpec,omitempty"`
	ServiceScrapeSpec                      *VMServiceScrapeSpec                                    `json:"serviceScrapeSpec,omitempty"`
	ShardCount                             *int32                                                  `json:"shardCount,omitempty"`
	UpdateStrategy                         *appsv1.DeploymentStrategyType                          `json:"updateStrategy,omitempty"`
	RollingUpdate                          *appsv1.RollingUpdateDeployment                         `json:"rollingUpdate,omitempty"`
	PodDisruptionBudget                    *EmbeddedPodDisruptionBudgetSpec                        `json:"podDisruptionBudget,omitempty"`
	NetworkPolicy                          *EmbeddedNetworkPolicy                                  `json:"networkPolicy,omitempty"`
	DaemonSetMode                          bool                                                    `json:"daemonSetMode,omitempty"`
	DaemonSetUpdateStrategy                *appsv1.DaemonSetUpdateStrategyType                     `json:"daemonSetUpdateStrategy,omitempty"`
	DaemonSetRollingUpdateStrategyBehavior *appsv1.RollingUpdateDaemonSet                          `json:"daemonSetRollingUpdateStrategyBehavior,omitempty"`
	StatefulMode                           bool                                                    `json:"statefulMode,omitempty"`
	StatefulStorage                        *StorageSpec                                            `json:"statefulStorage,omitempty"`
	StatefulRollingUpdateStrategy          appsv1.StatefulSetUpdateStrategyType                    `json:"statefulRollingUpdateStrategy,omitempty"`
	StatefulRollingUpdateStrategyBehavior  *StatefulSetUpdateStrategyBehavior                      `json:"statefulRollingUpdateStrategyBehavior,omitempty"`
	PersistentVolumeClaimRetentionPolicy   *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`
	ClaimTemplates                         []corev1.PersistentVolumeClaim                          `json:"claimTemplates,omitempty"`
	License                                *License                                                `json:"license,omitempty"`
	ServiceAccountName                     string                                                  `json:"serviceAccountName,omitempty"`
	UseLegacyNaming                        bool                                                    `json:"useLegacyNaming,omitempty"`
	ComponentVersion                       string                                                  `json:"componentVersion,omitempty"`
	HPA                                    *EmbeddedHPA                                            `json:"hpa,omitempty"`
	VPA                                    *EmbeddedVPA                                            `json:"vpa,omitempty"`
	CommonRelabelParams                    `json:",inline,omitempty"`
	CommonScrapeParams                     `json:",inline,omitempty"`
	CommonConfigReloaderParams             `json:",inline,omitempty"`
	CommonAppsParams                       `json:",inline,omitempty"`
}

// VMAlertDatasourceSpec mirrors the operator's type of the same name.
type VMAlertDatasourceSpec struct {
	URL      string `json:"url"`
	HTTPAuth `json:",inline,omitempty"`
}

// VMAlertNotifierSpec mirrors the operator's type of the same name.
type VMAlertNotifierSpec struct {
	URL      string             `json:"url,omitempty"`
	Selector *DiscoverySelector `json:"selector,omitempty"`
	HTTPAuth `json:",inline,omitempty"`
}

// VMAlertRemoteReadSpec mirrors the operator's type of the same name.
type VMAlertRemoteReadSpec struct {
	URL      string  `json:"url"`
	Lookback *string `json:"lookback,omitempty"`
	HTTPAuth `json:",inline,omitempty"`
}

// VMAlertRemoteWriteSpec mirrors the operator's type of the same name.
type VMAlertRemoteWriteSpec struct {
	URL           string  `json:"url"`
	Concurrency   *int32  `json:"concurrency,omitempty"`
	FlushInterval *string `json:"flushInterval,omitempty"`
	MaxBatchSize  *int32  `json:"maxBatchSize,omitempty"`
	MaxQueueSize  *int32  `json:"maxQueueSize,omitempty"`
	HTTPAuth      `json:",inline,omitempty"`
}

// VMAlertSpec mirrors the operator's type of the same name.
type VMAlertSpec struct {
	PodMetadata                *EmbeddedObjectMetadata          `json:"podMetadata,omitempty"`
	ManagedMetadata            *ManagedObjectsMetadata          `json:"managedMetadata,omitempty"`
	LogFormat                  string                           `json:"logFormat,omitempty"`
	LogLevel                   string                           `json:"logLevel,omitempty"`
	EvaluationInterval         string                           `json:"evaluationInterval,omitempty"`
	EnforcedNamespaceLabel     string                           `json:"enforcedNamespaceLabel,omitempty"`
	SelectAllByDefault         bool                             `json:"selectAllByDefault,omitempty"`
	RuleSelector               *metav1.LabelSelector            `json:"ruleSelector,omitempty"`
	RuleNamespaceSelector      *metav1.LabelSelector            `json:"ruleNamespaceSelector,omitempty"`
	Notifier                   *VMAlertNotifierSpec             `json:"notifier,omitempty"`
	Notifiers                  []VMAlertNotifierSpec            `json:"notifiers,omitempty"`
	NotifierConfigRef          *corev1.SecretKeySelector        `json:"notifierConfigRef,omitempty"`
	RemoteWrite                *VMAlertRemoteWriteSpec          `json:"remoteWrite,omitempty"`
	RemoteRead                 *VMAlertRemoteReadSpec           `json:"remoteRead,omitempty"`
	RulePath                   []string                         `json:"rulePath,omitempty"`
	Datasource                 VMAlertDatasourceSpec            `json:"datasource"`
	ExternalLabels             map[string]string                `json:"externalLabels,omitempty"`
	ServiceSpec                *AdditionalServiceSpec           `json:"serviceSpec,omitempty"`
	ServiceScrapeSpec          *VMServiceScrapeSpec             `json:"serviceScrapeSpec,omitempty"`
	UpdateStrategy             *appsv1.DeploymentStrategyType   `json:"updateStrategy,omitempty"`
	RollingUpdate              *appsv1.RollingUpdateDeployment  `json:"rollingUpdate,omitempty"`
	PodDisruptionBudget        *EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`
	VPA                        *EmbeddedVPA                     `json:"vpa,omitempty"`
	NetworkPolicy              *EmbeddedNetworkPolicy           `json:"networkPolicy,omitempty"`
	License                    *License                         `json:"license,omitempty"`
	ServiceAccountName         string                           `json:"serviceAccountName,omitempty"`
	UseLegacyNaming            bool                             `json:"useLegacyNaming,omitempty"`
	ComponentVersion           string                           `json:"componentVersion,omitempty"`
	CommonConfigReloaderParams `json:",inline,omitempty"`
	CommonAppsParams           `json:",inline,omitempty"`
}

// VMAlertmanagerConfigSpec mirrors the operator's type of the same name.
type VMAlertmanagerConfigSpec struct {
	Route *Route `json:"route"`

	Receivers []Receiver `json:"receivers"`

	InhibitRules []InhibitRule `json:"inhibit_rules,omitempty" yaml:"inhibit_rules,omitempty"`

	TimeIntervals []TimeIntervals `json:"time_intervals,omitempty" yaml:"time_intervals,omitempty"`
}

// VMAlertmanagerEventRecorder mirrors the operator's type of the same name.
type VMAlertmanagerEventRecorder struct {
	FileOutputs []VMAlertmanagerEventRecorderFileOutput `json:"fileOutputs,omitempty"`

	WebhookOutputs []VMAlertmanagerEventRecorderWebhookOutput `json:"webhookOutputs,omitempty"`

	KafkaOutputs []VMAlertmanagerEventRecorderKafkaOutput `json:"kafkaOutputs,omitempty"`

	StdoutOutput bool `json:"stdoutOutput,omitempty"`
}

// VMAlertmanagerEventRecorderFileOutput mirrors the operator's type of the same name.
type VMAlertmanagerEventRecorderFileOutput struct {
	Path string `json:"path"`
}

// VMAlertmanagerEventRecorderKafkaOutput mirrors the operator's type of the same name.
type VMAlertmanagerEventRecorderKafkaOutput struct {
	Brokers []string `json:"brokers"`

	Topic string `json:"topic"`

	ClientID string `json:"clientID,omitempty"`

	Format string `json:"format,omitempty"`

	Acks string `json:"acks,omitempty"`

	Compression string `json:"compression,omitempty"`

	BufferSize int32 `json:"bufferSize,omitempty"`

	TLSConfig *TLSClientConfig `json:"tlsConfig,omitempty"`
}

// VMAlertmanagerEventRecorderWebhookOutput mirrors the operator's type of the same name.
type VMAlertmanagerEventRecorderWebhookOutput struct {
	URL *string `json:"url,omitempty"`

	URLSecret *corev1.SecretKeySelector `json:"urlSecret,omitempty"`

	HTTPConfig *HTTPConfig `json:"httpConfig,omitempty"`

	Timeout string `json:"timeout,omitempty"`

	Workers int32 `json:"workers,omitempty"`

	MaxRetries int32 `json:"maxRetries,omitempty"`

	RetryBackoff string `json:"retryBackoff,omitempty"`

	Batch bool `json:"batch,omitempty"`

	BatchMaxEvents int32 `json:"batchMaxEvents,omitempty"`

	BatchMaxBytes int32 `json:"batchMaxBytes,omitempty"`

	BatchFlushInterval string `json:"batchFlushInterval,omitempty"`
}

// VMAlertmanagerGossipConfig mirrors the operator's type of the same name.
type VMAlertmanagerGossipConfig struct {
	TLSServerConfig *TLSServerConfig `json:"tls_server_config,omitempty"`

	TLSClientConfig *TLSClientConfig `json:"tls_client_config,omitempty"`
}

// VMAlertmanagerHTTPConfig mirrors the operator's type of the same name.
type VMAlertmanagerHTTPConfig struct {
	HTTP2 bool `json:"http2,omitempty"`

	Headers map[string]string `json:"headers,omitempty"`
}

// VMAlertmanagerSpec mirrors the operator's type of the same name.
type VMAlertmanagerSpec struct {
	PodMetadata *EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	ManagedMetadata *ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	Templates []ConfigMapKeyReference `json:"templates,omitempty"`

	ConfigRawYaml string `json:"configRawYaml,omitempty"`

	ConfigSecret string `json:"configSecret,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	Retention string `json:"retention,omitempty"`

	Storage *StorageSpec `json:"storage,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	ExternalURL string `json:"externalURL,omitempty"`

	RoutePrefix string `json:"routePrefix,omitempty"`

	ClusterDomainName string `json:"clusterDomainName,omitempty"`

	ListenLocal bool `json:"listenLocal,omitempty"`

	AdditionalPeers []string `json:"additionalPeers,omitempty"`

	ClusterAdvertiseAddress string `json:"clusterAdvertiseAddress,omitempty"`

	PortName string `json:"portName,omitempty"`

	ServiceSpec *AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	NetworkPolicy *EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	SelectAllByDefault bool `json:"selectAllByDefault,omitempty"`

	ConfigSelector *metav1.LabelSelector `json:"configSelector,omitempty"`

	ConfigNamespaceSelector *metav1.LabelSelector `json:"configNamespaceSelector,omitempty"`

	DisableNamespaceMatcher bool `json:"disableNamespaceMatcher,omitempty"`

	EnforcedNamespaceLabel string `json:"enforcedNamespaceLabel,omitempty"`

	DisableRouteContinueEnforce bool `json:"disableRouteContinueEnforce,omitempty"`

	EnforcedTopRouteMatchers []string `json:"enforcedTopRouteMatchers,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	WebConfig *VMAlertmanagerWebConfig `json:"webConfig,omitempty"`

	GossipConfig *VMAlertmanagerGossipConfig `json:"gossipConfig,omitempty"`

	TracingConfig *VMAlertmanagerTracingConfig `json:"tracingConfig,omitempty"`

	EventRecorder *VMAlertmanagerEventRecorder `json:"eventRecorder,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty"`

	ArbitraryFSAccessThroughSMs ArbitraryFSAccessThroughSMsConfig `json:"arbitraryFSAccessThroughSMs,omitempty"`

	ComponentVersion string `json:"componentVersion,omitempty"`

	VPA *EmbeddedVPA `json:"vpa,omitempty"`

	CommonConfigReloaderParams `json:",inline,omitempty"`
	CommonAppsParams           `json:",inline,omitempty"`
}

// VMAlertmanagerTracingConfig mirrors the operator's type of the same name.
type VMAlertmanagerTracingConfig struct {
	ClientType string `json:"client_type,omitempty"`

	Endpoint string `json:"endpoint"`

	SamplingFraction string `json:"sampling_fraction,omitempty"`

	Insecure bool `json:"insecure,omitempty"`

	TLSConfig *TLSClientConfig `json:"tls_config,omitempty"`

	Headers map[string]string `json:"headers,omitempty"`

	Compression string `json:"compression,omitempty"`

	Timeout string `json:"timeout,omitempty"`
}

// VMAlertmanagerWebConfig mirrors the operator's type of the same name.
type VMAlertmanagerWebConfig struct {
	TLSServerConfig *TLSServerConfig `json:"tls_server_config,omitempty"`

	HTTPServerConfig *VMAlertmanagerHTTPConfig `json:"http_server_config,omitempty"`

	BasicAuthUsers map[string]string `json:"basic_auth_users,omitempty"`
}

// VMAuthLoadBalancer mirrors the operator's type of the same name.
type VMAuthLoadBalancer struct {
	Enabled                bool                   `json:"enabled,omitempty"`
	DisableInsertBalancing bool                   `json:"disableInsertBalancing,omitempty"`
	DisableSelectBalancing bool                   `json:"disableSelectBalancing,omitempty"`
	Spec                   VMAuthLoadBalancerSpec `json:"spec,omitempty"`
}

// VMAuthLoadBalancerSpec mirrors the operator's type of the same name.
type VMAuthLoadBalancerSpec struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	AdditionalServiceSpec *AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	PodDisruptionBudget *EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	NetworkPolicy *EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	UpdateStrategy *appsv1.DeploymentStrategyType `json:"updateStrategy,omitempty"`

	RollingUpdate *appsv1.RollingUpdateDeployment `json:"rollingUpdate,omitempty"`

	License *License `json:"license,omitempty"`

	HPA              *EmbeddedHPA `json:"hpa,omitempty"`
	CommonAppsParams `json:",inline"`
}

// VMAuthSpec mirrors the operator's type of the same name.
type VMAuthSpec struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *EmbeddedObjectMetadata `json:"podMetadata,omitempty" yaml:"podMetadata,omitempty"`

	ManagedMetadata *ManagedObjectsMetadata `json:"managedMetadata,omitempty" yaml:"managedMetadata,omitempty"`

	LogLevel string `json:"logLevel,omitempty" yaml:"logLevel,omitempty"`

	LogFormat string `json:"logFormat,omitempty" yaml:"logFormat,omitempty"`

	SelectAllByDefault bool `json:"selectAllByDefault,omitempty" yaml:"selectAllByDefault,omitempty"`

	ArbitraryFSAccessThroughSMs ArbitraryFSAccessThroughSMsConfig `json:"arbitraryFSAccessThroughSMs,omitempty"`

	UserSelector *metav1.LabelSelector `json:"userSelector,omitempty" yaml:"userSelector,omitempty"`

	UserNamespaceSelector *metav1.LabelSelector `json:"userNamespaceSelector,omitempty" yaml:"userNamespaceSelector,omitempty"`

	ServiceSpec *AdditionalServiceSpec `json:"serviceSpec,omitempty" yaml:"serviceSpec,omitempty"`

	ServiceScrapeSpec *VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty" yaml:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty" yaml:"podDisruptionBudget,omitempty"`

	NetworkPolicy *EmbeddedNetworkPolicy `json:"networkPolicy,omitempty" yaml:"networkPolicy,omitempty"`

	Ingress *EmbeddedIngress `json:"ingress,omitempty"`

	HTTPRoute *EmbeddedHTTPRoute `json:"httpRoute,omitempty"`

	UnauthorizedAccessConfig []UnauthorizedAccessConfigURLMap `json:"unauthorizedAccessConfig,omitempty" yaml:"unauthorizedAccessConfig,omitempty"`

	VMUserConfigOptions `json:",inline" yaml:",inline"`

	DefaultTargetRefs []TargetRef `json:"defaultTargetRefs,omitempty" yaml:"-"`

	UnauthorizedUserAccessSpec *VMAuthUnauthorizedUserAccessSpec `json:"unauthorizedUserAccessSpec,omitempty" yaml:"unauthorizedUserAccessSpec,omitempty"`

	License *License `json:"license,omitempty"`

	ConfigSecret string `json:"configSecret,omitempty" yaml:"configSecret,omitempty"`

	ExternalConfig `json:"externalConfig,omitempty" yaml:"externalConfig,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty" yaml:"serviceAccountName,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty" yaml:"useLegacyNaming,omitempty"`

	WaitForConfigReload *bool `json:"waitForConfigReload,omitempty"`

	CommonConfigReloaderParams `json:",inline,omitempty" yaml:",inline"`
	CommonAppsParams           `json:",inline,omitempty" yaml:",inline"`

	InternalListenPort string `json:"internalListenPort,omitempty"`

	UseProxyProtocol bool `json:"useProxyProtocol,omitempty"`

	UpdateStrategy *appsv1.DeploymentStrategyType `json:"updateStrategy,omitempty"`

	RollingUpdate *appsv1.RollingUpdateDeployment `json:"rollingUpdate,omitempty"`

	HPA *EmbeddedHPA `json:"hpa,omitempty"`

	VPA *EmbeddedVPA `json:"vpa,omitempty"`
}

// VMAuthUnauthorizedUserAccessSpec mirrors the operator's type of the same name.
type VMAuthUnauthorizedUserAccessSpec struct {
	URLPrefix StringOrArray `json:"url_prefix,omitempty" yaml:"url_prefix,omitempty"`

	URLMap []UnauthorizedAccessConfigURLMap `json:"url_map,omitempty" yaml:"url_map,omitempty"`

	TargetRefs []TargetRef `json:"targetRefs,omitempty" yaml:"-"`

	MetricLabels        map[string]string `json:"metric_labels,omitempty" yaml:"metric_labels"`
	VMUserConfigOptions `json:",inline" yaml:",inline"`
}

// VMBackup mirrors the operator's type of the same name.
type VMBackup struct {
	SnapshotCreateURL           string                      `json:"snapshotCreateURL,omitempty"`
	SnapshotDeleteURL           string                      `json:"snapshotDeleteURL,omitempty"`
	Concurrency                 *int32                      `json:"concurrency,omitempty"`
	Destination                 string                      `json:"destination,omitempty"`
	DestinationDisableSuffixAdd bool                        `json:"destinationDisableSuffixAdd,omitempty"`
	CustomS3Endpoint            *string                     `json:"customS3Endpoint,omitempty"`
	CredentialsSecret           *corev1.SecretKeySelector   `json:"credentialsSecret,omitempty"`
	DisableHourly               *bool                       `json:"disableHourly,omitempty"`
	DisableDaily                *bool                       `json:"disableDaily,omitempty"`
	DisableWeekly               *bool                       `json:"disableWeekly,omitempty"`
	DisableMonthly              *bool                       `json:"disableMonthly,omitempty"`
	Image                       Image                       `json:"image,omitempty"`
	Port                        string                      `json:"port,omitempty"`
	LogFormat                   *string                     `json:"logFormat,omitempty"`
	LogLevel                    *string                     `json:"logLevel,omitempty"`
	Resources                   corev1.ResourceRequirements `json:"resources,omitempty"`
	ExtraArgs                   map[string]string           `json:"extraArgs,omitempty"`
	ExtraEnvs                   []corev1.EnvVar             `json:"extraEnvs,omitempty"`
	ExtraEnvsFrom               []corev1.EnvFromSource      `json:"extraEnvsFrom,omitempty"`
	VolumeMounts                []corev1.VolumeMount        `json:"volumeMounts,omitempty"`
	Restore                     *VMRestore                  `json:"restore,omitempty"`
}

// VMClusterDiscovery mirrors the operator's type of the same name.
type VMClusterDiscovery struct {
	Enabled bool `json:"enabled"`

	Interval string `json:"interval,omitempty"`

	Filter string `json:"filter,omitempty"`
}

// VMClusterSpec mirrors the operator's type of the same name.
type VMClusterSpec struct {
	RetentionPeriod string `json:"retentionPeriod,omitempty"`

	ReplicationFactor *int32 `json:"replicationFactor,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	ClusterVersion string `json:"clusterVersion,omitempty"`

	ClusterDomainName string `json:"clusterDomainName,omitempty"`

	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`

	License *License `json:"license,omitempty"`

	Downsampling *DownsamplingConfig `json:"downsampling,omitempty"`

	VMSelect *VMSelect `json:"vmselect,omitempty"`

	VMInsert *VMInsert `json:"vminsert,omitempty"`

	VMStorage *VMStorage `json:"vmstorage,omitempty"`

	Paused bool `json:"paused,omitempty"`

	UseLegacyNaming bool `json:"useLegacyNaming,omitempty"`

	UseStrictSecurity *bool `json:"useStrictSecurity,omitempty"`

	RequestsLoadBalancer VMAuthLoadBalancer `json:"requestsLoadBalancer,omitempty"`

	ManagedMetadata *ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	Discovery *VMClusterDiscovery `json:"discovery,omitempty"`
}

// VMInsert mirrors the operator's type of the same name.
type VMInsert struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	InsertPorts *InsertPorts `json:"insertPorts,omitempty"`

	ClusterNativePort string `json:"clusterNativeListenPort,omitempty"`

	ServiceSpec *AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	UpdateStrategy *appsv1.DeploymentStrategyType `json:"updateStrategy,omitempty"`

	RollingUpdate *appsv1.RollingUpdateDeployment `json:"rollingUpdate,omitempty"`

	PodDisruptionBudget *EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	HPA *EmbeddedHPA `json:"hpa,omitempty"`

	VPA *EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	Discovery *VMClusterDiscovery `json:"discovery,omitempty"`

	CommonAppsParams `json:",inline"`
}

// VMRestore mirrors the operator's type of the same name.
type VMRestore struct {
	OnStart *VMRestoreOnStartConfig `json:"onStart,omitempty"`
}

// VMRestoreOnStartConfig mirrors the operator's type of the same name.
type VMRestoreOnStartConfig struct {
	Enabled bool `json:"enabled,omitempty"`
}

// VMScrapeParams mirrors the operator's type of the same name.
type VMScrapeParams struct {
	DisableCompression  *bool              `json:"disable_compression,omitempty"`
	DisableKeepAlive    *bool              `json:"disable_keep_alive,omitempty"`
	DisableStaleMarkers *bool              `json:"no_stale_markers,omitempty"`
	StreamParse         *bool              `json:"stream_parse,omitempty"`
	ScrapeAlignInterval *string            `json:"scrape_align_interval,omitempty"`
	ScrapeOffset        *string            `json:"scrape_offset,omitempty"`
	ProxyClientConfig   *ProxyClientConfig `json:"proxy_client_config,omitempty"`
	Headers             []string           `json:"headers,omitempty"`
}

// VMSelect mirrors the operator's type of the same name.
type VMSelect struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	CacheMountPath string `json:"cacheMountPath,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	StorageSpec *StorageSpec `json:"storage,omitempty"`

	ClusterNativePort string `json:"clusterNativeListenPort,omitempty"`

	ServiceSpec *AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	HPA *EmbeddedHPA `json:"hpa,omitempty"`

	VPA *EmbeddedVPA `json:"vpa,omitempty"`

	NetworkPolicy *EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	RollingUpdateStrategyBehavior *StatefulSetUpdateStrategyBehavior `json:"rollingUpdateStrategyBehavior,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	Discovery *VMClusterDiscovery `json:"discovery,omitempty"`

	ExtraStorageNodes []VMStorageNode `json:"extraStorageNodes,omitempty"`

	CommonAppsParams `json:",inline"`
}

// VMServiceScrapeSpec mirrors the operator's type of the same name.
type VMServiceScrapeSpec struct {
	DiscoveryRole     string               `json:"discoveryRole,omitempty"`
	JobLabel          string               `json:"jobLabel,omitempty"`
	TargetLabels      []string             `json:"targetLabels,omitempty"`
	PodTargetLabels   []string             `json:"podTargetLabels,omitempty"`
	Endpoints         []Endpoint           `json:"endpoints"`
	Selector          metav1.LabelSelector `json:"selector,omitempty"`
	NamespaceSelector NamespaceSelector    `json:"namespaceSelector,omitempty"`
	SampleLimit       int                  `json:"sampleLimit,omitempty"`
	SeriesLimit       int                  `json:"seriesLimit,omitempty"`
	AttachMetadata    AttachMetadata       `json:"attach_metadata,omitempty"`
	ScrapeClassName   *string              `json:"scrapeClass,omitempty"`
}

// VMSingleSpec mirrors the operator's type of the same name.
type VMSingleSpec struct {
	PodMetadata                *EmbeddedObjectMetadata           `json:"podMetadata,omitempty"`
	ManagedMetadata            *ManagedObjectsMetadata           `json:"managedMetadata,omitempty"`
	LogLevel                   string                            `json:"logLevel,omitempty"`
	LogFormat                  string                            `json:"logFormat,omitempty"`
	StorageDataPath            string                            `json:"storageDataPath,omitempty"`
	Storage                    *corev1.PersistentVolumeClaimSpec `json:"storage,omitempty"`
	StorageMetadata            EmbeddedObjectMetadata            `json:"storageMetadata,omitempty"`
	InsertPorts                *InsertPorts                      `json:"insertPorts,omitempty"`
	RemovePvcAfterDelete       bool                              `json:"removePvcAfterDelete,omitempty"`
	RetentionPeriod            string                            `json:"retentionPeriod,omitempty"`
	VMBackup                   *VMBackup                         `json:"vmBackup,omitempty"`
	License                    *License                          `json:"license,omitempty"`
	ServiceSpec                *AdditionalServiceSpec            `json:"serviceSpec,omitempty"`
	ServiceScrapeSpec          *VMServiceScrapeSpec              `json:"serviceScrapeSpec,omitempty"`
	StreamAggrConfig           *StreamAggrConfig                 `json:"streamAggrConfig,omitempty"`
	Downsampling               *DownsamplingConfig               `json:"downsampling,omitempty"`
	RetentionFilters           *RetentionFiltersConfig           `json:"retentionFilters,omitempty"`
	APIServerConfig            *APIServerConfig                  `json:"apiServerConfig,omitempty"`
	ServiceAccountName         string                            `json:"serviceAccountName,omitempty"`
	UseLegacyNaming            bool                              `json:"useLegacyNaming,omitempty"`
	ComponentVersion           string                            `json:"componentVersion,omitempty"`
	VPA                        *EmbeddedVPA                      `json:"vpa,omitempty"`
	NetworkPolicy              *EmbeddedNetworkPolicy            `json:"networkPolicy,omitempty"`
	CommonRelabelParams        `json:",inline,omitempty"`
	CommonScrapeParams         `json:",inline,omitempty"`
	CommonConfigReloaderParams `json:",inline,omitempty"`
	CommonAppsParams           `json:",inline"`
}

// VMStorage mirrors the operator's type of the same name.
type VMStorage struct {
	ComponentVersion string `json:"componentVersion,omitempty"`

	PodMetadata *EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	StorageDataPath string `json:"storageDataPath,omitempty"`

	Storage *StorageSpec `json:"storage,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	HPA *EmbeddedHPA `json:"hpa,omitempty"`

	VPA *EmbeddedVPA `json:"vpa,omitempty"`

	VMInsertPort string `json:"vmInsertPort,omitempty"`

	VMSelectPort string `json:"vmSelectPort,omitempty"`

	VMBackup *VMBackup `json:"vmBackup,omitempty"`

	RetentionFilters *RetentionFiltersConfig `json:"retentionFilters,omitempty"`

	ServiceSpec *AdditionalServiceSpec `json:"serviceSpec,omitempty"`

	ServiceScrapeSpec *VMServiceScrapeSpec `json:"serviceScrapeSpec,omitempty"`

	PodDisruptionBudget *EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	NetworkPolicy *EmbeddedNetworkPolicy `json:"networkPolicy,omitempty"`

	MaintenanceInsertNodeIDs []int32 `json:"maintenanceInsertNodeIDs,omitempty"`

	MaintenanceSelectNodeIDs []int32 `json:"maintenanceSelectNodeIDs,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	RollingUpdateStrategyBehavior *StatefulSetUpdateStrategyBehavior `json:"rollingUpdateStrategyBehavior,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	CommonAppsParams `json:",inline"`
}

// VMStorageNode mirrors the operator's type of the same name.
type VMStorageNode struct {
	Addr string `json:"addr"`
}

// VMUserAccessLog mirrors the operator's type of the same name.
type VMUserAccessLog struct {
	Filters *VMUserAccessLogFilters `json:"filters,omitempty" yaml:"filters,omitempty"`

	Headers []string `json:"headers,omitempty" yaml:"headers,omitempty"`
}

// VMUserAccessLogFilters mirrors the operator's type of the same name.
type VMUserAccessLogFilters struct {
	SkipStatusCodes []int `json:"skip_status_codes,omitempty" yaml:"skip_status_codes,omitempty"`
}

// VMUserConfigOptions mirrors the operator's type of the same name.
type VMUserConfigOptions struct {
	DefaultURLs []string `json:"default_url,omitempty" yaml:"default_url,omitempty"`

	TLSConfig *TLSConfig `json:"tlsConfig,omitempty" yaml:"tlsConfig,omitempty"`

	IPFilters VMUserIPFilters `json:"ip_filters,omitempty" yaml:"ip_filters,omitempty"`

	DiscoverBackendIPs *bool `json:"discover_backend_ips,omitempty" yaml:"discover_backend_ips,omitempty"`

	Headers []string `json:"headers,omitempty"`

	ResponseHeaders []string `json:"response_headers,omitempty" yaml:"response_headers,omitempty"`

	RetryStatusCodes []int `json:"retry_status_codes,omitempty" yaml:"retry_status_codes,omitempty"`

	MaxConcurrentRequests *int `json:"max_concurrent_requests,omitempty" yaml:"max_concurrent_requests,omitempty"`

	LoadBalancingPolicy *string `json:"load_balancing_policy,omitempty" yaml:"load_balancing_policy,omitempty"`

	DropSrcPathPrefixParts *int `json:"drop_src_path_prefix_parts,omitempty" yaml:"drop_src_path_prefix_parts,omitempty"`

	DumpRequestOnErrors *bool `json:"dump_request_on_errors,omitempty"`

	AccessLog *VMUserAccessLog `json:"access_log,omitempty" yaml:"access_log,omitempty"`
}

// VMUserIPFilters mirrors the operator's type of the same name.
type VMUserIPFilters struct {
	DenyList  []string `json:"deny_list,omitempty"`
	AllowList []string `json:"allow_list,omitempty"`
}

// VictorOpsConfig mirrors the operator's type of the same name.
type VictorOpsConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	APIKey *corev1.SecretKeySelector `json:"api_key,omitempty" yaml:"api_key,omitempty"`

	APIURL string `json:"api_url,omitempty" yaml:"api_url,omitempty"`

	RoutingKey string `json:"routing_key" yaml:"routing_key"`

	MessageType string `json:"message_type,omitempty" yaml:"message_type,omitempty"`

	EntityDisplayName string `json:"entity_display_name,omitempty" yaml:"entity_display_name,omitempty"`

	StateMessage string `json:"state_message,omitempty" yaml:"state_message,omitempty"`

	MonitoringTool string `json:"monitoring_tool,omitempty" yaml:"monitoring_tool,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`

	CustomFields map[string]string `json:"custom_fields,omitempty" yaml:"custom_fields,omitempty"`
}

// WebexConfig mirrors the operator's type of the same name.
type WebexConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	URL *string `json:"api_url,omitempty" yaml:"api_url,omitempty"`

	RoomId string `json:"room_id,omitempty" yaml:"room_id,omitempty"`

	Message string `json:"message,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}

// WebhookConfig mirrors the operator's type of the same name.
type WebhookConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	URL *string `json:"url,omitempty"`

	URLSecret *corev1.SecretKeySelector `json:"url_secret,omitempty" yaml:"url_secret,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`

	MaxAlerts int32 `json:"max_alerts,omitempty" yaml:"max_alerts,omitempty"`

	Timeout string `json:"timeout,omitempty"`
}

// WechatConfig mirrors the operator's type of the same name.
type WechatConfig struct {
	SendResolved *bool `json:"send_resolved,omitempty" yaml:"send_resolved,omitempty"`

	APISecret *corev1.SecretKeySelector `json:"api_secret,omitempty" yaml:"api_secret,omitempty"`

	APIURL string `json:"api_url,omitempty" yaml:"api_url,omitempty"`

	CorpID string `json:"corp_id,omitempty" yaml:"corp_id,omitempty"`

	AgentID string `json:"agent_id,omitempty" yaml:"agent_id,omitempty"`

	ToUser string `json:"to_user,omitempty" yaml:"to_user,omitempty"`

	ToParty string `json:"to_party,omitempty" yaml:"to_party,omitempty"`

	ToTag string `json:"to_tag,omitempty" yaml:"to_tag,omitempty"`

	Message string `json:"message,omitempty"`

	MessageType string `json:"message_type,omitempty" yaml:"message_type,omitempty"`

	HTTPConfig *HTTPConfig `json:"http_config,omitempty" yaml:"http_config,omitempty"`
}
