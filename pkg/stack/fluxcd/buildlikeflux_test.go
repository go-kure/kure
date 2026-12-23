package fluxcd_test

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	fluxkustomize "github.com/fluxcd/pkg/kustomize"
	securefs "github.com/fluxcd/pkg/kustomize/filesys"
	"sigs.k8s.io/kustomize/api/konfig"
	"sigs.k8s.io/kustomize/api/krusty"
	"sigs.k8s.io/kustomize/api/resmap"
	kusttypes "sigs.k8s.io/kustomize/api/types"
	"sigs.k8s.io/kustomize/kyaml/filesys"
	"sigs.k8s.io/yaml"

	"github.com/go-kure/kure/internal/kuretest"
	kerrors "github.com/go-kure/kure/pkg/errors"
)

// The tests build a tree as kustomize-controller does through buildLikeFlux,
// not through Flux's own SecureBuild (go-kure/kure#1122). Flux's Build resets
// kustomize's global OpenAPI schema around every build, under a lock only its
// own builds take: in the parallel tests that reset writes the schema every
// other kustomize build reads, and it parses the built-in schema again each
// time. buildLikeFlux makes the build without the reset, and TestMain holds it
// to Flux's: once every test has run, it builds each tree buildLikeFlux built
// again with SecureBuild, one at a time, and fails the package on any build
// that gave something else.
//
// TestMain also runs the tests with downloads refused (go-kure/kure#1495).

func TestMain(m *testing.M) {
	start := time.Now()
	code := kuretest.RunOffline(m.Run)
	tests := time.Since(start)
	// m.Run stops the -timeout alarm before it returns, so the replay keeps
	// to what is left of the timeout under an alarm of its own, which fails
	// as the testing package's does.
	var timeout time.Duration
	if f := flag.Lookup("test.timeout"); f != nil {
		if g, ok := f.Value.(flag.Getter); ok {
			timeout, _ = g.Get().(time.Duration)
		}
	}
	timedOut := func() {
		debug.SetTraceback("all")
		// A timeout loses the phases line below, so the split and the replay's
		// progress go in the message (go-kure/kure#1288).
		panic(fmt.Sprintf("test timed out after %v in buildsAsFlux, TestMain's replay of every build through SecureBuild: tests=%.1fs replay=%d of %d builds numcpu=%d gomaxprocs=%d",
			timeout, tests.Seconds(), replayDone.Load(), replayTotal.Load(), runtime.NumCPU(), runtime.GOMAXPROCS(0)))
	}
	var alarm *time.Timer
	if timeout > 0 {
		left := timeout - time.Since(start)
		if left <= 0 {
			timedOut()
		}
		alarm = time.AfterFunc(left, timedOut)
	}
	ok := buildsAsFlux()
	// The tests and the replay share one -timeout, so the log names the split
	// and the CPUs the binary had (go-kure/kure#1288). A child process of the
	// tests below runs this too, and has nothing to report.
	if os.Getenv(hostileChildEnv) == "" && os.Getenv(freshProcessEnv) == "" {
		fmt.Printf("fluxcd phases: tests=%.1fs replay=%.1fs numcpu=%d gomaxprocs=%d\n",
			tests.Seconds(), (time.Since(start) - tests).Seconds(), runtime.NumCPU(), runtime.GOMAXPROCS(0))
	}
	// An alarm can be due and not yet run, or be running, when the replay
	// ends, so whether it timed out is read from the clock, not the alarm.
	if alarm != nil {
		alarm.Stop()
		if time.Since(start) >= timeout {
			timedOut()
		}
	}
	if !ok && code == 0 {
		code = 1
	}
	os.Exit(code)
}

// fluxInput is one build buildLikeFlux made: every directory (nil) and file
// of the tree by its path in the tree, the directory built, also by its path
// in the tree, and what the build gave (buildResult).
type fluxInput struct {
	files  map[string][]byte
	dir    string
	result string
}

// fluxInputs holds the first build buildLikeFlux made of each distinct tree,
// by fluxInputKey, for buildsAsFlux.
var fluxInputs sync.Map

// replayTotal and replayDone count the builds of buildsAsFlux, so a timeout
// can say how far the replay got.
var replayTotal, replayDone atomic.Int64

// buildLikeFlux builds path in tree as Flux's SecureBuild does, with its
// secure file system, its kustomize options and its recovery from a kustomize
// panic, but without its reset of kustomize's global OpenAPI schema. That
// reset keeps one build's openapi schema out of the next: no kustomization
// these tests build sets one, and a tree that does is refused rather than
// built otherwise than Flux builds it. That it builds as Flux does is not
// assumed: TestMain's replay of every build through SecureBuild is the proof,
// and fails the package when a Flux release changes its build.
func buildLikeFlux(t *testing.T, tree, path string) (resmap.ResMap, error) {
	t.Helper()
	files, err := fluxTree(tree)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.Rel(tree, path)
	if err != nil {
		t.Fatal(err)
	}
	fsys, err := securefs.MakeFsOnDiskSecure(tree)
	if err != nil {
		t.Fatal(err)
	}
	rm, err := krustyLikeFlux(fsys, path)
	in := fluxInput{files: files, dir: dir, result: buildResult(rm, err, tree)}
	// The replay builds each distinct tree once, so a build of a tree already
	// built is held to the first build of it here.
	if first, loaded := fluxInputs.LoadOrStore(fluxInputKey(files, dir), in); loaded && first.(fluxInput).result != in.result {
		t.Errorf("buildLikeFlux built %s otherwise than it built the same tree before\n--- before\n%s\n--- now\n%s", dir, first.(fluxInput).result, in.result)
	}
	return rm, err
}

// krustyLikeFlux is the build of Flux's Build after its schema reset.
func krustyLikeFlux(fsys filesys.FileSystem, path string) (rm resmap.ResMap, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = kerrors.Errorf("recovered from kustomize build panic: %v", r)
		}
	}()
	return krusty.MakeKustomizer(&krusty.Options{
		LoadRestrictions: kusttypes.LoadRestrictionsNone,
		PluginConfig:     kusttypes.DisabledPluginConfig(),
	}).Run(fsys, path)
}

// fluxTree reads every directory and file below tree, and refuses a
// kustomization that sets openapi, the one field whose build depends on the
// schema reset buildLikeFlux leaves out. A kustomization that does not parse
// is left to the build to report.
func fluxTree(tree string) (map[string][]byte, error) {
	names := konfig.RecognizedKustomizationFileNames()
	files := map[string][]byte{}
	err := filepath.WalkDir(tree, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == tree {
			return err
		}
		rel, err := filepath.Rel(tree, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			files[rel] = nil
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[rel] = b
		var k kusttypes.Kustomization
		if slices.Contains(names, d.Name()) && yaml.Unmarshal(b, &k) == nil && len(k.OpenAPI) > 0 {
			return kerrors.Errorf("%s sets openapi: Flux builds it with a reset of the OpenAPI schema buildLikeFlux does not make, so its build there is not Flux's", rel)
		}
		return nil
	})
	return files, err
}

func fluxInputKey(files map[string][]byte, dir string) string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if files[p] == nil {
			fmt.Fprintf(h, "dir %q\n", p)
			continue
		}
		fmt.Fprintf(h, "file %q %d\n", p, len(files[p]))
		h.Write(files[p])
	}
	fmt.Fprintf(h, "build %q\n", dir)
	return hex.EncodeToString(h.Sum(nil))
}

// buildResult is what a build of a tree at root gave, without root: the YAML
// of what it built, or its error.
func buildResult(rm resmap.ResMap, err error, root string) string {
	if err == nil {
		var y []byte
		if y, err = rm.AsYaml(); err == nil {
			return string(y)
		}
	}
	return "error: " + strings.ReplaceAll(err.Error(), root, "<tree>")
}

// buildsAsFlux builds every tree in fluxInputs again with Flux's SecureBuild
// and reports, on stderr, each build that gave something else than
// buildLikeFlux did. It runs once no test runs, so the schema reset of
// SecureBuild races with nothing.
func buildsAsFlux() bool {
	ok, n := true, 0
	fluxInputs.Range(func(_, _ any) bool {
		replayTotal.Add(1)
		return true
	})
	fluxInputs.Range(func(_, v any) bool {
		in := v.(fluxInput)
		n++
		got, err := secureBuildOf(in)
		replayDone.Add(1)
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "buildsAsFlux: %s: %v\n", in.dir, err)
			ok = false
		case got != in.result:
			fmt.Fprintf(os.Stderr, "buildsAsFlux: buildLikeFlux built %s otherwise than Flux's SecureBuild\n--- buildLikeFlux\n%s\n--- SecureBuild\n%s\n", in.dir, in.result, got)
			ok = false
		}
		return true
	})
	fmt.Printf("buildsAsFlux: %d builds compared with Flux's SecureBuild\n", n)
	return ok
}

// secureBuildOf writes the tree of in and builds it with SecureBuild.
func secureBuildOf(in fluxInput) (string, error) {
	tmp, err := os.MkdirTemp("", "buildsasflux-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	root := filepath.Join(tmp, "repo")
	if err := os.Mkdir(root, 0o755); err != nil {
		return "", err
	}
	for p, b := range in.files {
		full := filepath.Join(root, p)
		if b == nil {
			err = os.MkdirAll(full, 0o755)
		} else if err = os.MkdirAll(filepath.Dir(full), 0o755); err == nil {
			err = os.WriteFile(full, b, 0o644)
		}
		if err != nil {
			return "", err
		}
	}
	rm, err := fluxkustomize.SecureBuild(root, filepath.Join(root, in.dir), false)
	return buildResult(rm, err, root), nil
}
