package stacks

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// outsideGit answers as gitx.Ignored does outside a repo: no subfolder counts.
func outsideGit(string, []string) (map[string]bool, error) {
	return nil, errors.New("not a git repository")
}

// ignoring answers as gitx.Ignored does in a repo that ignores ign.
func ignoring(ign ...string) ignoredFunc {
	return func(_ string, paths []string) (map[string]bool, error) {
		m := map[string]bool{}
		for _, p := range paths {
			if slices.Contains(ign, p) {
				m[p] = true
			}
		}
		return m, nil
	}
}

// recogniseOn recognises root outside git.
func recogniseOn(root string) []Recognition {
	return recognise(root, outsideGit)
}

// own is the stack's own command per slot, the analyzers joined to lint:
// what Suggest offers after the project's entry points.
func own(r Recognition) map[string]string {
	return foldLint(r.Stack.detect(r.root, r.Dir))
}

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, c := range files {
		testenv.Write(t, filepath.Join(dir, p), c)
	}
	return dir
}

// Analyzers join lint, third-party ones only when the repo shows them; a
// tool already in lint isn't added twice.
func TestRecogniseAnalyzersJoinLint(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		want  map[string]string // stack key → lint, for the stacks with one
	}{
		{"empty repo", map[string]string{"README": "x"}, map[string]string{}},
		{"go: go vet is lint already", map[string]string{"go.mod": "module x\n"}, map[string]string{"go": "go vet ./..."}},
		{"go with staticcheck", map[string]string{"go.mod": "module x\n", "staticcheck.conf": ""}, map[string]string{"go": "go vet ./... && staticcheck ./..."}},
		{"go with golangci as lint", map[string]string{"go.mod": "module x\n", ".golangci.yml": ""}, map[string]string{"go": "golangci-lint run && go vet ./..."}},
		{"ts: tsc and eslint", map[string]string{"package.json": `{}`, "tsconfig.json": "{}", "eslint.config.js": ""},
			map[string]string{"node": "npx --no-install tsc --noEmit && npx --no-install eslint ."}},
		{"ts: a lint script comes first", map[string]string{"package.json": `{"scripts": {"lint": "prettier --check ."}}`, "tsconfig.json": "{}"},
			map[string]string{"node": "npm run lint && npx --no-install tsc --noEmit"}},
		{"pnpm tsc only", map[string]string{"package.json": `{}`, "tsconfig.json": "{}", "pnpm-lock.yaml": ""}, map[string]string{"node": "pnpm exec tsc --noEmit"}},
		{"yarn legacy eslintrc", map[string]string{"package.json": `{}`, ".eslintrc.json": "{}", "yarn.lock": ""}, map[string]string{"node": "yarn eslint ."}},
		{"bun", map[string]string{"package.json": `{}`, "tsconfig.json": "{}", "bun.lock": ""}, map[string]string{"node": "bun run tsc --noEmit"}},
		{"plain js", map[string]string{"package.json": `{}`}, map[string]string{}},
		{"kotlin detekt is lint once", map[string]string{"build.gradle.kts": "plugins { id(\"io.gitlab.arturbosch.detekt\") }\n", "gradlew": ""}, map[string]string{"gradle": "./gradlew detekt"}},
		{"gradle without detekt", map[string]string{"build.gradle.kts": "plugins { application }\n"}, map[string]string{}},
		{"maven", map[string]string{"pom.xml": "<project/>"}, map[string]string{}},
		{"swift: swiftlint is lint once", map[string]string{"Package.swift": "", ".swiftlint.yml": ""}, map[string]string{"swift": "swiftlint"}},
		{"python uv ruff and mypy", map[string]string{"pyproject.toml": "[tool.ruff]\n[tool.mypy]\n", "uv.lock": ""},
			map[string]string{"python": "uv run --frozen ruff check . && uv run --frozen mypy ."}},
		{"python mypy as a dependency", map[string]string{"pyproject.toml": "[project]\ndependencies = [\"mypy>=1\"]\n"}, map[string]string{"python": "mypy ."}},
		{"dockerfile alone", map[string]string{"Dockerfile": "FROM scratch\n"}, map[string]string{"docker": "hadolint Dockerfile"}},
		{"go and dockerfile: each its own", map[string]string{"go.mod": "module x\n", "Dockerfile": "FROM scratch\n"}, map[string]string{"go": "go vet ./...", "docker": "hadolint Dockerfile"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := map[string]string{}
			for _, r := range recogniseOn(fixture(t, c.files)) {
				cmds := own(r)
				if _, ok := cmds[Analyze]; ok {
					t.Fatal("an analyze slot (analyzers join lint)")
				}
				if l := cmds["lint"]; l != "" {
					got[r.Key] = l
				}
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}
