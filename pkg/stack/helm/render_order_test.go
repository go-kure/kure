package helm

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"helm.sh/helm/v4/pkg/chart/common"
	releaseutil "helm.sh/helm/v4/pkg/release/v1/util"
	"sigs.k8s.io/yaml"
)

// orderChart builds a chart from template file names and their text.
func orderChart(files map[string]string) []*common.File {
	templates := make([]*common.File, 0, len(files))
	for name, text := range files {
		templates = append(templates, &common.File{Name: name, Data: []byte(text)})
	}
	return templates
}

// kindsAndNames returns "Kind/name" for each block of a render, in output order.
func kindsAndNames(t *testing.T, out []byte) []string {
	t.Helper()
	docs := releaseutil.SplitManifests(string(out))
	got := make([]string, 0, len(docs))
	for i := range len(docs) {
		var head releaseutil.SimpleHead
		if err := yaml.Unmarshal([]byte(docs[fmt.Sprintf("manifest-%d", i)]), &head); err != nil {
			t.Fatalf("block %d does not decode: %v\n%s", i, err, out)
		}
		name := ""
		if head.Metadata != nil {
			name = head.Metadata.Name
		}
		got = append(got, head.Kind+"/"+name)
	}
	return got
}

func manifest(kind, name string) string {
	return "apiVersion: v1\nkind: " + kind + "\nmetadata:\n  name: " + name + "\n"
}

func TestRenderChart_NamespaceInLastFileComesFirst(t *testing.T) {
	chrt := minimalChart("testchart", orderChart(map[string]string{
		"templates/agent.yaml":       manifest("Deployment", "agent"),
		"templates/z-namespace.yaml": manifest("Namespace", "secrets"),
	}), nil)

	out, err := renderChart(chrt, nil)
	if err != nil {
		t.Fatalf("renderChart: %v", err)
	}
	want := []string{"Namespace/secrets", "Deployment/agent"}
	if got := kindsAndNames(t, out); !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestAssembleManifests_SplitsMultiDocumentTemplate(t *testing.T) {
	out := assembleManifests(map[string]string{
		"c/templates/a.yaml": manifest("Deployment", "d") + "---\n" +
			manifest("Namespace", "ns") + "---\n" + manifest("ConfigMap", "c"),
		"c/templates/b.yaml": manifest("Service", "s"),
	})
	want := []string{"Namespace/ns", "ConfigMap/c", "Service/s", "Deployment/d"}
	if got := kindsAndNames(t, out); !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

// The text of each block is what its template gave: comments, a comment behind
// the separator, a leading separator and the blank lines of a |+ block.
func TestAssembleManifests_KeepsTextOfEachBlock(t *testing.T) {
	out := assembleManifests(map[string]string{
		"c/templates/a.yaml": "---\nkind: ConfigMap # one\ndata:\n  keep: |+\n    x\n\n" +
			"--- # two\nkind: Secret\n",
		"c/templates/b.yaml": "kind: Namespace",
		"c/templates/c.yaml": "kind: Service\ndata:\n  keep: |+\n    y\n\n\n",
	})
	want := "kind: Namespace\n---\n" +
		"# two\nkind: Secret\n---\n" +
		"kind: ConfigMap # one\ndata:\n  keep: |+\n    x\n\n---\n" +
		"kind: Service\ndata:\n  keep: |+\n    y\n\n\n"
	if string(out) != want {
		t.Errorf("output:\n%q\nwant:\n%q", out, want)
	}
}

// Unlisted kinds come after listed ones, by kind name; within one kind the
// order is file name, then place in the file.
func TestAssembleManifests_OrderWithinAndOutsideTheList(t *testing.T) {
	rendered := map[string]string{
		"c/templates/a.yaml": manifest("Zebra", "z1") + "---\n" + manifest("ConfigMap", "c2"),
		"c/templates/b.yaml": manifest("Apple", "a1") + "---\n" + manifest("ConfigMap", "c3") +
			"---\n" + manifest("ConfigMap", "c4"),
		"c/templates/c.yaml": manifest("Zebra", "z2") + "---\n" + manifest("Deployment", "d"),
		"c/templates/0.yaml": manifest("ConfigMap", "c1"),
	}
	want := []string{
		"ConfigMap/c1", "ConfigMap/c2", "ConfigMap/c3", "ConfigMap/c4", "Deployment/d",
		"Apple/a1", "Zebra/z1", "Zebra/z2",
	}
	out := assembleManifests(rendered)
	if got := kindsAndNames(t, out); !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	for range 20 {
		if again := assembleManifests(rendered); string(again) != string(out) {
			t.Fatalf("two renders differ:\n%s\n%s", out, again)
		}
	}
}

// The order is Helm's own: the same texts, without hooks, through
// SortManifests come out in the same order.
func TestAssembleManifests_OrderMatchesHelmSorter(t *testing.T) {
	kinds := []string{"Zebra", "Deployment", "", "Ingress", "Namespace", "Apple", "Service", "PriorityClass", "List"}
	rendered := map[string]string{}
	for i, kind := range kinds {
		rendered[fmt.Sprintf("c/templates/%02d.yaml", i)] =
			manifest(kind, fmt.Sprintf("o%d", i)) + "---\n" + manifest(kinds[len(kinds)-1-i], fmt.Sprintf("p%d", i))
	}

	_, sorted, err := releaseutil.SortManifests(rendered, nil, releaseutil.InstallOrder)
	if err != nil {
		t.Fatalf("SortManifests: %v", err)
	}
	want := make([]string, 0, len(sorted))
	for _, m := range sorted {
		want = append(want, m.Head.Kind+"/"+m.Head.Metadata.Name)
	}
	if got := kindsAndNames(t, assembleManifests(rendered)); !slices.Equal(got, want) {
		t.Errorf("order = %v, Helm gives %v", got, want)
	}
}

// Nothing is lost: blocks with no kind stay, and a file with a piece that is
// no YAML mapping stays whole, at the end.
func TestAssembleManifests_KeepsUnreadableBlocks(t *testing.T) {
	broken := manifest("Namespace", "inside") + "---\nnot: valid: yaml\n"
	out := string(assembleManifests(map[string]string{
		"c/templates/a-broken.yaml":  broken,
		"c/templates/b-comment.yaml": "# only a comment\n",
		"c/templates/c-nokind.yaml":  "answer: 42\n",
		"c/templates/d-list.yaml": "apiVersion: v1\nkind: List\nitems:\n- kind: Namespace\n" +
			"  apiVersion: v1\n",
		"c/templates/e-cm.yaml": manifest("ConfigMap", "c"),
	}))
	// The unreadable file goes last, behind the unlisted kinds too.
	want := manifest("ConfigMap", "c") + "---\n" +
		"# only a comment\n---\n" + "answer: 42\n---\n" +
		"apiVersion: v1\nkind: List\nitems:\n- kind: Namespace\n  apiVersion: v1\n---\n" +
		broken
	if out != want {
		t.Errorf("output:\n%q\nwant:\n%q", out, want)
	}
	if strings.Count(out, "name: inside") != 1 {
		t.Errorf("the unreadable file was not kept whole:\n%s", out)
	}
}

// A template that lost a newline renders "---apiVersion: v1". Helm's install
// cuts there and creates both objects.
func TestAssembleManifests_CutsAtMarkerWithTextBehindIt(t *testing.T) {
	out := string(assembleManifests(map[string]string{
		"c/templates/a.yaml": manifest("Deployment", "d") + "---" + manifest("Namespace", "ns"),
	}))
	want := manifest("Namespace", "ns") + "---\n" + manifest("Deployment", "d")
	if out != want {
		t.Errorf("output:\n%q\nwant:\n%q", out, want)
	}
}

func TestRenderChart_ReleaseRevisionIsOne(t *testing.T) {
	chrt := minimalChart("testchart", orderChart(map[string]string{
		"templates/cm.yaml": manifest("ConfigMap", "rev-{{ .Release.Revision }}"),
	}), nil)

	out, err := renderChart(chrt, nil)
	if err != nil {
		t.Fatalf("renderChart: %v", err)
	}
	if !strings.Contains(string(out), "name: rev-1\n") {
		t.Errorf("expected revision 1, got:\n%s", out)
	}
}
