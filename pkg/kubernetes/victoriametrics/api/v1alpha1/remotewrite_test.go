package v1alpha1

import (
	"reflect"
	"strings"
	"testing"

	vmv1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1"
	vmv1beta1 "github.com/go-kure/kure/pkg/kubernetes/victoriametrics/api/v1beta1"
)

// remoteWriteGaps names each json field of zone that agent lacks or holds as
// another Go type. The operator turns a zone's remoteWrite into its agent's
// remote write by a JSON round trip (ToVMAgentRemoteWriteSpec,
// ToVLAgentRemoteWriteSpec), so a field the agent type lacks is dropped.
func remoteWriteGaps(zone, agent reflect.Type) []string {
	fields := func(t reflect.Type) map[string]reflect.Type {
		out := map[string]reflect.Type{}
		for i := range t.NumField() {
			f := t.Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			out[name] = f.Type
		}
		return out
	}
	have := fields(agent)
	var gaps []string
	for name, typ := range fields(zone) {
		if got, ok := have[name]; !ok || got != typ {
			gaps = append(gaps, name)
		}
	}
	return gaps
}

// TestZoneRemoteWriteMatchesAgent: the CRDs leave zones[].remoteWrite and
// zoneCommon.remoteWrite open, so TestTypesMatchCRD reads nothing below them.
// Each field of the zone types is held instead to the agent's remote write
// type, which TestTypesMatchCRD of its own package holds to its CRD.
func TestZoneRemoteWriteMatchesAgent(t *testing.T) {
	for name, pair := range map[string][2]reflect.Type{
		"VMDistributed": {reflect.TypeFor[VMDistributedZoneRemoteWriteSpec](), reflect.TypeFor[vmv1beta1.VMAgentRemoteWriteSpec]()},
		"VLDistributed": {reflect.TypeFor[VLDistributedZoneRemoteWriteSpec](), reflect.TypeFor[vmv1.VLAgentRemoteWriteSpec]()},
	} {
		if gaps := remoteWriteGaps(pair[0], pair[1]); len(gaps) > 0 {
			t.Errorf("%s: fields of %s not in %s as the same type: %v", name, pair[0], pair[1], gaps)
		}
	}
	// The control: the comparison sees a difference where there is one.
	if gaps := remoteWriteGaps(reflect.TypeFor[VMDistributedZoneRemoteWriteSpec](), reflect.TypeFor[vmv1.VLAgentRemoteWriteSpec]()); len(gaps) == 0 {
		t.Error("the comparison found no difference between the VictoriaMetrics zone type and the VictoriaLogs agent type")
	}
}
