package stacks

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// The binary embeds exactly the folders in stacks/.
func TestShippedStacks(t *testing.T) {
	t.Parallel()
	disk, err := Load(os.DirFS("../../stacks"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("../../stacks")
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	var ids, embedded []string
	for _, s := range disk {
		ids = append(ids, s.ID)
	}
	for _, s := range All() {
		embedded = append(embedded, s.ID)
	}
	slices.Sort(dirs)
	sorted := slices.Sorted(slices.Values(ids))
	if !slices.Equal(sorted, dirs) {
		t.Errorf("folders %v, but stacks %v: each folder needs a %s", dirs, sorted, FileName)
	}
	if !slices.Equal(ids, embedded) {
		t.Errorf("embedded %v, on disk %v", embedded, ids)
	}
	want := []string{"go", "gradle", "maven", "python", "swift", "node", "make", "docker", "ruby", "rust", "php"}
	if !slices.Equal(ids, want) {
		t.Errorf("order %v, want %v", ids, want)
	}
}

func TestReadmeDocumentsEveryKey(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../stacks/README.md")
	if err != nil {
		t.Fatal(err)
	}
	keys := slices.Clone(optionKeys)
	st := reflect.TypeFor[Stack]()
	for i := range st.NumField() {
		if k := st.Field(i).Tag.Get("yaml"); k != "" && k != "-" {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		if !strings.Contains(string(data), "| `"+k+"` |") {
			t.Errorf("stacks/README.md has no row for `%s`", k)
		}
	}
}

func TestLoadRejects(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, yaml, err string }{
		{"unknown stack key", "name: X\norder: 1\nfile: [a]\n", "field file not found"},
		{"unknown option key", "name: X\norder: 1\ndetect: a\ntest:\n  - {cmd: x, fiel: a}\n", `unknown key "fiel"`},
		{"no name", "order: 1\n", "name is missing"},
		{"no order", "name: X\n", "order must be"},
		{"commands without detect", "name: X\norder: 1\ntest: x\n", "detect is missing"},
		{"test globs without detect", "name: X\norder: 1\ntests: ['**/*_test.x']\n", "detect is missing: tests needs it"},
		{"unknown placeholder", "name: X\norder: 1\ndetect: a\ntest: \"{runner}x\"\n", "unknown placeholder {runner}"},
		{"eval placeholder", "name: X\norder: 1\ndetect: a\ntest: \"x {eval}\"\n", "unknown placeholder {eval}"},
		{"option without cmd", "name: X\norder: 1\ndetect: a\ntest:\n  - {file: a}\n", "test[0]: needs cmd"},
		{"var without value", "name: X\norder: 1\ndetect: a\nvars:\n  v:\n    - {file: a}\n", "vars.v[0]: needs value"},
		{"bad regexp", "name: X\norder: 1\ndetect: a\ntest:\n  - {matches: '(', cmd: x}\n", "matches:"},
		{"script without reads", "name: X\norder: 1\ndetect: a\ntest:\n  - {script: test, cmd: x}\n", "script needs reads: package-json"},
		{"target without reads", "name: X\norder: 1\ndetect: a\ntest:\n  - {target: test, cmd: x}\n", "target needs reads: makefile"},
		{"unknown reader", "name: X\norder: 1\ndetect: a\nreads: toml\n", "reads:"},
		{"placeholder in a value", "name: X\norder: 1\ndetect: a\nvars:\n  v:\n    - {value: \"{pm} x\"}\n", "unknown placeholder {pm}"},
		{"a var as a plain string", "name: X\norder: 1\ndetect: a\nvars:\n  v: x\n", "write a list of options"},
		{"a workspace option without a condition", "name: X\norder: 1\ndetect: a\nworkspace:\n  - {}\n", "workspace[0]: no condition"},
		{"a workspace option with a cmd", "name: X\norder: 1\ndetect: a\nworkspace:\n  - {file: a, cmd: x}\n", "workspace[0]: cmd doesn't belong here"},
		{"empty file", "", "empty file"},
		{"an unknown reader", "name: X\norder: 1\ndetect: a\nreads: cargo-toml\n", `reads: "cargo-toml" is not package-json`},
		{"a test pattern matching every file", "name: X\norder: 1\ntests: ['**']\n", `tests: "**" matches nearly every file`},
		{"a test pattern that isn't a glob", "name: X\norder: 1\ntests: ['[']\n", `tests: "[" is not a valid glob`},
		{"a rebuilt path", "name: X\norder: 1\nrebuilt: [vendor/bundle]\n", `rebuilt: "vendor/bundle" is not a folder name`},
		{"a rebuilt glob", "name: X\norder: 1\nrebuilt: ['*']\n", `rebuilt: "*" is not a folder name`},
		{"a rebuilt parent", "name: X\norder: 1\nrebuilt: [..]\n", `rebuilt: ".." is not a folder name`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(fstest.MapFS{"x/stack.yaml": {Data: []byte(c.yaml)}})
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Fatalf("err = %v, want %q", err, c.err)
			}
		})
	}
	_, err := Load(fstest.MapFS{"Go_X/stack.yaml": {Data: []byte("name: X\norder: 1\n")}})
	if err == nil || !strings.Contains(err.Error(), `folder name "Go_X": use lowercase letters`) {
		t.Fatalf("bad folder name: err = %v", err)
	}
	_, err = Load(fstest.MapFS{
		"a/stack.yaml": {Data: []byte("name: A\norder: 1\n")},
		"b/stack.yaml": {Data: []byte("name: B\norder: 1\n")},
	})
	if err == nil || !strings.Contains(err.Error(), "order 1 is also stack a's") {
		t.Fatalf("duplicate order: err = %v", err)
	}
}
