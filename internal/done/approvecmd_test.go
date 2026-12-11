package done

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: git, for the repo and its current branch, and the files under
// .git/reeve/ that reeve approve reads and writes.
func TestApproveCommand(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	w := mustWork(t, dir)
	tip := testenv.Git(t, dir, "rev-parse", "HEAD")
	if err := writePending(w, "feature/x", pendingFile{Head: "old", Items: allItems(oneAsk, nil, nil)}); err != nil {
		t.Fatal(err)
	}
	approve0 := func() error {
		_, err := Approve(ApproveOptions{Dir: dir, Stdin: strings.NewReader("y\n"), Stdout: &bytes.Buffer{}, TTY: true, Now: newFakeClock().now})
		return err
	}
	if err := approve0(); err == nil || !strings.Contains(err.Error(), "but the branch is at") {
		t.Fatalf("a pending file from another commit: %v", err)
	}
	if err := writePending(w, "feature/x", pendingFile{Head: tip, Items: allItems(oneAsk, []string{"a_test.go"}, nil)}); err != nil {
		t.Fatal(err)
	}
	approve := func(o ApproveOptions) (int, string, error) {
		var out bytes.Buffer
		o.Stdout, o.Now = &out, newFakeClock().now
		if o.Stdin == nil {
			o.Stdin = strings.NewReader("")
		}
		code, err := Approve(o)
		return code, out.String(), err
	}

	if _, _, err := approve(ApproveOptions{Dir: dir}); !errors.Is(err, errNoTerminal) {
		t.Errorf("no terminal: %v", err)
	}
	code, out, err := approve(ApproveOptions{Dir: dir, TTY: true, Stdin: strings.NewReader("n\n")})
	if code != ExitFail || err != nil || !strings.Contains(out, "Not approved") {
		t.Errorf("no: %d %v\n%s", code, err, out)
	}
	if got, _ := w.LoadApprovals("feature/x"); got != nil {
		t.Fatalf("a no kept %+v", got)
	}

	// From main, naming the branch.
	testenv.Git(t, dir, "checkout", "-q", "main")
	if _, _, err := approve(ApproveOptions{Dir: dir, TTY: true}); err == nil || !strings.Contains(err.Error(), "reeve approve <branch>") {
		t.Errorf("on main, no branch: %v", err)
	}
	code, out, err = approve(ApproveOptions{Dir: dir, Branch: "feature/x", TTY: true, Stdin: strings.NewReader("y\n")})
	want := "Approve the change to Makefile and deleting 1 test file on feature/x? [y/N] "
	if code != ExitOK || err != nil || !strings.Contains(out, want) || !strings.Contains(out, "Approved 2 items.") {
		t.Fatalf("yes: %d %v\n%s", code, err, out)
	}
	if got, _ := w.LoadApprovals("feature/x"); len(got) != 2 || got[0].When != "2026-01-02 03:04" {
		t.Errorf("approvals %+v", got)
	}
	if code, out, err = approve(ApproveOptions{Dir: dir, Branch: "feature/x"}); code != ExitOK || err != nil || out != "Nothing on feature/x waits for your approval.\n" {
		t.Errorf("again: %d %v %q", code, err, out)
	}
}

// Boundary: main's files read with git. A test file main has can be
// approved before the agent deletes it; anything else is refused.
func TestApproveTestDeletes(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir := testenv.Repo(t, map[string]string{
		config.ConfigPath: config.VersionLine() + "providers: [claude]\nreviewers: []\ntests: ['**/*_test.go']\n",
		"a_test.go":       "package a\n",
		"a.go":            "package a\n",
		"x/b_test.go":     "package x\n",
		"x/c_test.go":     "package x\n",
	})
	testenv.Git(t, dir, "branch", "fix/y")
	approveIn := func(in string, paths ...string) (int, string, error) {
		var out bytes.Buffer
		code, err := Approve(ApproveOptions{Dir: in, Branch: "fix/y", TestDeletes: paths, TTY: true,
			Stdin: strings.NewReader("y\n"), Stdout: &out, Now: newFakeClock().now})
		return code, out.String(), err
	}
	approve := func(paths ...string) (int, string, error) { return approveIn(dir, paths...) }
	for _, tc := range []struct{ path, err string }{
		{"a.go", "isn't a test file by main's tests: globs"},
		{"gone_test.go", "isn't a test file on main, nor a folder or glob"},
	} {
		if _, _, err := approve(tc.path); err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%s: %v", tc.path, err)
		}
	}
	code, out, err := approve("./a_test.go")
	if code != ExitOK || err != nil || !strings.Contains(out, "Test files main has that fix/y may delete") ||
		!strings.Contains(out, "Approve deleting 1 test file on fix/y? [y/N]") {
		t.Fatalf("%d %v\n%s", code, err, out)
	}
	approved, _ := mustWork(t, dir).LoadApprovals("fix/y")
	if len(approved) != 1 || approved[0].Key != state.TestDeleteKey("a_test.go", []byte("package a\n")) {
		t.Errorf("approvals %+v", approved)
	}
	if _, out, _ = approve("a_test.go"); !strings.Contains(out, "Nothing on fix/y waits") {
		t.Errorf("again: %s", out)
	}
	// A path is read from where reeve approve runs, as a shell would.
	if code, out, err = approveIn(filepath.Join(dir, "x"), "b_test.go"); code != ExitOK || err != nil || !strings.Contains(out, "x/b_test.go") {
		t.Errorf("from x/: %d %v\n%s", code, err, out)
	}
	// A folder or a glob approves every test file it holds in one go.
	if code, out, err = approve("x/*_test.go"); code != ExitOK || err != nil || !strings.Contains(out, "x/c_test.go") ||
		strings.Contains(out, "x/b_test.go") || !strings.Contains(out, "Approved 1 item.") {
		t.Errorf("glob: %d %v\n%s", code, err, out)
	}
	if _, out, _ = approve("x"); !strings.Contains(out, "Nothing on fix/y waits") {
		t.Errorf("folder, all approved: %s", out)
	}
}

func TestTestsUnder(t *testing.T) {
	t.Parallel()
	files := []string{"a.go", "a_test.go", "x/b_test.go", "x/c_test.go", "x/y/d_test.go", "docs/readme.md", "app/[id]/e_test.go"}
	isTest := func(f string) bool { return strings.HasSuffix(f, "_test.go") }
	for _, tc := range []struct {
		name    string
		targets []string
		want    []string
		err     string
	}{
		{"a file", []string{"a_test.go"}, []string{"a_test.go"}, ""},
		{"a folder", []string{"x"}, []string{"x/b_test.go", "x/c_test.go", "x/y/d_test.go"}, ""},
		{"a glob", []string{"x/*_test.go"}, []string{"x/b_test.go", "x/c_test.go"}, ""},
		{"each once", []string{"x/y", "x"}, []string{"x/y/d_test.go", "x/b_test.go", "x/c_test.go"}, ""},
		{"brackets in a file's name", []string{"app/[id]/e_test.go"}, []string{"app/[id]/e_test.go"}, ""},
		{"brackets in a folder's name", []string{"app/[id]"}, []string{"app/[id]/e_test.go"}, ""},
		{"escaped brackets in a glob", []string{`app/\[id\]/*_test.go`}, []string{"app/[id]/e_test.go"}, ""},
		{"the whole repo", []string{"."}, []string{"a_test.go", "x/b_test.go", "x/c_test.go", "x/y/d_test.go", "app/[id]/e_test.go"}, ""},
		{"a bad glob", []string{"x/["}, nil, "isn't a valid glob"},
		{"not a test", []string{"a.go"}, nil, "isn't a test file by main's tests: globs"},
		{"a folder without tests", []string{"docs"}, nil, "nor a folder or glob that holds one"},
		{"nothing there", []string{"gone_test.go"}, nil, "nor a folder or glob that holds one"},
	} {
		got, err := testsUnder(files, tc.targets, isTest)
		if !slices.Equal(got, tc.want) || (err == nil) != (tc.err == "") || (err != nil && !strings.Contains(err.Error(), tc.err)) {
			t.Errorf("%s: %q %v", tc.name, got, err)
		}
	}
}

func TestRepoPaths(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		typed []typedPath
		want  []string
		err   bool
	}{
		{"in the repo", []typedPath{{abs: "/r/a_test.go"}, {abs: "/r/x/b_test.go"}}, []string{"a_test.go", "x/b_test.go"}, false},
		{"each once", []typedPath{{abs: "/r/a_test.go"}, {abs: "/r/a_test.go"}}, []string{"a_test.go"}, false},
		{"outside", []typedPath{{abs: "/other/a_test.go"}}, nil, true},
		{"the root", []typedPath{{abs: "/r"}}, []string{"."}, false},
		{"a sibling with the root's prefix", []typedPath{{abs: "/rr/a_test.go"}}, nil, true},
		{"a glob", []typedPath{{abs: "/r/x", glob: "*_test.go"}}, []string{"x/*_test.go"}, false},
		{"a glob at the root", []typedPath{{abs: "/r", glob: "*_test.go"}}, []string{"*_test.go"}, false},
		{"a glob's folder stays literal", []typedPath{{abs: "/r/app/[id]", glob: "*.test.ts"}}, []string{`app/\[id\]/*.test.ts`}, false},
		{"a folder's name that isn't UTF-8", []typedPath{{abs: "/r/\xff[1]", glob: "*"}}, []string{"\xff\\[1\\]/*"}, false},
	} {
		got, err := repoPaths("/r", tc.typed)
		if (err != nil) != tc.err || !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v %v", tc.name, got, err)
		}
	}
}

// Boundary: symlinks on the file system. A glob's folders resolve up to its
// first pattern, as a file's do, so a checkout reached by a link still matches.
func TestAbsPaths(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	base := fsx.Real(t.TempDir())
	dst := filepath.Join(base, "real")
	if err := os.MkdirAll(filepath.Join(dst, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(dst, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("x", filepath.Join(dst, "l_test.go")); err != nil {
		t.Fatal(err)
	}
	// A glob character in the folder reeve runs in is part of a name.
	odd := filepath.Join(base, "p[1]")
	if err := os.MkdirAll(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dst, filepath.Join(odd, "link")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, dir, typed, want string
	}{
		{"a file", link, "a_test.go", "a_test.go"},
		{"a linked test file keeps its name", link, "l_test.go", "l_test.go"},
		{"a glob", link, "x/*_test.go", "x/*_test.go"},
		{"a glob below a pattern", link, "x/**/b/*.go", "x/**/b/*.go"},
		{"a folder that is gone", link, "app/[id]/c.test.ts", "app/[id]/c.test.ts"},
		{"escaped brackets stay escaped", link, `app/\[id\]/*.test.ts`, `app/\[id\]/*.test.ts`},
		{"the root, from a link", link, ".", "."},
		{"the root, from below", filepath.Join(link, "x"), "..", "."},
		{"a glob under p[1]", filepath.Join(odd, "link"), "x/*_test.go", "x/*_test.go"},
		{"a file under p[1]", filepath.Join(odd, "link"), "a_test.go", "a_test.go"},
	} {
		got, err := repoPaths(dst, absPaths(tc.dir, []string{tc.typed}))
		if err != nil || !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s: %q %v", tc.name, got, err)
		}
	}
}
