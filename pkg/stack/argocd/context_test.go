package argocd_test

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/go-kure/kure/pkg/stack"
	"github.com/go-kure/kure/pkg/stack/argocd"
	"github.com/go-kure/kure/pkg/stack/layout"
)

// Cancellation of ArgoCD generation (go-kure/kure#1336): each entry point has a
// Context variant that stops on a done context and, with context.Background(),
// gives what the entry point without one gives.

func cancelledContext() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func TestWorkflowEngineContextCancelledBefore(t *testing.T) {
	we := argocd.Engine()
	rules := layout.DefaultLayoutRules()

	if objs, err := we.GenerateFromClusterContext(cancelledContext(), rulesCluster("platform"), rules); !errors.Is(err, context.Canceled) || objs != nil {
		t.Errorf("GenerateFromClusterContext: %d objects, error %v; want none and one matching context.Canceled", len(objs), err)
	}
	if ml, err := we.CreateLayoutWithResourcesContext(cancelledContext(), rulesCluster("platform"), rules); !errors.Is(err, context.Canceled) || ml != nil {
		t.Errorf("CreateLayoutWithResourcesContext: layout %v, error %v; want none and one matching context.Canceled", ml, err)
	}
	config := &stack.BootstrapConfig{Enabled: true}
	if objs, err := we.GenerateBootstrapContext(cancelledContext(), config, nil, rules); !errors.Is(err, context.Canceled) || objs != nil {
		t.Errorf("GenerateBootstrapContext: %d objects, error %v; want none and one matching context.Canceled", len(objs), err)
	}
}

func TestWorkflowEngineContextBackgroundEqualsPlain(t *testing.T) {
	we := argocd.Engine()
	rules := layout.DefaultLayoutRules()

	want, err := we.GenerateFromCluster(rulesCluster("platform"), rules)
	if err != nil {
		t.Fatalf("GenerateFromCluster: %v", err)
	}
	got, err := we.GenerateFromClusterContext(context.Background(), rulesCluster("platform"), rules)
	if err != nil {
		t.Fatalf("GenerateFromClusterContext: %v", err)
	}
	if len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("GenerateFromClusterContext(Background) returned %d objects, GenerateFromCluster %d; they must be equal", len(got), len(want))
	}

	wantML, err := we.CreateLayoutWithResources(rulesCluster("platform"), rules)
	if err != nil {
		t.Fatalf("CreateLayoutWithResources: %v", err)
	}
	gotML, err := we.CreateLayoutWithResourcesContext(context.Background(), rulesCluster("platform"), rules)
	if err != nil {
		t.Fatalf("CreateLayoutWithResourcesContext: %v", err)
	}
	var wantTar, gotTar bytes.Buffer
	if err := wantML.(*layout.ManifestLayout).WriteToTar(&wantTar); err != nil {
		t.Fatalf("WriteToTar: %v", err)
	}
	if err := gotML.(*layout.ManifestLayout).WriteToTar(&gotTar); err != nil {
		t.Fatalf("WriteToTar: %v", err)
	}
	if wantTar.Len() == 0 || !bytes.Equal(gotTar.Bytes(), wantTar.Bytes()) {
		t.Errorf("CreateLayoutWithResourcesContext(Background) wrote %d bytes, CreateLayoutWithResources %d; they must be equal", gotTar.Len(), wantTar.Len())
	}
}

func TestWorkflowEngineFoundByNewWorkflow(t *testing.T) {
	wf, err := stack.NewWorkflow("argocd")
	if err != nil {
		t.Fatalf("NewWorkflow: %v", err)
	}
	if _, ok := wf.(stack.ContextWorkflow); !ok {
		t.Errorf("the argocd workflow does not implement stack.ContextWorkflow")
	}
}
