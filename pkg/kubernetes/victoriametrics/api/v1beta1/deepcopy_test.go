package v1beta1

import (
	"reflect"
	"testing"

	"k8s.io/utils/ptr"
)

// A deep copy is structural: it keeps what the spec holds, field for field, and
// runs none of the types' decoders, which normalise what they read. A spec built
// in Go, not decoded, is where a copy through JSON would change values.

// TestDeepCopyKeepsAGoBuiltRelabelRule: RelabelConfig's decoder fills the
// underscore aliases; a copy must not, or editing the copy's targetLabel would
// leave a second, stale destination under target_label.
func TestDeepCopyKeepsAGoBuiltRelabelRule(t *testing.T) {
	agent := &VMAgent{Spec: VMAgentSpec{CommonRelabelParams: CommonRelabelParams{
		InlineRelabelConfig: []*RelabelConfig{{TargetLabel: "team", SourceLabels: []string{"job"}}},
	}}}
	copied, _ := agent.DeepCopyObject().(*VMAgent)
	if copied == nil {
		t.Fatal("object copy = nil, want a VMAgent")
	}
	if !reflect.DeepEqual(copied, agent) {
		t.Fatalf("object copy = %+v, want %+v", copied.Spec.InlineRelabelConfig[0], agent.Spec.InlineRelabelConfig[0])
	}
	spec := agent.Spec.DeepCopySpec()
	if rule := spec.InlineRelabelConfig[0]; rule.UnderScoreTargetLabel != "" || rule.UnderScoreSourceLabels != nil {
		t.Errorf("the spec copy gained aliases: target_label %q, source_labels %q", rule.UnderScoreTargetLabel, rule.UnderScoreSourceLabels)
	}
	spec.InlineRelabelConfig[0].TargetLabel = "zone"
	if agent.Spec.InlineRelabelConfig[0].TargetLabel != "team" {
		t.Error("the copy shares its relabel rules with the spec")
	}
}

// TestDeepCopyKeepsASetEmptyBytesString: a set pointer to "" stays set.
func TestDeepCopyKeepsASetEmptyBytesString(t *testing.T) {
	spec := &VMAgentSpec{RemoteWriteSettings: &VMAgentRemoteWriteSettings{MaxDiskUsagePerURL: ptr.To(BytesString(""))}}
	copied := spec.DeepCopySpec()
	got := copied.RemoteWriteSettings.MaxDiskUsagePerURL
	if got == nil || *got != "" {
		t.Fatalf("maxDiskUsagePerURL = %v, want a set empty value", got)
	}
	if got == spec.RemoteWriteSettings.MaxDiskUsagePerURL {
		t.Error("the copy shares its pointer with the spec")
	}
}

// TestDeepCopyKeepsEmptySlicesAndMaps: an empty slice or map stays empty, not
// absent, as the operator's generated copy keeps it.
func TestDeepCopyKeepsEmptySlicesAndMaps(t *testing.T) {
	spec := &VMAgentSpec{RemoteWrite: []VMAgentRemoteWriteSpec{}}
	spec.ExtraArgs = map[string]string{}
	copied := spec.DeepCopySpec()
	if copied.RemoteWrite == nil || copied.ExtraArgs == nil {
		t.Errorf("remoteWrite = %#v, extraArgs = %#v; want both empty and set", copied.RemoteWrite, copied.ExtraArgs)
	}
}
