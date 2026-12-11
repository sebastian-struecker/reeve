package stacks

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
)

func recognised(t *testing.T, root, key string) (Recognition, []Recognition) {
	t.Helper()
	all := recognise(root, ignoring())
	for _, r := range all {
		if r.Key == key {
			return r, all
		}
	}
	t.Fatalf("%s not recognised", key)
	return Recognition{}, nil
}

func TestSuggest(t *testing.T) {
	t.Parallel()
	const gomod = "module x\n"
	cases := []struct {
		name  string
		files map[string]string
		exec  []string // files to make executable
		key   string
		want  Suggestions
	}{
		{"go alone", map[string]string{"go.mod": gomod}, nil, "go", Suggestions{
			"test":  "go test ./...",
			"lint":  "go vet ./...",
			"audit": "govulncheck ./...",
		}},
		{"a Makefile target comes first", map[string]string{"go.mod": gomod, "Makefile": "test:\n\tgo test ./...\nlint vet:\n\tgo vet ./...\n"}, nil, "go", Suggestions{
			"test":  "make test",
			"lint":  "make lint",
			"audit": "govulncheck ./...",
		}},
		{"two lint targets come together", map[string]string{"go.mod": gomod, "Makefile": "fmt-check:\nvet:\n"}, nil, "go", Suggestions{
			"test":  "go test ./...",
			"lint":  "make fmt-check vet",
			"audit": "govulncheck ./...",
		}},
		{"justfile recipes", map[string]string{"go.mod": gomod, "justfile": "set shell := [\"bash\", \"-c\"]\nver := \"1\"\nalias t := test\n# lint:\n@test pkg='./...':\n  go test {{pkg}}\n\naudit: test\n  govulncheck ./...\n"}, nil, "go", Suggestions{
			"test":  "just test",
			"lint":  "go vet ./...",
			"audit": "just audit",
		}},
		{"an executable script counts, a plain file doesn't", map[string]string{"go.mod": gomod, "scripts/test": "#!/bin/sh\n", "scripts/lint": "#!/bin/sh\n"}, []string{"scripts/test"}, "go", Suggestions{
			"test":  "./scripts/test",
			"lint":  "go vet ./...",
			"audit": "govulncheck ./...",
		}},
		{"docker gets no entry points, only its own lint", map[string]string{"go.mod": gomod, "Dockerfile": "FROM x\n", "Makefile": "test:\nlint:\n", "justfile": "lint:\n", "scripts/lint": "#!/bin/sh\n"}, []string{"scripts/lint"}, "docker", Suggestions{
			"lint": "hadolint Dockerfile",
		}},
		{"the stack's command is the entry point", map[string]string{"Makefile": "test:\ncheck:\naudit:\n"}, nil, "make", Suggestions{
			"test":  "make test",
			"audit": "make audit",
		}},
		{"a member uses its own Makefile", map[string]string{"Makefile": "test:\nlint:\n", "web/package.json": `{"scripts": {"test": "jest"}}`, "web/Makefile": "lint:\n"}, nil, "node@web", Suggestions{
			"test": "npm run test",
			"lint": "make lint",
		}},
		{"a member without a Makefile gets none of the root's", map[string]string{"Makefile": "test:\n", "web/package.json": `{"scripts": {"test": "jest"}}`}, nil, "node@web", Suggestions{
			"test": "npm run test",
		}},
		{"node: package.json scripts", map[string]string{"package.json": `{"scripts": {"test": "jest", "lint": "eslint ."}}`, "package-lock.json": "", "tsconfig.json": ""}, nil, "node", Suggestions{
			"test":  "npm run test",
			"lint":  "npm run lint && npx --no-install tsc --noEmit",
			"audit": "npm audit --audit-level=high",
		}},
		{"go: golangci-lint behind its config", map[string]string{"go.mod": gomod, ".golangci.yml": "", "staticcheck.conf": ""}, nil, "go", Suggestions{
			"test":  "go test ./...",
			"lint":  "golangci-lint run && go vet ./... && staticcheck ./...",
			"audit": "govulncheck ./...",
		}},
		{"rust: only the folder's entry points", map[string]string{"Cargo.toml": "", "justfile": "test:\n"}, nil, "rust", Suggestions{"test": "just test"}},
		{"python: analyzers join lint", map[string]string{"pyproject.toml": "[tool.ruff]\n[tool.mypy]\n[tool.pytest.ini_options]\n", "uv.lock": ""}, nil, "python", Suggestions{
			"test":  "uv run --frozen pytest",
			"lint":  "uv run --frozen ruff check . && uv run --frozen mypy .",
			"audit": "uv run --frozen pip-audit",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel() // nothing on PATH: gated options must still hold
			root := fixture(t, c.files)
			for _, p := range c.exec {
				if err := os.Chmod(filepath.Join(root, p), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			r, _ := recognised(t, root, c.key)
			if got := Suggest(r); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("Suggest = %q,\nwant %q", got, c.want)
			}
		})
	}
}

// Setup runs where the lockfile is: a member's own, else the root's, so a
// workspace installs once at the root.
func TestSetupLine(t *testing.T) {
	t.Parallel()
	pkg := `{"scripts": {"test": "jest"}}`
	cases := []struct {
		name  string
		files map[string]string
		key   string
		want  config.Line
		ok    bool
	}{
		{"npm with a lockfile", map[string]string{"package.json": pkg, "package-lock.json": ""}, "node", config.Line{Run: "npm ci"}, true},
		{"npm without one doesn't write one", map[string]string{"package.json": pkg}, "node", config.Line{Run: "npm install --no-package-lock"}, true},
		{"yarn berry", map[string]string{"package.json": pkg, "yarn.lock": "", ".yarnrc.yml": ""}, "node", config.Line{Run: "yarn install --immutable"}, true},
		{"yarn 1", map[string]string{"package.json": pkg, "yarn.lock": ""}, "node", config.Line{Run: "yarn install --frozen-lockfile"}, true},
		{"bun", map[string]string{"package.json": pkg, "bun.lock": ""}, "node", config.Line{Run: "bun install --frozen-lockfile"}, true},
		{"a pnpm workspace member installs at the root", map[string]string{"package.json": pkg, "pnpm-lock.yaml": "", "pnpm-workspace.yaml": "", "web/package.json": pkg}, "node@web", config.Line{Run: "pnpm install --frozen-lockfile"}, true},
		{"an npm workspace member installs at the root", map[string]string{"package.json": `{"workspaces": ["web"]}`, "package-lock.json": "", "web/package.json": pkg}, "node@web", config.Line{Run: "npm ci"}, true},
		{"an npm workspace whose package.json doesn't parse", map[string]string{"package.json": `{"workspaces": ["web"], "scripts": 1}`, "package-lock.json": "", "web/package.json": pkg}, "node@web", config.Line{Run: "npm ci"}, true},
		{"a pnpm workspace without a root package.json", map[string]string{"pnpm-lock.yaml": "", "pnpm-workspace.yaml": "", "web/package.json": pkg}, "node@web", config.Line{Run: "pnpm install --frozen-lockfile"}, true},
		{"a folder beside a root that is no workspace installs in its folder", map[string]string{"package.json": pkg, "package-lock.json": "", "site/package.json": pkg}, "node@site", config.Line{Dir: "site", Run: "npm install --no-package-lock"}, true},
		{"yarn berry's .yarnrc.yml at the root", map[string]string{".yarnrc.yml": "", "app/package.json": pkg, "app/yarn.lock": ""}, "node@app", config.Line{Dir: "app", Run: "yarn install --immutable"}, true},
		{"a member with its own lockfile installs in its folder", map[string]string{"package.json": pkg, "pnpm-lock.yaml": "", "web/package.json": pkg, "web/package-lock.json": ""}, "node@web", config.Line{Dir: "web", Run: "npm ci"}, true},
		{"a member with no lockfile anywhere installs in its folder", map[string]string{"web/package.json": pkg}, "node@web", config.Line{Dir: "web", Run: "npm install --no-package-lock"}, true},
		{"a uv workspace member syncs at the root", map[string]string{"pyproject.toml": "[tool.uv.workspace]\nmembers = [\"api\"]\n", "uv.lock": "", "api/pyproject.toml": ""}, "python@api", config.Line{Run: "uv sync --frozen --all-packages"}, true},
		{"a python folder beside a root that is no workspace: none", map[string]string{"pyproject.toml": "", "uv.lock": "", "api/pyproject.toml": ""}, "python@api", config.Line{}, false},
		{"poetry", map[string]string{"pyproject.toml": "", "poetry.lock": ""}, "python", config.Line{Run: "poetry install --no-interaction"}, true},
		{"python without a lockfile: none", map[string]string{"pyproject.toml": ""}, "python", config.Line{}, false},
		{"composer", map[string]string{"composer.json": "{}", "composer.lock": ""}, "php", config.Line{Run: "composer install --no-interaction"}, true},
		{"go needs none", map[string]string{"go.mod": "module x\n"}, "go", config.Line{}, false},
		{"a Makefile setup target isn't offered", map[string]string{"go.mod": "module x\n", "Makefile": "setup:\n"}, "go", config.Line{}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r, _ := recognised(t, fixture(t, c.files), c.key)
			if got, ok := SetupLine(r); got != c.want || ok != c.ok {
				t.Fatalf("SetupLine = %q, %v; want %q, %v", got, ok, c.want, c.ok)
			}
		})
	}
}

func TestJustRecipes(t *testing.T) {
	t.Parallel()
	src := "x := \"a:b\"\nexport Y := '1'\n[private]\nbuild:\n\techo build:\n@quiet:\nwith-args a b='c:d': build\n  # not: a recipe\nset dotenv-load\nfmt-check:=bad\n"
	got := justRecipes(src)
	want := map[string]bool{"build": true, "quiet": true, "with-args": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("justRecipes = %v, want %v", got, want)
	}
}

func TestSuggestFromFacts(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		f    suggestFacts
		want Suggestions
	}{
		{"nothing", suggestFacts{}, Suggestions{}},
		{"make first", suggestFacts{
			targets:     map[string]bool{"test": true},
			recipes:     map[string]bool{"test": true},
			scriptFiles: map[string]bool{"test": true},
			cmds:        map[string]string{"test": "go test ./..."},
		}, Suggestions{"test": "make test"}},
		{"then just", suggestFacts{
			recipes:     map[string]bool{"test": true},
			scriptFiles: map[string]bool{"test": true},
			cmds:        map[string]string{"test": "go test ./..."},
		}, Suggestions{"test": "just test"}},
		{"then scripts/<slot>", suggestFacts{
			scriptFiles: map[string]bool{"test": true},
			cmds:        map[string]string{"test": "go test ./..."},
		}, Suggestions{"test": "./scripts/test"}},
		{"then the stack's command", suggestFacts{cmds: map[string]string{"lint": "npm run lint"}},
			Suggestions{"lint": "npm run lint"}},
		{"entry names in order", suggestFacts{targets: map[string]bool{"check": true, "test": true}},
			Suggestions{"test": "make test"}},
		{"fmt-check and vet together", suggestFacts{recipes: map[string]bool{"fmt-check": true, "vet": true}},
			Suggestions{"lint": "just fmt-check vet"}},
		{"a lint target before fmt-check and vet", suggestFacts{targets: map[string]bool{"lint": true, "fmt-check": true, "vet": true}},
			Suggestions{"lint": "make lint"}},
		{"vet alone", suggestFacts{targets: map[string]bool{"vet": true}},
			Suggestions{"lint": "make vet"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := suggest(c.f); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}
