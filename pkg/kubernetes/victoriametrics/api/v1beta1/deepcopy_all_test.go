package v1beta1

import (
	"testing"

	"github.com/go-kure/kure/internal/typecopytest"
)

// copiedTypes lists every type deepcopy.go gives a DeepCopy.
var copiedTypes = []any{
	&APIServerConfig{}, &AWS{}, &AdditionalServiceSpec{}, &ArbitraryFSAccessThroughSMsConfig{}, &AttachMetadata{},
	&Authorization{}, &BasicAuth{},
	&BearerAuth{}, &CommonAppsParams{}, &CommonConfigReloaderParams{}, &CommonRelabelParams{},
	&CommonScrapeParams{}, &CommonScrapeSecurityEnforcements{}, &ContainerSecurityContext{}, &DiscoverySelector{},
	&DownsamplingConfig{}, &DownsamplingPeriod{}, &DownsamplingRule{}, &EmbeddedHPA{}, &EmbeddedNetworkPolicy{},
	&EmbeddedObjectMetadata{}, &EmbeddedPersistentVolumeClaim{}, &EmbeddedPodDisruptionBudgetSpec{}, &Endpoint{},
	&EndpointAuth{}, &EndpointRelabelings{}, &EndpointScrapeParams{}, &HTTPAuth{}, &Image{}, &InsertPorts{},
	&License{}, &ManagedObjectsMetadata{}, &NamespaceSelector{}, &OAuth2{}, &ProxyClientConfig{},
	&RelabelConfig{}, &RetentionFilter{}, &RetentionFiltersConfig{}, &ScrapeClass{}, &SecretOrConfigMap{},
	&SecurityContext{}, &StatefulSetUpdateStrategyBehavior{}, &StorageSpec{}, &StreamAggrConfig{},
	&StreamAggrRule{}, &StringOrArray{}, &TLSConfig{}, &VMAgent{}, &VMAgentRemoteWriteSettings{},
	&VMAgentRemoteWriteSpec{}, &VMAgentSpec{}, &VMAlert{}, &VMAlertDatasourceSpec{}, &VMAlertNotifierSpec{},
	&VMAlertRemoteReadSpec{}, &VMAlertRemoteWriteSpec{}, &VMAlertSpec{}, &VMBackup{}, &VMRestore{},
	&VMRestoreOnStartConfig{}, &VMScrapeParams{}, &VMServiceScrapeSpec{}, &VMSingle{}, &VMSingleSpec{},

	// What the VMAlertmanager, VMAlertmanagerConfig, VMAuth and VMCluster kinds add.
	&CRDRef{}, &Certs{}, &ConfigMapKeyReference{}, &DiscordConfig{}, &EmailConfig{}, &EmbeddedHTTPRoute{},
	&EmbeddedIngress{}, &ExternalConfig{}, &HTTPConfig{}, &HTTPHeaderConfig{}, &ImageConfig{}, &IncidentioConfig{},
	&InhibitRule{}, &JiraConfig{}, &LinkConfig{}, &MSTeamsConfig{}, &MSTeamsV2Config{}, &MattermostAttachment{},
	&MattermostConfig{}, &MattermostField{}, &MattermostPriority{}, &MattermostProps{}, &NamespacedName{},
	&OpsGenieConfig{}, &OpsGenieConfigResponder{}, &PagerDutyConfig{}, &ProxyConfig{}, &PushoverConfig{}, &QueryArg{},
	&Receiver{}, &RocketchatAttachmentAction{}, &RocketchatAttachmentField{}, &RocketchatConfig{}, &Route{},
	&SNSConfig{}, &Sigv4Config{}, &SlackAction{}, &SlackConfig{}, &SlackConfirmationField{}, &SlackField{},
	&StaticRef{}, &TLSClientConfig{}, &TLSServerConfig{}, &TargetRef{}, &TargetRefBasicAuth{}, &TelegramConfig{},
	&TimeInterval{}, &TimeIntervals{}, &TimeRange{}, &URLMapCommon{}, &UnauthorizedAccessConfigURLMap{},
	&VMAlertmanager{}, &VMAlertmanagerConfig{}, &VMAlertmanagerConfigSpec{}, &VMAlertmanagerEventRecorder{},
	&VMAlertmanagerEventRecorderFileOutput{}, &VMAlertmanagerEventRecorderKafkaOutput{},
	&VMAlertmanagerEventRecorderWebhookOutput{}, &VMAlertmanagerGossipConfig{}, &VMAlertmanagerHTTPConfig{},
	&VMAlertmanagerSpec{}, &VMAlertmanagerTracingConfig{}, &VMAlertmanagerWebConfig{}, &VMAuth{},
	&VMAuthLoadBalancer{}, &VMAuthLoadBalancerSpec{}, &VMAuthSpec{}, &VMAuthUnauthorizedUserAccessSpec{},
	&VMCluster{}, &VMClusterDiscovery{}, &VMClusterSpec{}, &VMInsert{}, &VMSelect{}, &VMStorage{}, &VMStorageNode{},
	&VMUserAccessLog{}, &VMUserAccessLogFilters{}, &VMUserConfigOptions{}, &VMUserIPFilters{}, &VictorOpsConfig{},
	&WebexConfig{}, &WebhookConfig{}, &WechatConfig{},
}

// TestDeepCopyListIsComplete: a type deepcopy.go copies that the list above
// does not name would go untested.
func TestDeepCopyListIsComplete(t *testing.T) {
	typecopytest.CheckDeepCopyListIsComplete(t, copiedTypes)
}

// TestDeepCopyEveryType: with every field set, each copy equals its source and
// shares no memory with it.
func TestDeepCopyEveryType(t *testing.T) { typecopytest.CheckDeepCopyEveryType(t, copiedTypes) }
