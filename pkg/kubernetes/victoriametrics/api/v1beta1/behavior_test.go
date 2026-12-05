package v1beta1

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
)

func emptySelector() *metav1.LabelSelector { return &metav1.LabelSelector{} }

// These tests hold the behaviour the copy carries beyond its fields: the JSON
// methods that change how a value reads, the operator's predicates on a spec,
// and the deep copies of all three objects.

func TestBytesStringUnmarshal(t *testing.T) {
	for name, tc := range map[string]struct {
		in      string
		want    BytesString
		wantErr string
	}{
		"a null reads as absent":     {in: `null`, want: ""},
		"a sized string":             {in: `"512MiB"`, want: "512MiB"},
		"a bare number string":       {in: `"1024"`, want: "1024"},
		"an integer":                 {in: `2048`, want: "2048"},
		"a string the pattern fails": {in: `"512 MiB"`, wantErr: "must match pattern"},
		"a malformed string":         {in: `"512`, wantErr: "cannot parse string value"},
		"a float":                    {in: `1.5`, wantErr: "cannot parse BytesString as integer or string"},
	} {
		t.Run(name, func(t *testing.T) {
			var got BytesString
			err := got.UnmarshalJSON([]byte(tc.in))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	var empty BytesString
	if err := empty.UnmarshalJSON(nil); err != nil || empty != "" {
		t.Errorf("empty input: %q, %v; want absent and no error", empty, err)
	}
}

func TestBytesStringMarshal(t *testing.T) {
	for in, want := range map[BytesString]string{
		"":       "null",
		"1024":   "1024",
		"512MiB": `"512MiB"`,
	} {
		got, err := in.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("MarshalJSON(%q) = %s, want %s", in, got, want)
		}
	}
	if got, err := (*BytesString)(nil).MarshalJSON(); err != nil || string(got) != "null" {
		t.Errorf("a nil marshals to %s, %v; want null", got, err)
	}
}

// TestBytesStringEmptyInAStruct: a non-nil *BytesString pointing at "" must not
// break the encoding of the object around it. The operator's method returns no
// bytes there, which encoding/json refuses; the copy writes null, which its own
// UnmarshalJSON reads back as absent.
func TestBytesStringEmptyInAStruct(t *testing.T) {
	in := VMAgentRemoteWriteSettings{MaxDiskUsagePerURL: ptr.To(BytesString(""))}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(raw) != `{"maxDiskUsagePerURL":null}` {
		t.Errorf("marshal = %s, want {\"maxDiskUsagePerURL\":null}", raw)
	}
	var back VMAgentRemoteWriteSettings
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.MaxDiskUsagePerURL != nil && *back.MaxDiskUsagePerURL != "" {
		t.Errorf("round trip = %q, want absent", *back.MaxDiskUsagePerURL)
	}
	again, err := json.Marshal(back)
	if err != nil {
		t.Fatalf("marshal again: %v", err)
	}
	if string(again) != "{}" {
		t.Errorf("marshal after the round trip = %s, want {}", again)
	}
}

func TestStringOrArray(t *testing.T) {
	for name, tc := range map[string]struct {
		in      string
		want    StringOrArray
		wantErr bool
	}{
		"a null reads as absent": {in: `null`, want: nil},
		"a string":               {in: `"up"`, want: StringOrArray{"up"}},
		"an array":               {in: `["a","b"]`, want: StringOrArray{"a", "b"}},
		"an array with a number": {in: `["a",1]`, wantErr: true},
		"a number":               {in: `7`, wantErr: true},
		"malformed":              {in: `[`, wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			var got StringOrArray
			err := got.UnmarshalJSON([]byte(tc.in))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got %q and no error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	for _, tc := range []struct {
		in   StringOrArray
		want string
	}{
		{StringOrArray{}, `""`},
		{StringOrArray{"up"}, `"up"`},
		{StringOrArray{"a", "b"}, `["a","b"]`},
	} {
		got, err := tc.in.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("MarshalJSON(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
	if got, err := (*StringOrArray)(nil).MarshalJSON(); err != nil || got != nil {
		t.Errorf("a nil marshals to %s, %v; want nothing", got, err)
	}
}

func TestRelabelConfigUnmarshal(t *testing.T) {
	var rc RelabelConfig
	if err := json.Unmarshal([]byte(`{"source_labels":["job"],"target_label":"team","regex":"a.*","action":"replace"}`), &rc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rc.SourceLabels, []string{"job"}) || rc.TargetLabel != "team" {
		t.Errorf("the underscore keys do not fill the camel-case fields: %+v", rc)
	}
	if !reflect.DeepEqual(rc.Regex, StringOrArray{"a.*"}) {
		t.Errorf("regex = %q, want [a.*]", rc.Regex)
	}

	rc = RelabelConfig{}
	if err := json.Unmarshal([]byte(`{"sourceLabels":["ns"],"targetLabel":"zone"}`), &rc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rc.UnderScoreSourceLabels, []string{"ns"}) || rc.UnderScoreTargetLabel != "zone" {
		t.Errorf("the camel-case keys do not fill the underscore fields: %+v", rc)
	}

	// The copy refuses a misspelt key where the operator's method drops it.
	err := json.Unmarshal([]byte(`{"sourceLabel":["ns"]}`), &RelabelConfig{})
	if err == nil || !strings.Contains(err.Error(), "cannot parse relabelConfig") {
		t.Errorf("an unknown key: error = %v, want a refusal", err)
	}
}

func TestTLSConfigUnmarshal(t *testing.T) {
	var c TLSConfig
	if err := json.Unmarshal([]byte(`{"serverName":"vm.example","insecureSkipVerify":true}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.ServerName != "vm.example" || !c.InsecureSkipVerify {
		t.Errorf("decoded %+v", c)
	}
	if err := json.Unmarshal([]byte(`{"server_name":"vm.example"}`), &TLSConfig{}); err == nil {
		t.Error("an unknown key decoded with no error")
	}
}

func TestLicenseAndEnterpriseTag(t *testing.T) {
	for name, tc := range map[string]struct {
		l    *License
		want bool
	}{
		"nil":          {nil, false},
		"empty":        {&License{}, false},
		"EULA":         {&License{AcceptEULA: true}, true},
		"a key":        {&License{Key: ptr.To("k")}, true},
		"a key ref":    {&License{KeyRef: &corev1.SecretKeySelector{Key: "k"}}, true},
		"offline only": {&License{ForceOffline: ptr.To(true)}, false},
	} {
		if got := tc.l.IsProvided(); got != tc.want {
			t.Errorf("%s: IsProvided() = %v, want %v", name, got, tc.want)
		}
	}
	for in, want := range map[string]string{
		"v1.131.0":         "v1.131.0-enterprise",
		"v1.131.0-cluster": "v1.131.0-enterprise-cluster",
		"v1.131.0-rc1":     "v1.131.0-rc1",
		"1.131.0":          "1.131.0",
		"v1.131":           "v1.131",
		"v1.131.0@sha256":  "v1.131.0@sha256",
		"latest":           "latest",
	} {
		if got := EnterpriseTag(in); got != want {
			t.Errorf("EnterpriseTag(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVMSinglePredicates(t *testing.T) {
	for name, tc := range map[string]struct {
		spec        VMSingleSpec
		reloader    bool
		clusterRBAC bool
	}{
		"defaults: ingest-only":       {VMSingleSpec{}, false, false},
		"not ingest-only":             {VMSingleSpec{CommonScrapeParams: CommonScrapeParams{IngestOnlyMode: ptr.To(false)}}, true, true},
		"not ingest-only, own SA":     {VMSingleSpec{ServiceAccountName: "sa", CommonScrapeParams: CommonScrapeParams{IngestOnlyMode: ptr.To(false)}}, true, false},
		"an inline relabel rule":      {VMSingleSpec{CommonRelabelParams: CommonRelabelParams{InlineRelabelConfig: []*RelabelConfig{{Action: "drop"}}}}, true, false},
		"a relabel config map":        {VMSingleSpec{CommonRelabelParams: CommonRelabelParams{RelabelConfig: &corev1.ConfigMapKeySelector{Key: "k"}}}, true, false},
		"a stream-aggregation rule":   {VMSingleSpec{StreamAggrConfig: &StreamAggrConfig{Rules: []StreamAggrRule{{Interval: "1m"}}}}, true, false},
		"a stream-aggregation map":    {VMSingleSpec{StreamAggrConfig: &StreamAggrConfig{RuleConfigMap: &corev1.ConfigMapKeySelector{Key: "k"}}}, true, false},
		"an empty stream aggregation": {VMSingleSpec{StreamAggrConfig: &StreamAggrConfig{}}, false, false},
	} {
		if got := tc.spec.HasConfigReloader(); got != tc.reloader {
			t.Errorf("%s: HasConfigReloader() = %v, want %v", name, got, tc.reloader)
		}
		if got := tc.spec.CreatesClusterRBAC(); got != tc.clusterRBAC {
			t.Errorf("%s: CreatesClusterRBAC() = %v, want %v", name, got, tc.clusterRBAC)
		}
	}
}

func TestVMAgentPredicates(t *testing.T) {
	ingestOnly := CommonScrapeParams{IngestOnlyMode: ptr.To(true)}
	secret := corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "s"}, Key: "k"}
	for name, tc := range map[string]struct {
		spec        VMAgentSpec
		secrets     bool
		reloader    bool
		clusterRBAC bool
	}{
		"defaults: not ingest-only": {VMAgentSpec{}, false, true, true},
		"ingest-only, plain":        {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{{URL: "http://vm"}}}, false, false, false},
		"not ingest-only, own SA":   {VMAgentSpec{ServiceAccountName: "sa"}, false, true, false},
		"ingest-only, basic auth": {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{
			{URL: "http://vm", BasicAuth: &BasicAuth{Password: secret}}}}, true, true, true},
		"ingest-only, bearer token": {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{
			{URL: "http://vm", BearerTokenSecret: &secret}}}, true, true, true},
		"ingest-only, oauth2 secret": {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{
			{URL: "http://vm", OAuth2: &OAuth2{ClientSecret: &secret}}}}, true, true, true},
		"ingest-only, tls key": {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{
			{URL: "http://vm", TLSConfig: &TLSConfig{KeySecret: &secret}}}}, true, true, true},
		"ingest-only, tls with no secret": {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{
			{URL: "http://vm", TLSConfig: &TLSConfig{ServerName: "vm"}}}}, false, false, false},
		"ingest-only, a url relabel map": {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{
			{URL: "http://vm", UrlRelabelConfig: &corev1.ConfigMapKeySelector{Key: "k"}}}}, false, true, false},
		"ingest-only, an inline url relabel": {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{
			{URL: "http://vm", InlineUrlRelabelConfig: []*RelabelConfig{{Action: "drop"}}}}}, false, true, false},
		"ingest-only, a remote-write aggregation": {VMAgentSpec{CommonScrapeParams: ingestOnly, RemoteWrite: []VMAgentRemoteWriteSpec{
			{URL: "http://vm", StreamAggrConfig: &StreamAggrConfig{Rules: []StreamAggrRule{{Interval: "1m"}}}}}}, false, true, false},
		"ingest-only, an agent relabel rule": {VMAgentSpec{CommonScrapeParams: ingestOnly,
			CommonRelabelParams: CommonRelabelParams{InlineRelabelConfig: []*RelabelConfig{{Action: "drop"}}}}, false, true, false},
	} {
		if got := tc.spec.HasRemoteWriteSecrets(); got != tc.secrets {
			t.Errorf("%s: HasRemoteWriteSecrets() = %v, want %v", name, got, tc.secrets)
		}
		if got := tc.spec.HasConfigReloader(); got != tc.reloader {
			t.Errorf("%s: HasConfigReloader() = %v, want %v", name, got, tc.reloader)
		}
		if got := tc.spec.CreatesClusterRBAC(); got != tc.clusterRBAC {
			t.Errorf("%s: CreatesClusterRBAC() = %v, want %v", name, got, tc.clusterRBAC)
		}
	}
}

func TestVMAlertHasConfigReloader(t *testing.T) {
	for name, tc := range map[string]struct {
		spec VMAlertSpec
		want bool
	}{
		"unmanaged":             {VMAlertSpec{}, false},
		"select all by default": {VMAlertSpec{SelectAllByDefault: true}, true},
	} {
		if got := tc.spec.HasConfigReloader(); got != tc.want {
			t.Errorf("%s: HasConfigReloader() = %v, want %v", name, got, tc.want)
		}
	}
	if !(&VMAlertSpec{RuleSelector: emptySelector()}).HasConfigReloader() {
		t.Error("a rule selector: HasConfigReloader() = false, want true")
	}
	if !(&VMAlertSpec{RuleNamespaceSelector: emptySelector()}).HasConfigReloader() {
		t.Error("a rule namespace selector: HasConfigReloader() = false, want true")
	}
}

func TestVMAlertmanagerHasConfigReloader(t *testing.T) {
	for name, spec := range map[string]VMAlertmanagerSpec{
		"empty":                 {},
		"a config secret":       {ConfigSecret: "own-config"},
		"a raw config":          {ConfigRawYaml: "route: {}"},
		"select all by default": {SelectAllByDefault: true},
	} {
		if !spec.HasConfigReloader() {
			t.Errorf("%s: HasConfigReloader() = false, want true", name)
		}
	}
}

func TestVMAuthHasConfigReloader(t *testing.T) {
	secretRef := &corev1.SecretKeySelector{Key: "config.yaml"}
	for name, tc := range map[string]struct {
		spec VMAuthSpec
		want bool
	}{
		"the operator writes the config": {VMAuthSpec{}, true},
		"secretRef":                      {VMAuthSpec{ExternalConfig: ExternalConfig{SecretRef: secretRef}}, false},
		"localPath":                      {VMAuthSpec{ExternalConfig: ExternalConfig{LocalPath: "/etc/auth.yaml"}}, false},
		// The operator turns configSecret into secretRef before it builds the pod.
		"configSecret": {VMAuthSpec{ConfigSecret: "own-config"}, false},
	} {
		if got := tc.spec.HasConfigReloader(); got != tc.want {
			t.Errorf("%s: HasConfigReloader() = %v, want %v", name, got, tc.want)
		}
	}
}

// TestHTTPConfigUnmarshal: the operator's decoder of a receiver's HTTP config
// refuses an unknown key, reads a null as nothing and keeps a decoded value
// through an encoding.
func TestHTTPConfigUnmarshal(t *testing.T) {
	var c HTTPConfig
	if err := json.Unmarshal([]byte(`{"proxyURL":"http://proxy","bearer_token_file":"/token"}`), &c); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(&c)
	if err != nil {
		t.Fatal(err)
	}
	var again HTTPConfig
	if err := json.Unmarshal(encoded, &again); err != nil {
		t.Fatalf("decode %s: %v", encoded, err)
	}
	if !reflect.DeepEqual(again, c) {
		t.Errorf("after an encoding: %+v, want %+v", again, c)
	}
	var none HTTPConfig
	if err := json.Unmarshal([]byte(`null`), &none); err != nil || !reflect.DeepEqual(none, HTTPConfig{}) {
		t.Errorf("null decoded to %+v, %v; want the zero value", none, err)
	}
	for _, bad := range []string{`{"proxyUrl2":"x"}`, `[]`, `"x"`} {
		if err := json.Unmarshal([]byte(bad), &HTTPConfig{}); err == nil {
			t.Errorf("%s decoded with no error", bad)
		}
	}
}

// TestDeepCopyAgentAndAlert:the same copy guarantee as TestDeepCopy, for the
// other two objects.
func TestDeepCopyAgentAndAlert(t *testing.T) {
	agent := &VMAgent{Spec: VMAgentSpec{RemoteWrite: []VMAgentRemoteWriteSpec{{URL: "http://vm"}}}}
	agent.Name = "agent"
	gotAgent, _ := agent.DeepCopyObject().(*VMAgent)
	if gotAgent == nil || !reflect.DeepEqual(gotAgent, agent) {
		t.Fatalf("agent copy = %+v, want %+v", gotAgent, agent)
	}
	gotAgent.Spec.RemoteWrite[0].URL = "changed"
	if agent.Spec.RemoteWrite[0].URL != "http://vm" {
		t.Error("the agent copy shares its remote writes")
	}
	if specCopy := agent.Spec.DeepCopySpec(); !reflect.DeepEqual(specCopy, &agent.Spec) {
		t.Errorf("agent spec copy = %+v", specCopy)
	}

	alert := &VMAlert{Spec: VMAlertSpec{Datasource: VMAlertDatasourceSpec{URL: "http://vm"}, RulePath: []string{"/rules"}}}
	alert.Name = "alert"
	gotAlert, _ := alert.DeepCopyObject().(*VMAlert)
	if gotAlert == nil || !reflect.DeepEqual(gotAlert, alert) {
		t.Fatalf("alert copy = %+v, want %+v", gotAlert, alert)
	}
	gotAlert.Spec.RulePath[0] = "changed"
	if alert.Spec.RulePath[0] != "/rules" {
		t.Error("the alert copy shares its rule paths")
	}
	if specCopy := alert.Spec.DeepCopySpec(); !reflect.DeepEqual(specCopy, &alert.Spec) {
		t.Errorf("alert spec copy = %+v", specCopy)
	}

	if (*VMAgent)(nil).DeepCopyObject() != nil || (*VMAgentSpec)(nil).DeepCopySpec() != nil ||
		(*VMAlert)(nil).DeepCopyObject() != nil || (*VMAlertSpec)(nil).DeepCopySpec() != nil {
		t.Error("a nil copies to nil")
	}
}
