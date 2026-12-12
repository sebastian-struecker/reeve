// Package archtest enforces reeve's package layers (ARCHITECTURE.md).
package archtest

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

const module = "github.com/sebastian-struecker/reeve/"

// A package missing from layers fails the test: add it, and to
// ARCHITECTURE.md.
var layers = map[string]int{
	"internal/fsx":             1,
	"internal/textx":           1,
	"internal/gitx":            1,
	"internal/provider":        1,
	"internal/provider/claude": 1,
	"providers":                1,
	"internal/event":           1,
	"internal/runx":            1,
	"internal/config":          2,
	"internal/state":           2,
	"internal/stacks":          2,
	"internal/secrets":         2,
	"stacks":                   2,
	"internal/flow":            3,
	"internal/hook":            3,
	"internal/slots":           3,
	"internal/done":            3,
	"internal/review":          3,
	"internal/sync":            3,
	"internal/propose":         3,
	"cmd/reeve":                4,
}

// exempt are test helpers and release tooling, outside the layers.
var exempt = map[string]bool{
	"internal/testbuild":    true,
	"internal/providertest": true,
	"internal/testenv":      true,
	"internal/archtest":     true,
	"scripts/archive":       true,
}

// hookNever are the packages hook must not reach, even through another.
var hookNever = []string{"internal/flow", "internal/done", "internal/review", "internal/sync"}

type pkg struct {
	path        string   // module-relative
	imports     []string // non-test code
	testImports []string // _test.go files, both packages
	deps        []string // every package the non-test code reaches
}

// readSources opens every source: go test caches against the files the
// test opens, not those go list reads, so a planted import would pass cached.
func readSources(t *testing.T) {
	t.Helper()
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !(strings.HasSuffix(path, ".go") || d.Name() == "go.mod") {
			return err
		}
		_, err = os.ReadFile(path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func list(t *testing.T) []pkg {
	t.Helper()
	readSources(t)
	cmd := exec.Command("go", "list", "-f",
		`{{.ImportPath}}|{{join .Imports ","}}|{{join .TestImports ","}},{{join .XTestImports ","}}|{{join .Deps ","}}`, "./...")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list: %v\n%s", err, ee.Stderr)
		}
		t.Fatalf("go list: %v", err)
	}
	var pkgs []pkg
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.SplitN(line, "|", 4)
		if len(f) != 4 || !strings.HasPrefix(f[0], module) {
			t.Fatalf("unexpected go list line: %q", line)
		}
		pkgs = append(pkgs, pkg{strings.TrimPrefix(f[0], module), split(f[1]), split(f[2]), split(f[3])})
	}
	if len(pkgs) < 5 {
		t.Fatalf("go list found only %d packages; is the test running inside reeve/?", len(pkgs))
	}
	return pkgs
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p != "" {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func internal(imp string) string {
	if strings.HasPrefix(imp, module) {
		return strings.TrimPrefix(imp, module)
	}
	return ""
}

func TestEveryPackageHasALayer(t *testing.T) {
	for _, p := range list(t) {
		if _, ok := layers[p.path]; !ok && !exempt[p.path] {
			t.Errorf("package %s has no layer: add it to the layers in internal/archtest/arch_test.go and to reeve/ARCHITECTURE.md", p.path)
		}
	}
}

// Non-test code never imports a test helper.
func TestImportsOnlyGoDownward(t *testing.T) {
	for _, p := range list(t) {
		from, ok := layers[p.path]
		if !ok {
			continue
		}
		for _, imp := range append(p.imports, p.testImports...) {
			to, ok := layers[internal(imp)]
			if ok && to > from {
				t.Errorf("upward import: %s (layer %d) imports %s (layer %d); imports only go downward (reeve/ARCHITECTURE.md)",
					p.path, from, internal(imp), to)
			}
		}
		for _, imp := range p.imports {
			if exempt[internal(imp)] {
				t.Errorf("test helper in non-test code: %s imports the test helper %s; only _test.go files may", p.path, internal(imp))
			}
		}
	}
}

// hook runs on every tool call, so it stays light.
func TestHookStaysLight(t *testing.T) {
	found := false
	for _, p := range list(t) {
		if p.path != "internal/hook" {
			continue
		}
		found = true
		for _, dep := range p.deps {
			if slices.Contains(hookNever, internal(dep)) {
				t.Errorf("forbidden hook import: internal/hook reaches %s, directly or through another package; hook never imports flow, done, review or sync", internal(dep))
			}
		}
		for _, imp := range append(p.imports, p.testImports...) {
			to := internal(imp)
			l, ok := layers[to]
			if to == "" || to == p.path || (ok && l <= 2) || exempt[to] {
				continue
			}
			t.Errorf("forbidden hook import: internal/hook imports %s; hook may import only layers 1–2 (it runs on every tool call)", to)
		}
	}
	if !found {
		t.Error("forbidden hook import: go list found no internal/hook to check")
	}
}

// Test files and the test helpers may import os/exec.
func TestOnlyLayerOneImportsOsExec(t *testing.T) {
	for _, p := range list(t) {
		if exempt[p.path] || layers[p.path] == 1 {
			continue
		}
		for _, imp := range p.imports {
			if imp == "os/exec" {
				t.Errorf("os/exec outside layer 1: %s imports os/exec; only layer 1 (gitx, provider/claude, runx) may start programs: call one of them", p.path)
			}
		}
	}
}
