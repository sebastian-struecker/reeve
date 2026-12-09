package stacks

import (
	"reflect"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// counted counts ignored's calls.
func counted(ignored ignoredFunc) (ignoredFunc, *int) {
	calls := 0
	return func(root string, paths []string) (map[string]bool, error) {
		calls++
		return ignored(root, paths)
	}, &calls
}

func keys(recs []Recognition) []string {
	var out []string
	for _, r := range recs {
		out = append(out, r.Key)
	}
	return out
}

func TestRecogniseSubfolders(t *testing.T) {
	t.Parallel()
	ign, calls := counted(ignoring("dist"))
	pkg := `{"scripts": {"test": "jest"}}`
	recs := recognise(fixture(t, map[string]string{
		"go.mod":                 "module x\n",
		"web/package.json":       pkg,
		"api/go.mod":             "module y\n",
		"api/Dockerfile":         "FROM scratch\n",
		".hidden/package.json":   pkg,
		"node_modules/x/go.mod":  "module z\n",
		"node_modules/go.mod":    "module z\n",
		"vendor/go.mod":          "module z\n",
		"testdata/go.mod":        "module z\n",
		"buildSrc/build.gradle":  "",
		"dist/package.json":      pkg,
		"bad name/package.json":  pkg,
		"deep/er/package.json":   pkg,
		"web/sub/go.mod":         "module z\n",
		"a_b.c-d/pyproject.toml": "[tool.pytest]\n",
	}), ign)
	want := []string{"go", "python@a_b.c-d", "go@api", "docker@api", "node@web"}
	if got := keys(recs); !reflect.DeepEqual(got, want) {
		t.Fatalf("keys %v, want %v", got, want)
	}
	if *calls != 1 {
		t.Fatalf("%d git calls, want 1", *calls)
	}
	web := recs[4]
	if web.Dir != "web" || web.File != "web/package.json" || own(web)["test"] != "npm run test" {
		t.Fatalf("node@web: %+v", web)
	}
}

func TestRecogniseNoSubfoldersNoGit(t *testing.T) {
	t.Parallel()
	ign, calls := counted(ignoring())
	recognise(fixture(t, map[string]string{"go.mod": "module x\n", ".git/x": ""}), ign)
	if *calls != 0 {
		t.Fatalf("%d git calls without a candidate folder", *calls)
	}
}

// A folder matching an ignore pattern still counts while it holds tracked
// files.
func TestRecogniseLocationsWithGit(t *testing.T) {
	testenv.Integration(t) // git check-ignore
	t.Parallel()
	files := map[string]string{
		"go.mod":            "module x\n",
		"web/package.json":  `{}`,
		"dist/package.json": `{}`,
		".gitignore":        "web/\ndist/\n",
	}
	dir := fixture(t, files)
	if got := keys(Recognise(dir)); !reflect.DeepEqual(got, []string{"go"}) {
		t.Fatalf("outside git: %v", got)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", ".gitignore", "go.mod"}, {"add", "-f", "web/package.json"}} {
		testenv.Git(t, dir, args...)
	}
	if got := keys(Recognise(dir)); !reflect.DeepEqual(got, []string{"go", "node@web"}) {
		t.Fatalf("in git: %v", got)
	}
}

// A path value found at the root works from the location.
func TestRecogniseLookupAtRoot(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		key   string
		want  cmds
	}{
		{"a member uses the root's pnpm", map[string]string{"pnpm-lock.yaml": "", "web/package.json": `{"scripts": {"test": "jest"}}`},
			"node@web", cmds{"test": "pnpm run test"}},
		{"the location's own lockfile comes first", map[string]string{"pnpm-lock.yaml": "", "web/yarn.lock": "", "web/package.json": `{"scripts": {"test": "jest"}}`},
			"node@web", cmds{"test": "yarn run test"}},
		{"a member's own poetry.lock beats the root's uv.lock", map[string]string{"uv.lock": "", "svc/poetry.lock": "", "svc/pyproject.toml": "[tool.mypy]\n"},
			"python@svc", cmds{"lint": "poetry run mypy ."}},
		{"a uv member uses the root's uv.lock", map[string]string{"uv.lock": "", "svc/pyproject.toml": "[tool.pytest]\n[tool.mypy]\n"},
			"python@svc", cmds{"test": "uv run --frozen pytest", "lint": "uv run --frozen mypy ."}},
		{"a root gradlew becomes ../gradlew", map[string]string{"gradlew": "", "app/build.gradle.kts": "plugins { application; id(\"io.gitlab.arturbosch.detekt\") }\n"},
			"gradle@app", cmds{"test": "../gradlew test", "lint": "../gradlew detekt"}},
		{"the location's own gradlew stays ./gradlew", map[string]string{"gradlew": "", "app/gradlew": "", "app/build.gradle.kts": ""},
			"gradle@app", cmds{"test": "./gradlew test"}},
		{"values without ./ aren't rewritten", map[string]string{"app/build.gradle": ""},
			"gradle@app", cmds{"test": "gradle test"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var got cmds
			recs := recognise(fixture(t, c.files), ignoring())
			for _, r := range recs {
				if r.Key == c.key {
					got = byKey([]Recognition{r})[r.Key]
				}
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("%s: got %v, want %v", c.key, got, c.want)
			}
		})
	}
}

func TestValidLocation(t *testing.T) {
	t.Parallel()
	for dir, want := range map[string]bool{
		"web": true, "a_b.c-d": true, "API2": true,
		"": false, ".web": false, "a/b": false, "..": false, "../x": false, "a b": false,
		"node_modules": false, "vendor": false, "testdata": false, "buildSrc": false,
	} {
		if got := validLocation(dir); got != want {
			t.Errorf("validLocation(%q) = %v", dir, got)
		}
	}
}
