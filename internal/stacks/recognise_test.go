package stacks

import (
	"reflect"
	"testing"
)

type cmds = map[string]string

// byKey leaves audit to TestRecogniseAudit.
func byKey(recs []Recognition) map[string]cmds {
	m := map[string]cmds{}
	for _, r := range recs {
		c := cmds{}
		for k, v := range own(r) {
			if k != "audit" {
				c[k] = v
			}
		}
		m[r.Key] = c
	}
	return m
}

// No audit where no standard tool runs (Yarn 1, bun, npm without a
// lockfile).
func TestRecogniseAudit(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		want  map[string]string // key → audit, "" for none
	}{
		{"go", map[string]string{"go.mod": ""}, map[string]string{"go": "govulncheck ./..."}},
		{"npm with a lockfile", map[string]string{"package.json": "{}", "package-lock.json": ""}, map[string]string{"node": "npm audit --audit-level=high"}},
		{"npm without a lockfile", map[string]string{"package.json": "{}"}, map[string]string{"node": ""}},
		{"pnpm", map[string]string{"package.json": "{}", "pnpm-lock.yaml": ""}, map[string]string{"node": "pnpm audit --audit-level high"}},
		{"yarn 2+", map[string]string{"package.json": "{}", "yarn.lock": "", ".yarnrc.yml": ""}, map[string]string{"node": "yarn npm audit --all --severity high"}},
		{"yarn 1", map[string]string{"package.json": "{}", "yarn.lock": ""}, map[string]string{"node": ""}},
		{"bun", map[string]string{"package.json": "{}", "bun.lock": ""}, map[string]string{"node": ""}},
		{"python uv", map[string]string{"pyproject.toml": "", "uv.lock": ""}, map[string]string{"python": "uv run --frozen pip-audit"}},
		{"make alone", map[string]string{"Makefile": "audit:\n"}, map[string]string{"make": "make audit"}},
		{"make beside go", map[string]string{"Makefile": "audit:\n", "go.mod": ""}, map[string]string{"make": "make audit", "go": "govulncheck ./..."}},
		{"a member's own yarn.lock beats the root's pnpm", map[string]string{"pnpm-lock.yaml": "", "web/package.json": "{}", "web/yarn.lock": "", "web/.yarnrc.yml": ""},
			map[string]string{"node@web": "yarn npm audit --all --severity high"}},
		{"a member with the root's .yarnrc.yml", map[string]string{".yarnrc.yml": "", "web/package.json": "{}", "web/yarn.lock": ""},
			map[string]string{"node@web": "yarn npm audit --all --severity high"}},
		{"make beside node without one", map[string]string{"Makefile": "audit:\n", "package.json": "{}"}, map[string]string{"make": "make audit", "node": ""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := map[string]string{}
			for _, r := range recognise(fixture(t, c.files), ignoring()) {
				got[r.Key] = own(r)["audit"]
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("audits %q, want %q", got, c.want)
			}
		})
	}
}

func TestRecogniseCommandsPerStack(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		want  map[string]cmds
	}{
		{"empty repo", map[string]string{"README": "x"}, map[string]cmds{}},
		{"go", map[string]string{"go.mod": "module x\n", "main.go": "package main\n"},
			map[string]cmds{"go": {"test": "go test ./...", "lint": "go vet ./..."}}},
		{"go with golangci", map[string]string{"go.mod": "module x\n", ".golangci.yml": ""},
			map[string]cmds{"go": {"test": "go test ./...", "lint": "golangci-lint run && go vet ./..."}}},
		{"npm scripts", map[string]string{"package.json": `{"scripts": {"test": "vitest run", "lint": "eslint .", "dev": "vite", "start": "node ."}}`},
			map[string]cmds{"node": {"test": "npm run test", "lint": "npm run lint"}}},
		{"npm: no watchers, no fixers, dev only as a fallback", map[string]string{"package.json": `{"scripts": {"test": "vitest", "lint": "eslint . --fix", "dev": "vite"}}`},
			map[string]cmds{"node": {}}},
		{"npm: jest --watch and -w are watchers", map[string]string{"package.json": `{"scripts": {"test": "jest --watch", "lint": "tsc -w"}}`},
			map[string]cmds{"node": {}}},
		{"npm default test script is no test", map[string]string{"package.json": `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1", "start": "node ."}}`},
			map[string]cmds{"node": {}}},
		{"package.json that isn't JSON isn't recognised", map[string]string{"package.json": `{`}, map[string]cmds{}},
		{"pnpm", map[string]string{"package.json": `{"scripts": {"test": "jest"}}`, "pnpm-lock.yaml": ""},
			map[string]cmds{"node": {"test": "pnpm run test"}}},
		{"yarn", map[string]string{"package.json": `{"scripts": {"lint": "eslint"}}`, "yarn.lock": ""},
			map[string]cmds{"node": {"lint": "yarn run lint"}}},
		{"gradle wrapper, application", map[string]string{"build.gradle.kts": "plugins { application }\n", "gradlew": "#!/bin/sh\n"},
			map[string]cmds{"gradle": {"test": "./gradlew test"}}},
		{"maven", map[string]string{"pom.xml": "<project/>"},
			map[string]cmds{"maven": {"test": "mvn test"}}},
		{"python uv pytest ruff", map[string]string{"pyproject.toml": "[tool.ruff]\n[tool.pytest.ini_options]\n", "uv.lock": ""},
			map[string]cmds{"python": {"test": "uv run --frozen pytest", "lint": "uv run --frozen ruff check ."}}},
		{"swift", map[string]string{"Package.swift": "// swift-tools-version:5.9\n", ".swiftlint.yml": ""},
			map[string]cmds{"swift": {"test": "swift test", "lint": "swiftlint"}}},
		// Each language stack gets its own commands, side by side.
		{"python and a tooling package.json: each its own", map[string]string{"pyproject.toml": "[project]\ndependencies = [\"pytest>=8\"]\n", "package.json": `{"scripts": {"test": "jest", "lint": "prettier --check ."}}`},
			map[string]cmds{"python": {"test": "pytest"}, "node": {"test": "npm run test", "lint": "npm run lint"}}},
		{"python and a lint-only package.json: node gives lint only", map[string]string{"pyproject.toml": "[project]\ndependencies = [\"pytest>=8\"]\n", "package.json": `{"scripts": {"lint": "prettier --check ."}}`},
			map[string]cmds{"python": {"test": "pytest"}, "node": {"lint": "npm run lint"}}},
		{"go and a frontend package.json: both tested", map[string]string{"go.mod": "module x\n", "package.json": `{"scripts": {"test": "vitest run", "lint": "eslint ."}}`},
			map[string]cmds{"go": {"test": "go test ./...", "lint": "go vet ./..."}, "node": {"test": "npm run test", "lint": "npm run lint"}}},
		{"go and a bare vitest: a watcher gives no test", map[string]string{"go.mod": "module x\n", "package.json": `{"scripts": {"dev": "vite", "test": "vitest"}}`},
			map[string]cmds{"go": {"test": "go test ./...", "lint": "go vet ./..."}, "node": {}}},
		{"makefile alone", map[string]string{"Makefile": ".PHONY: test lint\ntest:\n\tgo test ./...\nlint: vet\n\tgolangci-lint run\n"},
			map[string]cmds{"make": {"test": "make test", "lint": "make lint"}}},
		{"go and make: each its own", map[string]string{"go.mod": "module x\n", "Makefile": "test:\n\tgo test ./...\nlint:\n\tgolangci-lint run\n"},
			map[string]cmds{"go": {"test": "go test ./...", "lint": "go vet ./..."}, "make": {"test": "make test", "lint": "make lint"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := byKey(recogniseOn(fixture(t, c.files)))
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got  %v\nwant %v", got, c.want)
			}
		})
	}
}

func TestRecogniseKeysAndFiles(t *testing.T) {
	t.Parallel()
	recs := recogniseOn(fixture(t, map[string]string{
		"go.mod":       "module x\n",
		"package.json": `{"scripts": {"start": "node ."}}`,
		"Makefile":     "test:\n",
	}))
	var keys, files []string
	for _, r := range recs {
		keys = append(keys, r.Key)
		files = append(files, r.File)
	}
	if !reflect.DeepEqual(keys, []string{"go", "node", "make"}) || !reflect.DeepEqual(files, []string{"go.mod", "package.json", "Makefile"}) {
		t.Fatalf("keys %v, files %v", keys, files)
	}
}
