package helm

import (
	"fmt"
	"strings"
	"testing"

	"helm.sh/helm/v4/pkg/chart/common"
	v2chart "helm.sh/helm/v4/pkg/chart/v2"
)

// dependencyChart builds a chart "parent" holding the subchart "sub", declared
// as dep. The subchart renders one ConfigMap named after the name it is
// rendered under. Every call returns a new chart, as every render loads one.
func dependencyChart(dep v2chart.Dependency, parentTemplates []*common.File, parentDefaults map[string]any) *v2chart.Chart {
	sub := minimalChart("sub", []*common.File{
		{
			Name: "templates/configmap.yaml",
			Data: []byte(`apiVersion: v1
kind: ConfigMap
metadata:
  name: {{ .Chart.Name }}-config
data:
  color: {{ .Values.color }}`),
		},
	}, map[string]any{
		"color":    "blue",
		"settings": map[string]any{"region": "north"},
	})

	parent := minimalChart("parent", parentTemplates, parentDefaults)
	dep.Name = "sub"
	dep.Version = "0.1.0"
	parent.Metadata.Dependencies = []*v2chart.Dependency{&dep}
	parent.AddDependency(sub)
	return parent
}

func TestRenderChart_DependencyCondition(t *testing.T) {
	enabled := func(v bool) map[string]any {
		return map[string]any{"sub": map[string]any{"enabled": v}}
	}
	tests := []struct {
		name     string
		defaults map[string]any
		values   map[string]any
		want     bool
	}{
		{name: "true by value", defaults: enabled(false), values: enabled(true), want: true},
		{name: "false by value", defaults: enabled(true), values: enabled(false), want: false},
		{name: "false by chart default", defaults: enabled(false), values: nil, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chrt := dependencyChart(v2chart.Dependency{Condition: "sub.enabled"}, nil, tt.defaults)

			out, err := renderChart(chrt, tt.values)
			if err != nil {
				t.Fatalf("renderChart returned error: %v", err)
			}
			if got := strings.Contains(string(out), "name: sub-config"); got != tt.want {
				t.Errorf("subchart rendered = %t, want %t, output:\n%s", got, tt.want, out)
			}
		})
	}
}

func TestRenderChart_DependencyTags(t *testing.T) {
	for _, want := range []bool{true, false} {
		t.Run(fmt.Sprintf("tag %t", want), func(t *testing.T) {
			chrt := dependencyChart(v2chart.Dependency{Tags: []string{"monitoring"}}, nil, nil)

			out, err := renderChart(chrt, map[string]any{"tags": map[string]any{"monitoring": want}})
			if err != nil {
				t.Fatalf("renderChart returned error: %v", err)
			}
			if got := strings.Contains(string(out), "name: sub-config"); got != want {
				t.Errorf("subchart rendered = %t, want %t, output:\n%s", got, want, out)
			}
		})
	}
}

func TestRenderChart_DependencyAlias(t *testing.T) {
	chrt := dependencyChart(v2chart.Dependency{Alias: "renamed"}, nil, nil)

	out, err := renderChart(chrt, map[string]any{"renamed": map[string]any{"color": "red"}})
	if err != nil {
		t.Fatalf("renderChart returned error: %v", err)
	}
	yaml := string(out)
	if !strings.Contains(yaml, "name: renamed-config") {
		t.Errorf("expected the subchart under its alias, got:\n%s", yaml)
	}
	if !strings.Contains(yaml, "color: red") {
		t.Errorf("expected the values under the alias key to apply, got:\n%s", yaml)
	}
}

func TestRenderChart_DependencyImportValues(t *testing.T) {
	chrt := dependencyChart(
		v2chart.Dependency{ImportValues: []any{
			map[string]any{"child": "settings", "parent": "imported"},
		}},
		[]*common.File{
			{
				Name: "templates/configmap.yaml",
				Data: []byte(`apiVersion: v1
kind: ConfigMap
metadata:
  name: parent-config
data:
  region: {{ .Values.imported.region }}`),
			},
		}, nil)

	out, err := renderChart(chrt, nil)
	if err != nil {
		t.Fatalf("renderChart returned error: %v", err)
	}
	if !strings.Contains(string(out), "region: north") {
		t.Errorf("expected the value imported from the subchart, got:\n%s", out)
	}
}
