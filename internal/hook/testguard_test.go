package hook

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// testFacts is a repo whose main has Go and Node tests.
func testFacts(t *testing.T, cfg string) *memFacts {
	t.Helper()
	f := newFacts(t, cfg)
	f.mainFiles = []string{"go.mod", "main.go", "main_test.go", "x/x.go", "x/x_test.go", "web/app.test.ts", "web/app.ts", "e2e/login.sh", "app/[id]/page.test.ts", "u/ü_test.go"}
	for _, d := range []string{"x", "web", "e2e", "empty", "app", "app/[id]", "u"} {
		f.dirs[filepath.Join(root, d)] = true
	}
	return f
}

func TestTestGuardBash(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		cmd  string
		deny bool
	}{
		{"rm main_test.go", true},
		{"rm -rf x", true},
		{"rm x/*_test.go", true},
		{"rm web/app.test.ts", true},
		{"unlink x/x_test.go", true},
		{"find x -name '*_test.go' -delete", true},
		{"git rm -q main_test.go", true},
		{"git -C x rm x_test.go", true},
		{"cd x && rm x_test.go", true},
		{"mv main_test.go old.go.txt", true},
		{"git mv x/x_test.go x/x_old.go", true},
		{"mv x/x_test.go /tmp/", true},
		{"mv x/x_test.go x/y_test.go", false}, // a test to a test
		{"mv x/x_test.go empty/", false},      // into a folder, still a test
		{"mv main_tes?.go main.go.bak", true},
		{"mv x/x_tes[t].go x/old.go", true},
		{"find x -name '*_test.go' -exec rm {} +", true},
		{"find x -name '*_test.go' -exec grep -l a {} +", false},
		{"mv x empty/x", false}, // the folder keeps its tests' names
		{"git rm --cached main_test.go", false},
		{"rm main.go", false},
		{"rm -rf empty", false},
		{"rm e2e/login.sh", false}, // not a test by any stack
		{"echo x > main_test.go", false},
		{"sed -i 's/a/b/' main_test.go", false},
		{"rm new_test.go", false}, // not on main
		// Quoted, brackets are part of the name, as in Next.js routes.
		{"rm 'app/[id]/page.test.ts'", true},
		{"rm -rf 'app/[id]'", true},
		{"git mv 'app/[id]/page.test.ts' 'app/[id]/page.ts'", true},
		{"mv 'app/[id]' 'lib/[id]'", false}, // the folder keeps its tests' names
		{"rm 'app/[id]'/*.test.ts", true},   // quoted in part: the rest still globs
		{"rm -rf 'app/[id]'/*", true},
		{`rm "app/[id]/"*`, true},
		{`rm app/\[id\]/*.test.ts`, true},
		{"rm u/ü_test.go", true},            // not ASCII
		{"rm main_test.go\necho $('", true}, // bash runs line 1 before it fails on line 2
		{"rm main_test.go; env -u", true},
		{"sudo -iu root rm main_test.go", true},
		{"rm main_test.go\nexec -a", true},
		{`rm "u/ü_test.go"`, true},
		{`rm u/\ü_test.go`, true},
	} {
		t.Run(c.cmd, func(t *testing.T) {
			t.Parallel()
			out := testFacts(t, goodConfig).pre(bashPayload(t, root, c.cmd))
			if denied(out) != c.deny {
				t.Errorf("denied=%v, want %v (%+v)", denied(out), c.deny, out)
			}
			if c.deny && denied(out) && !strings.Contains(out.Deny, "is a test file on main") {
				t.Errorf("reason %q", out.Deny)
			}
		})
	}
}

// Without tests: globs on main nothing is a test file, and git isn't asked.
func TestTestGuardNeedsTests(t *testing.T) {
	t.Parallel()
	f := testFacts(t, config.VersionLine()+"providers: [claude]\n")
	if out := f.pre(bashPayload(t, root, "rm main_test.go")); out != nil || f.testAsks != 0 {
		t.Fatalf("got %+v, %d lists", out, f.testAsks)
	}
}

// A deletion the human approved beforehand goes through; one of several
// files still blocks the rest, and the reason says how to approve.
func TestTestGuardLetsApprovedDeletes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cmd  string
		deny string // the file named, "" for none
	}{
		{"rm main_test.go", ""},
		{"git rm -q main_test.go", ""},
		{"rm x/x_test.go", "x/x_test.go"},
		{"rm main_test.go x/x_test.go", "x/x_test.go"},
		{"rm -rf x", "x"},
	} {
		f := testFacts(t, goodConfig)
		f.approved = map[string]bool{"main_test.go": true}
		out := f.pre(bashPayload(t, root, tc.cmd))
		switch {
		case tc.deny == "" && denied(out):
			t.Errorf("%s: denied %q", tc.cmd, out.Deny)
		case tc.deny != "" && (!denied(out) || !strings.Contains(out.Deny, "`reeve approve --test-delete "+tc.deny+" feature/x`")):
			t.Errorf("%s: %+v", tc.cmd, out)
		}
	}
}

func TestTestGuardFollowsApprovals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		approvals string
		deny      bool
	}{
		{"", true},
		{"approvals: ask\n", true},
		{"approvals: off\n", false},
	} {
		t.Run(tc.approvals, func(t *testing.T) {
			t.Parallel()
			out := testFacts(t, goodConfig+tc.approvals).pre(bashPayload(t, root, "rm main_test.go"))
			if denied(out) != tc.deny {
				t.Errorf("denied=%v, want %v (%+v)", denied(out), tc.deny, out)
			}
		})
	}
}

func TestTestGuardListsMainOnlyNearATest(t *testing.T) {
	t.Parallel()
	f := testFacts(t, goodConfig)
	f.pre(bashPayload(t, root, "rm main.go build.log"))
	if f.testAsks != 0 {
		t.Fatalf("main's files listed %d times for plain non-test paths", f.testAsks)
	}
	f.pre(bashPayload(t, root, "rm -rf x"))
	if f.testAsks != 1 {
		t.Fatalf("main's files listed %d times for a folder", f.testAsks)
	}
}

func TestCmdDeletes(t *testing.T) {
	t.Parallel()
	isDir := func(p string) bool { return p == "/d/into" }
	for _, c := range []struct {
		words []string
		want  []gone
	}{
		{[]string{"rm", "-f", "a", "b"}, []gone{{from: "a"}, {from: "b"}}},
		{[]string{"rmdir", "d"}, []gone{{from: "d"}}},
		{[]string{"shred", "-u", "a"}, []gone{{from: "a"}}},
		{[]string{"find", "x", "-name", "*.go", "-delete"}, []gone{{from: "x"}}},
		{[]string{"find", "x", "-name", "*.go"}, nil},
		{[]string{"mv", "a", "b"}, []gone{{from: "a", to: "b"}}},
		{[]string{"mv", "a", "into"}, []gone{{from: "a", to: "into", into: true}}},
		{[]string{"mv", "a", "b", "c"}, []gone{{from: "a", to: "c", into: true}, {from: "b", to: "c", into: true}}},
		{[]string{"mv", "-t", "dst", "a"}, []gone{{from: "a", to: "dst", into: true}}},
		{[]string{"git", "mv", "a", "b"}, []gone{{from: "a", to: "b"}}},
		{[]string{"find", "x", "-name", "*_test.go", "-exec", "rm", "{}", "+"}, []gone{{from: "x"}}},
		{[]string{"find", "x", "-name", "*_test.go", "-exec", "grep", "a", "{}", "+"}, nil},
		{[]string{"git", "rm", "-r", "a"}, []gone{{from: "a"}}},
		{[]string{"git", "rm", "--cached", "a"}, nil},
		{[]string{"cp", "a", "b"}, nil},
		{[]string{"tee", "a"}, nil},
	} {
		if got := cmdDeletes("/d", Cmd{Words: c.words}, isDir); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: got %v, want %v", c.words, got, c.want)
		}
	}
}

func TestMovedTo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		g          gone
		file, want string
	}{
		{gone{from: "a_test.go"}, "a_test.go", ""},
		{gone{from: "a_test.go", to: "b.go"}, "a_test.go", "b.go"},
		{gone{from: "x", to: "y"}, "x/a_test.go", "y/a_test.go"},
		{gone{from: "x", to: "y", into: true}, "x/a_test.go", "y/x/a_test.go"},
		{gone{from: "a_test.go", to: "y", into: true}, "a_test.go", "y/a_test.go"},
		{gone{from: "x/*_test.go", to: "y", into: true}, "x/a_test.go", "y/a_test.go"},
		{gone{from: "main_tes?.go", to: "main.go.bak"}, "main_test.go", "main.go.bak"},
		{gone{from: "app/[id]", to: "lib/[id]", literal: true}, "app/[id]/a.test.ts", "lib/[id]/a.test.ts"},
		{gone{from: "app/[id]/a.test.ts", to: "b.ts", literal: true}, "app/[id]/a.test.ts", "b.ts"},
	} {
		if got := movedTo(c.g, c.file); got != c.want {
			t.Errorf("%v %s: got %q, want %q", c.g, c.file, got, c.want)
		}
	}
}

// Boundary: main's test files read with git once per main commit, then from
// .git/reeve/main-tests.json.
func TestTestFileListCached(t *testing.T) {
	testenv.Integration(t)
	repo := newRepo(t, map[string]string{
		".reeve/config.yaml": goodConfig,
		"a_test.go":          "package a\n",
		"x/b_test.go":        "package x\n",
	})
	git(t, repo, "checkout", "-q", "-b", "feature/x")
	write(t, filepath.Join(repo, "new_test.go"), "package a\n")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "new test")
	rm := func(rel string) *event.Result {
		return run(PreToolUse, bashPayload(t, repo, "rm "+rel))
	}
	if !denied(rm("a_test.go")) {
		t.Fatal("first call not denied")
	}
	// Approved as main has it: allowed; main changing the file asks again.
	w, err := state.Open(repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.SaveApprovals("feature/x", []state.Approval{{Key: state.TestDeleteKey("a_test.go", []byte("package a\n"))}}); err != nil {
		t.Fatal(err)
	}
	if out := rm("a_test.go"); denied(out) {
		t.Fatalf("approved, still denied: %q", out.Deny)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "reeve", "main-tests.json")); err != nil {
		t.Fatalf("no cache: %v", err)
	}
	path := os.Getenv("PATH")
	t.Setenv("PATH", "") // no git from here on
	if !denied(rm("x/b_test.go")) {
		t.Error("cached call not denied")
	}
	if denied(rm("new_test.go")) {
		t.Error("a test new on the branch is denied")
	}
	os.Setenv("PATH", path)
	git(t, repo, "branch", "-f", "main", "feature/x")
	if !denied(rm("new_test.go")) {
		t.Error("cache didn't follow main")
	}
	git(t, repo, "checkout", "-q", "main")
	write(t, filepath.Join(repo, "a_test.go"), "package a // changed\n")
	git(t, repo, "commit", "-q", "-am", "main changes the test")
	git(t, repo, "checkout", "-q", "feature/x")
	if !denied(rm("a_test.go")) {
		t.Error("an approval held after main changed the file")
	}
}

// The hint is a command the human can paste, so odd paths are quoted.
func TestReasonTestDelete(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		open, targets []string
		branch, want  string
	}{
		{[]string{"a_test.go"}, []string{"a_test.go"}, "fix/x", "`a_test.go` is a test file on main"},
		{[]string{"a_test.go"}, []string{"a_test.go"}, "fix/x", "`reeve approve --test-delete a_test.go fix/x`"},
		{[]string{"my dir/a_test.go"}, []string{"my dir/a_test.go"}, "fix/x", "`reeve approve --test-delete 'my dir/a_test.go' fix/x`"},
		{[]string{"a_test.go"}, []string{"a_test.go"}, "", "`reeve approve --test-delete a_test.go`"},
		{[]string{"x/a_test.go", "x/b_test.go"}, []string{"x/*_test.go"}, "fix/x", "`reeve approve --test-delete 'x/*_test.go' fix/x`"},
		{[]string{"x/a_test.go", "x/b_test.go"}, []string{"x"}, "fix/x", "takes away 2 test files main has: `x/a_test.go`, `x/b_test.go`"},
		{[]string{"a_test.go", "b_test.go"}, []string{"a_test.go", "b_test.go"}, "fix/x", "`reeve approve --test-delete a_test.go --test-delete b_test.go fix/x`"},
		{[]string{"a_test.go", "b_test.go"}, []string{"."}, "fix/x", "say why they should go"},
		{[]string{"a_test.go"}, []string{"a_test.go"}, "fix/x", "say why it should go"},
		{manyFiles(12), []string{"x"}, "fix/x", "`x/9_test.go` and 2 more."},
	} {
		if got := reasonTestDelete(tc.open, tc.targets, tc.branch); !strings.Contains(got, tc.want) {
			t.Errorf("%q %q: %s", tc.targets, tc.branch, got)
		}
	}
}

func TestApproveTargets(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		gones []gone
		open  []string
		want  []string
	}{
		{"a folder, once", []gone{{from: "x"}, {from: "x"}}, []string{"x/a_test.go", "x/b_test.go"}, []string{"x"}},
		{"a glob", []gone{{from: "x/*_test.go"}}, []string{"x/a_test.go"}, []string{"x/*_test.go"}},
		{"only what takes an open file", []gone{{from: "a_test.go"}, {from: "b_test.go"}}, []string{"b_test.go"}, []string{"b_test.go"}},
		{"the whole repo", []gone{{from: "."}}, []string{"a_test.go", "x/b_test.go"}, []string{"."}},
		{"a quoted path with brackets", []gone{{from: "app/[id]"}, {from: "app/[id]", literal: true}}, []string{"app/[id]/a.test.ts"}, []string{"app/[id]"}},
	} {
		if got := approveTargets(tc.gones, tc.open); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

func manyFiles(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("x/%d_test.go", i)
	}
	return out
}

// A cd in a subshell or another shell's script moves nothing after it; one
// in eval or a { … } does.
func TestTestGuardFollowsSubshells(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		command string
		want    bool
	}{
		{"D=${D:-$(cd \"$(dirname \"$0\")\" && pwd)}\nrm a_test.go", true},
		{"D=${D:-$({ true; }; cd sub && pwd)}; rm a_test.go", true},
		{"D=$(cd /tmp && pwd); rm a_test.go", true},
		{"cat <<EOF > notes.md\n$(cd .. && pwd)\nEOF\nrm a_test.go", true},
		{"echo $((1+$(cd /tmp; echo 1))); rm a_test.go", true},
		{"(cd sub && ls) && rm a_test.go", true},
		{"(cd sub; (cd /tmp); rm b_test.go)", true},
		{"(cd sub) | (rm a_test.go)", true},
		{"bash -c 'cd sub'; rm a_test.go", true},
		{"bash -s a <<'E'\ncd ..\nE\nrm a_test.go", true},
		{"(cd sub); rm b_test.go", false},
		{"(cd sub; rm a_test.go)", false},
		{"eval 'cd sub'; rm b_test.go", true},
		{"{ cd sub; }; rm b_test.go", true},
	} {
		f := newFacts(t, goodConfig)
		f.mainFiles = []string{"a_test.go", "sub/b_test.go"}
		if got := denied(f.pre(bashPayload(t, root, tc.command))); got != tc.want {
			t.Errorf("%q: blocked %v, want %v", tc.command, got, tc.want)
		}
	}
}
