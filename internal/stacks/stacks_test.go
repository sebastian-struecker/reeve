package stacks

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// fixtureCommands are each fixture's own commands, audit aside.
var fixtureCommands = map[string]map[string]string{
	"go":     {"test": "go test ./...", "lint": "go vet ./..."},
	"gradle": {"test": "./gradlew test", "lint": "./gradlew detekt"},
	"maven":  {"test": "mvn test"},
	"python": {"test": "uv run --frozen pytest", "lint": "uv run --frozen ruff check ."},
	"swift":  {"test": "swift test", "lint": "swiftlint"},
	"node":   {"test": "pnpm run test", "lint": "pnpm run lint"},
	"make":   {"test": "make test", "lint": "make lint"},
	"docker": {"lint": "hadolint Dockerfile"},
	"ruby":   {},
	"rust":   {},
	"php":    {},
}

func TestEveryStackHasAFixture(t *testing.T) {
	t.Parallel()
	for _, s := range All() {
		if len(s.Detect) == 0 {
			continue
		}
		dir := s.ID
		if _, ok := fixtureCommands[dir]; !ok {
			t.Errorf("stack %s: no entry %q in fixtureCommands", s.Name, dir)
		}
		if fi, err := os.Stat(filepath.Join("testdata", dir)); err != nil || !fi.IsDir() {
			t.Errorf("stack %s: no fixture testdata/%s", s.Name, dir)
		}
	}
}

func TestFixtures(t *testing.T) {
	t.Parallel()
	for dir, want := range fixtureCommands {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			got := byKey(recognise(filepath.Join("testdata", dir), ignoring()))
			if want := map[string]cmds{dir: want}; !reflect.DeepEqual(got, want) {
				t.Fatalf("got  %v\nwant %v", got, want)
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
