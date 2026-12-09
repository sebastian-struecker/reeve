package stacks

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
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
