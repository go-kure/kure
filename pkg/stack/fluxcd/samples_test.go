package fluxcd_test

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/go-kure/kure/pkg/stack"
	"github.com/go-kure/kure/pkg/stack/fluxcd"
)

// TestSampleFluxModesAreSupported holds every sample's fluxMode to a mode
// GenerateBootstrap takes: no command reads the samples, so nothing else would.
func TestSampleFluxModesAreSupported(t *testing.T) {
	modes := fluxcd.NewBootstrapGenerator().SupportedBootstrapModes()
	checked := 0
	err := filepath.WalkDir("../../../examples/demo", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ext := filepath.Ext(file); entry.IsDir() || (ext != ".yaml" && ext != ".yml") {
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		for {
			var doc struct {
				GitOps stack.GitOpsConfig `yaml:"gitops"`
			}
			if err := decoder.Decode(&doc); errors.Is(err, io.EOF) {
				return nil
			} else if err != nil {
				t.Errorf("%s: %v", file, err)
				return nil
			}
			if doc.GitOps.Bootstrap == nil || doc.GitOps.Bootstrap.FluxMode == "" {
				continue
			}
			checked++
			if mode := doc.GitOps.Bootstrap.FluxMode; !slices.Contains(modes, mode) {
				t.Errorf("%s: fluxMode %q is not one of %v", file, mode, modes)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no sample set a fluxMode, so nothing was checked")
	}
}
