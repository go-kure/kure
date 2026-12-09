package kinds

import (
	"sort"
	"strings"
	"testing"

	"github.com/go-kure/kure/pkg/kubernetes/internal/markers"
	"github.com/go-kure/kure/pkg/kubernetes/internal/upstream"
)

// The shape of the registered surface, pinned as numbers so a change to it is
// deliberate rather than incidental. They are asserted against the derivation
// and against the frozen fixture, which is what the hand-seeded scope table
// used to answer for.
//
// A kind registered at two versions counts twice: the metallb.io BGPPeer is 2
// of the 174 (v1beta1 and v1beta2), and so are notification.toolkit.fluxcd.io
// Alert and Provider (v1 and v1beta3).
const (
	wantKinds      = 174
	wantCluster    = 42
	wantNamespaced = 132
)

func TestBaselineCounts(t *testing.T) {
	all, err := Registered()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != wantKinds {
		t.Errorf("registered kinds = %d, want %d (a scheme change must move this number deliberately)", len(all), wantKinds)
	}
	cluster := 0
	for _, k := range all {
		if !k.Namespaced {
			cluster++
		}
	}
	if cluster != wantCluster {
		t.Errorf("cluster-scoped kinds = %d, want %d", cluster, wantCluster)
	}
	if len(all)-cluster != wantNamespaced {
		t.Errorf("namespaced kinds = %d, want %d", len(all)-cluster, wantNamespaced)
	}
	if len(frozenClusterScoped) != wantCluster {
		t.Errorf("the frozen fixture holds %d kinds, want %d", len(frozenClusterScoped), wantCluster)
	}
}

// Registered fills each Kind's scope from the resolution. A dropped or mis-keyed
// fill-in step would leave the zero value, Namespaced=false, for every kind —
// and the zero value is the right answer for 42 of the 142, so it neither
// crashes nor looks obviously wrong.
func TestRegisteredScopesComeFromTheResolution(t *testing.T) {
	all, types := loadRegistered(t)
	resolved, err := ResolveScopes(all, types)
	if err != nil {
		t.Fatal(err)
	}
	// One resolution per kind, in the order given, so the two are paired by
	// position. A map keyed by group/kind would give both versions of a kind
	// registered twice the resolution of whichever came last.
	if len(resolved) != len(all) {
		t.Fatalf("%d scopes resolved for %d kinds", len(resolved), len(all))
	}
	namespaced, cluster := 0, 0
	for i, k := range all {
		d := resolved[i]
		if d.Key != k.Key() {
			t.Fatalf("resolution %d is for %s, the kind at that position is %s", i, d.Key, k.GVK)
		}
		if want := d.Scope != markers.ScopeCluster; k.Namespaced != want {
			t.Errorf("%s: Registered says namespaced=%v, the resolution says %v", k.GVK, k.Namespaced, want)
		}
		if k.Namespaced {
			namespaced++
		} else {
			cluster++
		}
	}
	// Both counts non-zero: agreement between two all-false answers would be
	// agreement about nothing.
	if namespaced == 0 || cluster == 0 {
		t.Errorf("%d namespaced / %d cluster-scoped; both must be non-zero for the agreement above to mean anything", namespaced, cluster)
	}
}

// DeriveScopes reads the markers and nothing else. For every kind a marker does
// answer for, that answer must match the frozen fixture: this is the check that
// fails if the marker parsing or the go/ast comment reattachment regresses.
// Kinds answered by the built-in table or by a shipped CRD are separated out
// rather than folded in, so the second cannot be hidden behind the first.
func TestDerivedScopesAgreeWithTheFrozenFixture(t *testing.T) {
	all, types := loadRegistered(t)
	derived, err := DeriveScopes(all, types)
	if err != nil {
		t.Fatal(err)
	}
	if len(derived) != len(all) {
		t.Fatalf("derived %d scopes for %d kinds", len(derived), len(all))
	}
	resolved, err := ResolveScopes(all, types)
	if err != nil {
		t.Fatal(err)
	}
	// Both are one entry per kind in the order given. They are paired by
	// position: the source belongs to one version's type, and a kind registered
	// at two versions has two entries under one group/kind key.
	if len(resolved) != len(all) {
		t.Fatalf("resolved %d scopes for %d kinds", len(resolved), len(all))
	}

	fromMarker, clusterFromMarker := 0, 0
	var elsewhere []string
	for i, d := range derived {
		k := all[i]
		if d.Key != k.Key() || resolved[i].Key != k.Key() {
			t.Fatalf("entry %d: derived %s, resolved %s, the kind at that position is %s", i, d.Key, resolved[i].Key, k.GVK)
		}
		source := resolved[i].Source
		wantCluster := frozenClusterScoped[d.Key]
		gotCluster := d.Scope == markers.ScopeCluster
		if source != SourceMarker {
			// The built-in modules carry no markers at all, and an unmarked CRD
			// type is answered from the manifest its module ships. Neither is a
			// parser result, so neither is evidence about the parser.
			if gotCluster {
				t.Errorf("%s (%s.%s): a marker derived Cluster, but the resolution used %s", k.GVK, k.ImportPath, k.TypeName, source)
			}
			elsewhere = append(elsewhere, k.GVK.String()+" ["+string(source)+"]")
			continue
		}
		fromMarker++
		if gotCluster {
			clusterFromMarker++
		}
		if gotCluster != wantCluster {
			t.Errorf("%s (%s.%s): the marker derives %s, the frozen fixture says cluster=%v", d.Key, k.ImportPath, k.TypeName, d.Scope, wantCluster)
		}
	}
	if fromMarker == 0 || clusterFromMarker == 0 {
		t.Fatalf("%d kinds answered by a marker, %d of them cluster-scoped; both must be non-zero or this test asserts nothing", fromMarker, clusterFromMarker)
	}
	sort.Strings(elsewhere)
	t.Logf("%d kinds answered by their own marker (%d cluster-scoped); %d answered elsewhere:\n  %s",
		fromMarker, clusterFromMarker, len(elsewhere), strings.Join(elsewhere, "\n  "))
}

// DeriveScopes declines rather than defaults in both of its failure cases: a
// kind whose type the pinned module source does not declare, and a marker it
// cannot parse. Either one silently answered would be Namespaced, which is
// indistinguishable from a correct answer.
func TestDeriveScopesDeclinesRatherThanDefaults(t *testing.T) {
	all, types := markerFixture()

	t.Run("type not in the module source", func(t *testing.T) {
		_, err := DeriveScopes(all, map[string]upstream.Type{})
		if err == nil {
			t.Fatal("a kind whose type the module does not declare must be an error")
		}
		if !strings.Contains(err.Error(), "does not declare it") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("unparsable marker", func(t *testing.T) {
		broken := map[string]upstream.Type{}
		for k, v := range types {
			broken[k] = v
		}
		key := upstream.Key("example.com/api/v1", "Marked")
		bad := broken[key]
		bad.Doc = "// +kubebuilder:resource:scope=Somewhere\n"
		broken[key] = bad
		if _, err := DeriveScopes(all, broken); err == nil {
			t.Fatal("a marker naming an unknown scope must be an error, not the namespaced default")
		}
	})
}

// UnmarkedKinds reports on the types it was given. A kind absent from the
// loaded source is not evidence that it carries no marker, so it is skipped
// here and answered for by DeriveScopes, which errors on it.
func TestUnmarkedKindsSkipsAKindMissingFromTheSource(t *testing.T) {
	all, _ := markerFixture()
	if got := UnmarkedKinds(all, map[string]upstream.Type{}); len(got) != 0 {
		t.Errorf("UnmarkedKinds = %v, want nothing when the source declares none of them", got)
	}
}

// Every kind's module and version must be resolved, or the kinds table would
// carry blank provenance columns. The one empty version allowed is kure's own
// module's, for a kind whose type kure holds itself; any other module with no
// version is a load that lost its pin.
func TestDerivedScopesCarryModuleProvenance(t *testing.T) {
	all, types := loadRegistered(t)
	derived, err := DeriveScopes(all, types)
	if err != nil {
		t.Fatal(err)
	}
	mainModule := 0
	for _, d := range derived {
		if d.Module == MainModule && d.Version == "" {
			mainModule++
			continue
		}
		if d.Module == "" || d.Version == "" {
			t.Errorf("%s: module/version = %q/%q, want both set", d.Key, d.Module, d.Version)
		}
	}
	if mainModule != 17 {
		t.Errorf("%d kinds come from kure's own module, want 17 (VMSingle, VMAgent, VMAlert, VMAlertmanager, VMAlertmanagerConfig, VMAuth, VMCluster, VLSingle, VLAgent, VLCluster, VTSingle, VTAgent, VTCluster, VMAnomaly, VMEstimator, VMDistributed, VLDistributed)", mainModule)
	}
}
