package done

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: reruns of reeve done on a real repo. The review covers the change
// since the last one, carried onto a main that moved with git merge-tree;
// the whole diff again when the reviewers change or the reviewed state is
// gone.
func TestRerunReviewsOnlyTheChange(t *testing.T) {
	testenv.Integration(t)
	marks := t.TempDir()
	cfg := config.VersionLine() + `providers: [claude]
commands:
  lint: echo x >> "` + marks + `/lint"
reviewers:
  - {id: a, run: 'cat > "` + marks + `/brief"; echo "[]"'}
`
	dir := session(t, cfg)
	read := func(f string) string {
		b, _ := os.ReadFile(filepath.Join(marks, f))
		return string(b)
	}
	done := func(what string) string {
		t.Helper()
		os.Remove(filepath.Join(marks, "brief"))
		code, out, errs := runDone(t, dir)
		if code != ExitOK {
			t.Fatalf("%s: exit %d\n%s\n%s", what, code, out, errs)
		}
		return out
	}
	onMain := func(file, content, msg string) {
		testenv.Git(t, dir, "checkout", "-q", "main")
		testenv.Write(t, filepath.Join(dir, file), content)
		testenv.Git(t, dir, "add", ".")
		testenv.Git(t, dir, "commit", "-q", "-m", msg)
		testenv.Git(t, dir, "checkout", "-q", "feature/x")
	}

	done("first")
	if b := read("brief"); !strings.Contains(b, "## Diff against main") || !strings.Contains(b, "+work") {
		t.Fatalf("first brief:\n%s", b)
	}
	if out := done("unchanged"); !strings.Contains(out, "no change since the last review") {
		t.Fatalf("not the brief-less run:\n%s", out)
	}
	if read("brief") != "" || read("lint") != "x\n" {
		t.Fatalf("unchanged: brief %q, lint ran %q (it passed on this tree)", read("brief"), read("lint"))
	}

	onMain("main.txt", "main\n", "main moves")
	testenv.Write(t, filepath.Join(dir, "b.txt"), "b\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "b")
	done("delta")
	if b := read("brief"); !strings.Contains(b, "## Diff since the last review") || !strings.Contains(b, "+b") ||
		strings.Contains(b, "+main") || strings.Contains(b, "+work") {
		t.Fatalf("delta brief:\n%s", b)
	}

	// The dependency question covers only the files in the diff the reviewers see.
	testenv.Write(t, filepath.Join(dir, "Gemfile"), "gem 'rake'\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "gem")
	done("delta with a dependency file")
	if b := read("brief"); !strings.Contains(b, "## Dependency files") || !strings.Contains(b, "edits Gemfile.") {
		t.Fatalf("dependency delta brief:\n%s", b)
	}
	testenv.Write(t, filepath.Join(dir, "c.txt"), "c\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "c")
	done("delta after the dependency file")
	if b := read("brief"); !strings.Contains(b, "+c") || strings.Contains(b, "## Dependency files") {
		t.Fatalf("a later delta asks about the Gemfile again:\n%s", b)
	}

	onMain(config.ConfigPath, strings.Replace(cfg, `echo "[]"`, `echo  "[]"`, 1), "new reviewer line")
	done("new reviewer line")
	if b := read("brief"); !strings.Contains(b, "## Diff against main") || !strings.Contains(b, "+work") {
		t.Fatalf("reviewers changed, brief:\n%s", b)
	}

	// The reviewed head is gone (say, garbage-collected): merge-tree fails.
	testenv.Write(t, filepath.Join(dir, "work.txt"), "builder v2\n")
	testenv.Git(t, dir, "commit", "-q", "-a", "--amend", "-m", "work v2")
	onMain("other.txt", "main\n", "main moves again")
	st, err := loadStore(mustWork(t, dir), "feature/x")
	if err != nil {
		t.Fatal(err)
	}
	st.Reviewed.Head = strings.Repeat("0", 40)
	if err := state.WriteJSON(mustWork(t, dir).Review("feature/x"), st); err != nil {
		t.Fatal(err)
	}
	done("reviewed state gone")
	if b := read("brief"); !strings.Contains(b, "## Diff against main") || !strings.Contains(b, "+builder v2") {
		t.Fatalf("reviewed state gone, brief:\n%s", b)
	}
}

func TestBriefPlan(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		f    reviewFacts
		kind briefKind
		why  string
	}{
		{"no change", reviewFacts{reviewed: true, carried: true, sameReviewers: true}, briefNone, "no change against main"},
		{"first review", reviewFacts{changed: true, sameReviewers: true}, briefFull, ""},
		{"not carried onto main", reviewFacts{changed: true, reviewed: true}, briefFull, "the last reviewed state couldn't be carried onto the new main"},
		{"reviewers changed", reviewFacts{changed: true, reviewed: true, carried: true}, briefFull, "the reviewers changed since the last review"},
		{"a decision changed", reviewFacts{changed: true, reviewed: true, carried: true, sameReviewers: true, decisionsChanged: true}, briefFull, "the decisions changed since the last review"},
		{"a contradiction answered fixed, unseen", reviewFacts{changed: true, reviewed: true, carried: true, sameReviewers: true, unseenFix: true}, briefFull, "code that went against a decision was answered fixed since the last review"},
		{"delta", reviewFacts{changed: true, reviewed: true, carried: true, sameReviewers: true}, briefDelta, ""},
	} {
		if kind, why := briefPlan(tc.f); kind != tc.kind || why != tc.why {
			t.Errorf("%s: %d %q", tc.name, kind, why)
		}
	}
}
