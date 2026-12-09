package done

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// openRun opens reeve done's run on a session with config, without running it.
func openRun(t *testing.T, config string) *run {
	t.Helper()
	dir := session(t, config)
	var out bytes.Buffer
	r, err := open(Options{Dir: dir, Stdout: &out, Stderr: &out})
	if err != nil {
		t.Fatal(err)
	}
	r.headSHA = testenv.Git(t, dir, "rev-parse", "HEAD")
	r.mainSHA = testenv.Git(t, dir, "rev-parse", "main")
	return r
}

var twoReviewers = config.VersionLine() + `providers: [claude]
level: standard
reviewers:
  - {id: a, run: 'cat >/dev/null; echo "[]"'}
  - {id: b, run: 'cat >/dev/null; echo "[]"', lens: breaker}
`

func TestPlanReview(t *testing.T) {
	t.Parallel()
	brief := &review.Brief{Branch: "feature/x", Diff: "+x\n"}
	for _, tc := range []struct {
		name, config string
		skips        Skips
		brief        *review.Brief
		note         string // the single step's note; "" for one step per reviewer
	}{
		{"skipped", twoReviewers, Skips{Review: true}, brief, "skipped by --skip-review"},
		{"no reviewers", config.VersionLine() + "providers: [claude]\nlevel: standard\nreviewers: []\n", Skips{}, brief, "no reviewers in the config"},
		{"nothing to review", twoReviewers, Skips{}, nil, "no change"},
	} {
		r, _ := fakeRun(t, tc.config)
		r.o.Skips = tc.skips
		j := r.planReview(tc.brief, "no change")
		if len(j.steps) != 1 || j.rvs != nil || j.tree != "" {
			t.Errorf("%s: %d steps, rvs %v, tree %q", tc.name, len(j.steps), j.rvs, j.tree)
			continue
		}
		if s := j.steps[0](); s.Status != Skipped || s.Note != tc.note {
			t.Errorf("%s: step %+v", tc.name, s)
		}
	}
}

// Boundary: the throwaway worktrees. The reviewers' is checked out from
// HEAD with git, checked with git status after the review and removed;
// those a dead run left are removed by the next.
func TestReviewWorktree(t *testing.T) {
	testenv.Integration(t)
	marks := t.TempDir()
	r := openRun(t, config.VersionLine()+`providers: [claude]
level: standard
reviewers:
  - {id: a, run: 'cat >/dev/null; pwd > "`+marks+`/pwd"; cat work.txt > "`+marks+`/work"; echo "[]"'}
`)
	brief := &review.Brief{Branch: "feature/x", Diff: "+work\n"}
	head := r.headSHA
	r.headSHA = "nonsense"
	j := r.planReview(brief, "")
	if s := j.steps[0](); len(j.steps) != 1 || j.rvs != nil || s.Status != Failed || s.Note != "can't make the reviewers' worktree" {
		t.Errorf("no worktree: %+v", s)
	}
	r.headSHA = head

	j = r.planReview(brief, "")
	if len(j.steps) != 1 || len(j.rvs) != 1 || j.tree == "" || len(j.found) != 1 || len(j.unread) != 1 {
		t.Fatalf("one reviewer: %+v", j)
	}
	if s := j.steps[0](); s.Status != OK {
		t.Fatalf("review: %+v", s)
	}
	read := func(f string) string {
		b, _ := os.ReadFile(filepath.Join(marks, f))
		return strings.TrimSpace(string(b))
	}
	if !strings.Contains(read("pwd"), reviewPrefix) || read("work") != "work" {
		t.Errorf("the reviewer ran in %q and read %q", read("pwd"), read("work"))
	}
	tree := j.tree
	if s := j.tampered(); s != nil {
		t.Errorf("untouched: %+v", s)
	}
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Errorf("the reviewers' worktree is still there: %v", err)
	}
	if list := testenv.Git(t, r.root, "worktree", "list"); strings.Contains(list, reviewPrefix) {
		t.Errorf("worktree still listed:\n%s", list)
	}

	// A reviewer that changes what it reviews: the review doesn't count,
	// and the session's own files are untouched.
	j = r.planReview(brief, "")
	testenv.Write(t, filepath.Join(j.tree, "work.txt"), "changed\n")
	testenv.Write(t, filepath.Join(j.tree, "new.txt"), "")
	s := j.tampered()
	if s == nil || s.Status != Failed || s.Name != "review worktree" || s.Output != "new.txt\nwork.txt" && s.Output != "work.txt\nnew.txt" {
		t.Errorf("changed: %+v", s)
	}
	if b, _ := os.ReadFile(filepath.Join(r.root, "work.txt")); string(b) != "work\n" {
		t.Errorf("work.txt in the session = %q", b)
	}

	staleWorktreesGo(t, r)
}

func TestReviewStep(t *testing.T) {
	t.Parallel()
	j := &reviewJobs{d: deps{}.withDefaults(), tree: t.TempDir(), found: make([][]review.Finding, 2), unread: make([]bool, 2)}
	one := `[{"severity": "low", "kind": "k", "file": "a.go", "title": "t"}]`
	s := j.reviewStep(1, config.Reviewer{ID: "r", Run: "cat >/dev/null; echo '" + one + "'"}, "brief")()
	if s.Name != "review r" || s.Status != OK || s.Note != "1 finding" || len(j.found[1]) != 1 || j.unread[1] {
		t.Errorf("one finding: %+v, found %v, unread %v", s, j.found, j.unread)
	}
	s = j.reviewStep(0, config.Reviewer{ID: "bad", Run: "cat >/dev/null; echo nonsense"}, "brief")()
	if !j.unread[0] {
		t.Errorf("unreadable output: %+v, unread %v", s, j.unread)
	}
	s = j.reviewStep(0, config.Reviewer{ID: "gone", Run: "exit 3"}, "brief")()
	if s.Status != Failed || s.Note != "the reviewer failed" {
		t.Errorf("a failed reviewer: %+v", s)
	}
	if (&reviewJobs{}).tampered() != nil {
		t.Error("no worktree: tampered")
	}
}

func TestReviewJobsOutcome(t *testing.T) {
	t.Parallel()
	j := &reviewJobs{rvs: []config.Reviewer{{ID: "a"}, {ID: "b"}}, unread: []bool{false, false}}
	ok, readable := j.outcome([]Step{{Status: OK}, {Status: OK}}, true)
	if !ok || !readable["a"] || !readable["b"] {
		t.Errorf("both usable: %v %v", ok, readable)
	}
	if ok, _ := j.outcome([]Step{{Status: OK}, {Status: OK}}, false); ok {
		t.Error("a tampered tree counts")
	}
	j.unread[1] = true
	ok, readable = j.outcome([]Step{{Status: OK}, {Status: OK}}, true)
	if ok || !readable["a"] || readable["b"] {
		t.Errorf("b unreadable: %v %v", ok, readable)
	}
	ok, readable = j.outcome([]Step{{Status: Failed}, {Status: OK}}, true)
	if ok || readable["a"] {
		t.Errorf("a failed: %v %v", ok, readable)
	}
	if ok, readable := (&reviewJobs{}).outcome([]Step{{Status: Skipped}}, true); ok || len(readable) != 0 {
		t.Errorf("no reviewers: %v %v", ok, readable)
	}
}

func TestTestSteps(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	r.o.Skips.Tests = true
	var names []string
	for _, f := range r.testSteps() {
		s := f()
		if s.Status != Skipped || s.Note != "skipped by --skip-tests" {
			t.Errorf("skipped: %+v", s)
		}
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "test" {
		t.Errorf("names %v", names)
	}
	r.o.Skips.Tests = false
	for _, f := range r.testSteps() {
		if s := f(); s.Status != Skipped || !strings.Contains(s.Note, "not set") {
			t.Errorf("no commands set: %+v", s)
		}
	}
}

// staleWorktreesGo checks that the review worktrees of a dead run go,
// found by the pid in their folder's name; a live run's folder is left
// alone. TestReviewWorktree runs it.
func staleWorktreesGo(t *testing.T, r *run) {
	dir := r.root
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(os.TempDir(), fmt.Sprintf("reeve-review-%d-test%d", dead.Process.Pid, time.Now().UnixNano()))
	live := filepath.Join(os.TempDir(), fmt.Sprintf("reeve-review-%d-test%d", os.Getpid(), time.Now().UnixNano()))
	unregistered := stale + "-loose"
	for _, d := range []string{stale, live, unregistered} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(d) })
	}
	testenv.Git(t, dir, "worktree", "add", "-q", "--detach", filepath.Join(stale, "main"), "main")
	testenv.Git(t, dir, "worktree", "add", "-q", "--detach", filepath.Join(live, "main"), "main")
	t.Cleanup(func() {
		exec.Command("git", "-C", dir, "worktree", "remove", "--force", filepath.Join(live, "main")).Run()
	})

	r.removeStaleReviewTrees()
	list := testenv.Git(t, dir, "worktree", "list")
	if strings.Contains(list, filepath.Base(stale)+"/") || !strings.Contains(list, filepath.Base(live)) {
		t.Fatalf("worktrees:\n%s", list)
	}
	for _, d := range []string{stale, unregistered} {
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			t.Errorf("%s is still there", d)
		}
	}
	if _, err := os.Stat(live); err != nil {
		t.Errorf("the live run's folder went: %v", err)
	}
}
