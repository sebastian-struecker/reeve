package gitx

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestParseIgnoreInfo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, in string
		want     *IgnoreMatch
	}{
		{"a .gitignore line", ".gitignore:3:*.log", &IgnoreMatch{".gitignore", 3, "*.log"}},
		{"colons in the source and the pattern", "/a:b/exclude:12:!keep:me", &IgnoreMatch{"/a:b/exclude", 12, "!keep:me"}},
		{"info/exclude", ".git/info/exclude:1:.claude", &IgnoreMatch{".git/info/exclude", 1, ".claude"}},
		{"no line number", "garbage", nil},
		{"a line number too big", "a:99999999999999999999:x", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := parseIgnoreInfo(c.in); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestParseCheckIgnore(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, out string
		ignored   bool
		match     *IgnoreMatch
		err       string
	}{
		{"no match", "::\tx.txt\n", false, nil, ""},
		{"no output", "", false, nil, ""},
		{"a pattern ignores", ".gitignore:3:*.log\tx.log\n", true, &IgnoreMatch{".gitignore", 3, "*.log"}, ""},
		{"a negation keeps", ".gitignore:4:!keep.log\tkeep.log\n", false, &IgnoreMatch{".gitignore", 4, "!keep.log"}, ""},
		{"output reeve can't read", "garbage\tx\n", false, nil, "unexpected output"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ignored, m, err := parseCheckIgnore([]byte(c.out))
			if ignored != c.ignored || !reflect.DeepEqual(m, c.match) ||
				(err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) {
				t.Errorf("got %v %+v %v", ignored, m, err)
			}
		})
	}
}

// Boundary: check-ignore --stdin and the index.
func TestIgnored(t *testing.T) {
	testenv.Integration(t)
	dir := testenv.Repo(t, map[string]string{".gitignore": "build/\ndist\nweb\n"})
	for _, f := range []string{"build/a", "dist/a", "web/a", "other/a"} {
		testenv.Write(t, filepath.Join(dir, f), "")
	}
	git(t, dir, "add", "-f", "web/a", "other")
	got, err := Ignored(dir, []string{"build", "dist", "web", "other", "missing"})
	if err != nil {
		t.Fatal(err)
	}
	// web matches a pattern but holds a tracked file.
	if want := map[string]bool{"build": true, "dist": true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got, err := Ignored(dir, []string{"other"}); err != nil || len(got) != 0 {
		t.Fatalf("none ignored: %v, %v", got, err)
	}
	if _, err := Ignored(t.TempDir(), []string{"x"}); err == nil {
		t.Fatal("no error outside a repo")
	}
}

// Boundary: check-ignore -v, with and without info/exclude.
func TestCheckIgnore(t *testing.T) {
	testenv.Integration(t)
	dir := testenv.Repo(t, map[string]string{".gitignore": "*.log\n!keep.log\n"})
	testenv.Write(t, filepath.Join(dir, ".git", "info", "exclude"), "secret\n")
	for _, c := range []struct {
		path     string
		ignored  bool
		pattern  string
		repoOnly bool // the same answer from CheckIgnoreRepoFiles
	}{
		{"x.log", true, "*.log", true},
		{"keep.log", false, "!keep.log", true},
		{"README", false, "", true},
		{"secret", true, "secret", false},
	} {
		ignored, m, err := CheckIgnore(dir, c.path)
		if err != nil || ignored != c.ignored || (m == nil) != (c.pattern == "") || (m != nil && m.Pattern != c.pattern) {
			t.Errorf("CheckIgnore(%s) = %v %+v %v", c.path, ignored, m, err)
		}
		repoIgnored, _, err := CheckIgnoreRepoFiles(dir, c.path)
		if err != nil || (repoIgnored == ignored) != c.repoOnly {
			t.Errorf("CheckIgnoreRepoFiles(%s) = %v %v", c.path, repoIgnored, err)
		}
	}
}
