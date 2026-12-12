package stacks

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// Each stack with a detect file has a fixture repo, testdata/<id>, that is
// recognised as that stack alone.
func TestFixtures(t *testing.T) {
	t.Parallel()
	for _, s := range All() {
		if len(s.Detect) == 0 {
			continue
		}
		t.Run(s.ID, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join("testdata", s.ID)
			if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
				t.Fatalf("stack %s: no fixture %s", s.Name, dir)
			}
			if got := keys(recogniseOn(dir)); !reflect.DeepEqual(got, []string{s.ID}) {
				t.Fatalf("recognised %v", got)
			}
		})
	}
}

func TestIsRebuilt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		path string
		want bool
	}{
		{"node_modules/", true},
		{"node_modules/a/x.js", false}, // listed alone: the folder isn't ignored as a whole
		{"dist/.env", false},
		{"src/build/.env", false},
		{"node_modules/a/", false},
		{"packages/web/node_modules/", true},
		{"target/", true},
		{"dist", false}, // a file named like a folder
		{"distro/", false},
		{".env", false},
		{"config/local.yaml", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()
			if got := IsRebuilt(tt.path); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDependencyFiles(t *testing.T) {
	t.Parallel()
	got := dependencyFiles()
	want := []string{
		"go.mod", "go.sum",
		"package.json", "package-lock.json", "npm-shrinkwrap.json",
		"yarn.lock", "pnpm-lock.yaml", "bun.lockb", "bun.lock",
		"pyproject.toml", "poetry.lock", "uv.lock", "Pipfile",
		"Pipfile.lock", "requirements.txt", "setup.py", "setup.cfg",
		"Gemfile", "Gemfile.lock",
		"Cargo.toml", "Cargo.lock",
		"composer.json", "composer.lock",
		"pom.xml", "build.gradle", "build.gradle.kts",
		"settings.gradle", "settings.gradle.kts", "libs.versions.toml",
		"Package.swift", "Package.resolved", "Podfile", "Podfile.lock",
	}
	a, b := slices.Clone(got), slices.Clone(want)
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) || len(slices.Compact(a)) != len(got) {
		t.Fatalf("got %v", got)
	}
}
