package v1beta1

import (
	"os"
	"reflect"
	"regexp"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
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
	src, err := os.ReadFile("deepcopy.go")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, v := range copiedTypes {
		listed[reflect.TypeOf(v).Elem().Name()] = true
	}
	for _, m := range regexp.MustCompile(`(?m)^func \(in \*?(\w+)\) DeepCopy\(`).FindAllStringSubmatch(string(src), -1) {
		if !listed[m[1]] {
			t.Errorf("%s has a DeepCopy and is not in copiedTypes", m[1])
		}
		delete(listed, m[1])
	}
	for name := range listed {
		t.Errorf("%s is in copiedTypes and has no DeepCopy", name)
	}
}

// TestDeepCopyEveryType: with every field set, each copy equals its source and
// shares no pointer, slice or map with it; a nil copies to nil. A field the
// copy forgot or aliased fails here.
func TestDeepCopyEveryType(t *testing.T) {
	for _, v := range copiedTypes {
		src := reflect.ValueOf(v)
		elem := src.Elem().Type()
		t.Run(elem.Name(), func(t *testing.T) {
			fillValue(src.Elem(), 0)
			out := src.MethodByName("DeepCopy").Call(nil)[0]
			got := reflect.Indirect(out)
			if !reflect.DeepEqual(got.Interface(), src.Elem().Interface()) {
				t.Fatalf("copy differs from its source:\n got %+v\nwant %+v", got.Interface(), src.Elem().Interface())
			}
			if out.Kind() == reflect.Pointer && out.Pointer() == src.Pointer() {
				t.Fatal("the copy is its source")
			}
			for _, path := range sharedMemory(src.Elem(), got, elem.Name()) {
				t.Errorf("the copy shares %s with its source", path)
			}
			zero := reflect.Zero(reflect.PointerTo(elem))
			if elem.Kind() == reflect.Slice {
				zero = reflect.Zero(elem)
			}
			if nilCopy := zero.MethodByName("DeepCopy").Call(nil)[0]; !nilCopy.IsNil() {
				t.Errorf("a nil copies to %v", nilCopy)
			}
		})
	}
}

// fillValue sets every settable field under v to a non-zero value.
func fillValue(v reflect.Value, depth int) {
	switch v.Type() {
	case reflect.TypeFor[resource.Quantity]():
		v.Set(reflect.ValueOf(resource.MustParse("1Gi")))
		return
	case reflect.TypeFor[metav1.Time]():
		v.Set(reflect.ValueOf(metav1.NewTime(time.Unix(1, 0))))
		return
	case reflect.TypeFor[intstr.IntOrString]():
		v.Set(reflect.ValueOf(intstr.FromString("1")))
		return
	}
	if depth > 12 {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fillValue(v.Elem(), depth+1)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Field(i).CanSet() {
				fillValue(v.Field(i), depth+1)
			}
		}
	case reflect.Slice:
		s := reflect.MakeSlice(v.Type(), 1, 1)
		fillValue(s.Index(0), depth+1)
		v.Set(s)
	case reflect.Map:
		key := reflect.New(v.Type().Key()).Elem()
		fillValue(key, depth+1)
		val := reflect.New(v.Type().Elem()).Elem()
		fillValue(val, depth+1)
		m := reflect.MakeMap(v.Type())
		m.SetMapIndex(key, val)
		v.Set(m)
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1)
	default:
		// Interfaces and funcs stay unset: the types hold none to copy.
	}
}

// sharedMemory names the paths at which a and b point at the same memory,
// over exported fields only: unexported ones belong to their type's own copy.
func sharedMemory(a, b reflect.Value, path string) []string {
	var out []string
	switch a.Kind() {
	case reflect.Pointer:
		if a.IsNil() {
			return nil
		}
		if a.Pointer() == b.Pointer() {
			return []string{path}
		}
		return sharedMemory(a.Elem(), b.Elem(), path)
	case reflect.Slice:
		if a.Len() > 0 && a.Pointer() == b.Pointer() {
			return []string{path}
		}
		for i := range a.Len() {
			out = append(out, sharedMemory(a.Index(i), b.Index(i), path+"[]")...)
		}
	case reflect.Map:
		if !a.IsNil() && a.Pointer() == b.Pointer() {
			return []string{path}
		}
		for _, k := range a.MapKeys() {
			out = append(out, sharedMemory(a.MapIndex(k), b.MapIndex(k), path+"{}")...)
		}
	case reflect.Struct:
		for i := range a.NumField() {
			if a.Type().Field(i).IsExported() {
				out = append(out, sharedMemory(a.Field(i), b.Field(i), path+"."+a.Type().Field(i).Name)...)
			}
		}
	default:
		// Scalars are copied by value.
	}
	return out
}
