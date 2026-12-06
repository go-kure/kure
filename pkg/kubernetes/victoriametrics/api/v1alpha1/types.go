// Types copied from github.com/VictoriaMetrics/operator/api v0.76.0, operator/v1alpha1 (Apache-2.0); see doc.go.

package v1alpha1

import (
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	vmv1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1"
	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

// ZonePlaceholder is the string the operator replaces with a zone's name in
// the zoneCommon section before it merges a zone's own settings over it.
const ZonePlaceholder = "%ZONE%"

// DistributedAuth mirrors the operator's type of the same name.
type DistributedAuth struct {
	Enabled *bool `json:"enabled,omitempty"`

	Name string `json:"name,omitempty"`

	Spec vmv1beta1.VMAuthSpec `json:"spec,omitempty"`
}

// VMDistributedAuth mirrors the operator's alias of the same name.
type VMDistributedAuth = DistributedAuth

// VLDistributedAuth mirrors the operator's alias of the same name.
type VLDistributedAuth = DistributedAuth

// VMDistributedBackendType mirrors the operator's type of the same name.
type VMDistributedBackendType string

// The backend types of a VMDistributed, as the operator names them.
const (
	VMDistributedBackendTypeVMCluster VMDistributedBackendType = "VMCluster"
	VMDistributedBackendTypeVMSingle  VMDistributedBackendType = "VMSingle"
)

// VMDistributedTrafficMode mirrors the operator's type of the same name.
type VMDistributedTrafficMode string

// The traffic modes of a VMDistributed zone, as the operator names them.
const (
	VMDistributedTrafficModeReadWrite   VMDistributedTrafficMode = "read-write"
	VMDistributedTrafficModeReadOnly    VMDistributedTrafficMode = "read-only"
	VMDistributedTrafficModeWriteOnly   VMDistributedTrafficMode = "write-only"
	VMDistributedTrafficModeMaintenance VMDistributedTrafficMode = "maintenance"
)

// VMDistributedSpec mirrors the operator's type of the same name.
type VMDistributedSpec struct {
	BackendType VMDistributedBackendType `json:"backendType,omitempty"`

	VMAuth VMDistributedAuth `json:"vmauth,omitempty"`

	Zones []VMDistributedZone `json:"zones,omitempty"`

	ZoneCommon VMDistributedZoneCommon `json:"zoneCommon,omitempty"`

	License *vmv1beta1.License `json:"license,omitempty"`

	Paused bool `json:"paused,omitempty"`

	Retain bool `json:"retain,omitempty"`
}

// VMDistributedZoneCommon mirrors the operator's type of the same name.
type VMDistributedZoneCommon struct {
	VMCluster VMDistributedZoneCluster `json:"vmcluster,omitempty"`

	VMSingle *VMDistributedZoneSingle `json:"vmsingle,omitempty"`

	VMAgent VMDistributedZoneAgent `json:"vmagent,omitempty"`

	RemoteWrite VMDistributedZoneRemoteWriteSpec `json:"remoteWrite,omitempty"`

	ReadyTimeout *metav1.Duration `json:"readyTimeout,omitempty"`

	UpdatePause *metav1.Duration `json:"updatePause,omitempty"`
}

// VMDistributedZone mirrors the operator's type of the same name.
type VMDistributedZone struct {
	Name string `json:"name"`

	TrafficMode VMDistributedTrafficMode `json:"trafficMode,omitempty"`

	VMCluster VMDistributedZoneCluster `json:"vmcluster,omitempty"`

	VMSingle *VMDistributedZoneSingle `json:"vmsingle,omitempty"`

	VMAgent VMDistributedZoneAgent `json:"vmagent,omitempty"`

	RemoteWrite VMDistributedZoneRemoteWriteSpec `json:"remoteWrite,omitempty"`
}

// VMDistributedZoneCluster mirrors the operator's type of the same name.
type VMDistributedZoneCluster struct {
	Name string `json:"name,omitempty"`

	Spec vmv1beta1.VMClusterSpec `json:"spec"`
}

// VMDistributedZoneSingle mirrors the operator's type of the same name.
type VMDistributedZoneSingle struct {
	Name string `json:"name,omitempty"`

	Spec *vmv1beta1.VMSingleSpec `json:"spec,omitempty"`
}

// VMDistributedZoneAgent mirrors the operator's type of the same name.
type VMDistributedZoneAgent struct {
	Name string `json:"name,omitempty"`

	Spec VMDistributedZoneAgentSpec `json:"spec,omitempty"`
}

// VMDistributedZoneAgentSpec mirrors the operator's type of the same name.
type VMDistributedZoneAgentSpec struct {
	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	RemoteWriteSettings *vmv1beta1.VMAgentRemoteWriteSettings `json:"remoteWriteSettings,omitempty"`

	UpdateStrategy *appsv1.DeploymentStrategyType `json:"updateStrategy,omitempty"`

	RollingUpdate *appsv1.RollingUpdateDeployment `json:"rollingUpdate,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	StatefulMode bool `json:"statefulMode,omitempty"`

	StatefulStorage *vmv1beta1.StorageSpec `json:"statefulStorage,omitempty"`

	StatefulRollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"statefulRollingUpdateStrategy,omitempty"`

	StatefulRollingUpdateStrategyBehavior *vmv1beta1.StatefulSetUpdateStrategyBehavior `json:"statefulRollingUpdateStrategyBehavior,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	License *vmv1beta1.License `json:"license,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	HPA *vmv1beta1.EmbeddedHPA `json:"hpa,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline,omitempty"`
}

// VMDistributedZoneRemoteWriteSpec mirrors the operator's type of the same
// name: the remote write settings of every zone's agent, whose URL the operator
// sets itself.
type VMDistributedZoneRemoteWriteSpec struct {
	BasicAuth *vmv1beta1.BasicAuth `json:"basicAuth,omitempty"`

	BearerTokenSecret *corev1.SecretKeySelector `json:"bearerTokenSecret,omitempty"`

	OAuth2 *vmv1beta1.OAuth2 `json:"oauth2,omitempty"`

	TLSConfig *vmv1beta1.TLSConfig `json:"tlsConfig,omitempty"`

	SendTimeout *string `json:"sendTimeout,omitempty"`

	Headers []string `json:"headers,omitempty"`

	MaxDiskUsage *vmv1beta1.BytesString `json:"maxDiskUsage,omitempty"`

	ForceVMProto bool `json:"forceVMProto,omitempty"`

	ProxyURL *string `json:"proxyURL,omitempty"`

	AWS *vmv1beta1.AWS `json:"aws,omitempty"`
}

// VLDistributedBackendType mirrors the operator's type of the same name.
type VLDistributedBackendType string

// The backend types of a VLDistributed, as the operator names them.
const (
	VLDistributedBackendTypeVLCluster VLDistributedBackendType = "VLCluster"
	VLDistributedBackendTypeVLSingle  VLDistributedBackendType = "VLSingle"
)

// VLDistributedTrafficMode mirrors the operator's type of the same name.
type VLDistributedTrafficMode string

// The traffic modes of a VLDistributed zone, as the operator names them.
const (
	VLDistributedTrafficModeReadWrite   VLDistributedTrafficMode = "read-write"
	VLDistributedTrafficModeReadOnly    VLDistributedTrafficMode = "read-only"
	VLDistributedTrafficModeWriteOnly   VLDistributedTrafficMode = "write-only"
	VLDistributedTrafficModeMaintenance VLDistributedTrafficMode = "maintenance"
)

// VLDistributedSpec mirrors the operator's type of the same name.
type VLDistributedSpec struct {
	BackendType VLDistributedBackendType `json:"backendType,omitempty"`

	VMAuth VLDistributedAuth `json:"vmauth,omitempty"`

	Zones []VLDistributedZone `json:"zones,omitempty"`

	ZoneCommon VLDistributedZoneCommon `json:"zoneCommon,omitempty"`

	License *vmv1beta1.License `json:"license,omitempty"`

	Paused bool `json:"paused,omitempty"`

	Retain bool `json:"retain,omitempty"`
}

// VLDistributedZoneCommon mirrors the operator's type of the same name.
type VLDistributedZoneCommon struct {
	VLCluster VLDistributedZoneCluster `json:"vlcluster,omitempty"`

	VLSingle *VLDistributedZoneSingle `json:"vlsingle,omitempty"`

	VLAgent VLDistributedZoneAgent `json:"vlagent,omitempty"`

	RemoteWrite VLDistributedZoneRemoteWriteSpec `json:"remoteWrite,omitempty"`

	ReadyTimeout *metav1.Duration `json:"readyTimeout,omitempty"`

	UpdatePause *metav1.Duration `json:"updatePause,omitempty"`
}

// VLDistributedZone mirrors the operator's type of the same name.
type VLDistributedZone struct {
	Name string `json:"name"`

	TrafficMode VLDistributedTrafficMode `json:"trafficMode,omitempty"`

	VLCluster VLDistributedZoneCluster `json:"vlcluster,omitempty"`

	VLSingle *VLDistributedZoneSingle `json:"vlsingle,omitempty"`

	VLAgent VLDistributedZoneAgent `json:"vlagent,omitempty"`

	RemoteWrite VLDistributedZoneRemoteWriteSpec `json:"remoteWrite,omitempty"`
}

// VLDistributedZoneCluster mirrors the operator's type of the same name.
type VLDistributedZoneCluster struct {
	Name string `json:"name,omitempty"`

	Spec vmv1.VLClusterSpec `json:"spec"`
}

// VLDistributedZoneSingle mirrors the operator's type of the same name.
type VLDistributedZoneSingle struct {
	Name string `json:"name,omitempty"`

	Spec *vmv1.VLSingleSpec `json:"spec,omitempty"`
}

// VLDistributedZoneAgent mirrors the operator's type of the same name.
type VLDistributedZoneAgent struct {
	Name string `json:"name,omitempty"`

	Spec VLDistributedZoneAgentSpec `json:"spec,omitempty"`
}

// VLDistributedZoneAgentSpec mirrors the operator's type of the same name.
type VLDistributedZoneAgentSpec struct {
	PodMetadata *vmv1beta1.EmbeddedObjectMetadata `json:"podMetadata,omitempty"`

	ManagedMetadata *vmv1beta1.ManagedObjectsMetadata `json:"managedMetadata,omitempty"`

	LogLevel string `json:"logLevel,omitempty"`

	LogFormat string `json:"logFormat,omitempty"`

	RemoteWriteSettings *vmv1.VLAgentRemoteWriteSettings `json:"remoteWriteSettings,omitempty"`

	RollingUpdateStrategy appsv1.StatefulSetUpdateStrategyType `json:"rollingUpdateStrategy,omitempty"`

	PersistentVolumeClaimRetentionPolicy *appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy `json:"persistentVolumeClaimRetentionPolicy,omitempty"`

	ClaimTemplates []corev1.PersistentVolumeClaim `json:"claimTemplates,omitempty"`

	PodDisruptionBudget *vmv1beta1.EmbeddedPodDisruptionBudgetSpec `json:"podDisruptionBudget,omitempty"`

	Storage *vmv1beta1.StorageSpec `json:"storage,omitempty"`

	License *vmv1beta1.License `json:"license,omitempty"`

	ServiceAccountName string `json:"serviceAccountName,omitempty"`

	VPA *vmv1beta1.EmbeddedVPA `json:"vpa,omitempty"`

	vmv1beta1.CommonAppsParams `json:",inline,omitempty"`
}

// VLDistributedZoneRemoteWriteSpec mirrors the operator's type of the same
// name: the remote write settings of every zone's agent, whose URL the operator
// sets itself.
type VLDistributedZoneRemoteWriteSpec struct {
	BasicAuth *vmv1beta1.BasicAuth `json:"basicAuth,omitempty"`

	BearerTokenSecret *corev1.SecretKeySelector `json:"bearerTokenSecret,omitempty"`

	BearerTokenPath string `json:"bearerTokenPath,omitempty"`

	OAuth2 *vmv1.OAuth2 `json:"oauth2,omitempty"`

	TLSConfig *vmv1.TLSConfig `json:"tlsConfig,omitempty"`

	SendTimeout *string `json:"sendTimeout,omitempty"`

	Headers []string `json:"headers,omitempty"`

	MaxDiskUsage *vmv1beta1.BytesString `json:"maxDiskUsage,omitempty"`

	ProxyURL *string `json:"proxyURL,omitempty"`
}
