package done

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: the whole slow stage with real processes: a reviewer and the
// tests each take 2s, and together they take less than 3s. The
// test leaves an artifact in the worktree, which doesn't fail the run.
func TestReviewersRunAlongsideTests(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+`providers: [claude]
level: standard
commands:
  test: sleep 2; echo cov > cov.out
reviewers:
  - id: slow
    run: sleep 2; echo '[]'
`)
	start := time.Now()
	code, out, errs := runDone(t, dir)
	took := time.Since(start)
	if code != ExitOK {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if took >= 3*time.Second {
		t.Fatalf("took %v: the reviewer and the tests didn't run at the same time\n%s", took, out)
	}
	for _, want := range []string{"ok      review slow", "ok      test"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestLevelsChooseTheReviewers(t *testing.T) {
	t.Parallel()
	const two = "reviewers:\n  - {id: a, run: a}\n  - {id: b, run: b}\n"
	for _, tc := range []struct {
		name, config string
		ran          string
		noBreaker    bool
	}{
		{"standard", "providers: [claude]\nlevel: standard\n" + two, "a,b", false},
		{"strict", "providers: [claude]\nlevel: strict\n" + two, "a,b,breaker", false},
		{"strict without a breaker", "providers: []\nlevel: strict\n" + two, "a,b", true},
	} {
		r, _ := fakeRun(t, config.VersionLine()+tc.config)
		var ids []string
		for _, rv := range r.reviewers() {
			ids = append(ids, rv.ID)
		}
		if strings.Join(ids, ",") != tc.ran || r.breakerMissing() != tc.noBreaker {
			t.Errorf("%s: ran %v, breaker missing %v", tc.name, ids, r.breakerMissing())
		}
	}
}

// Before anything slow, done checks that the review can run.
func TestCheckReviewers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, config string
		skips        Skips
		status       Status
		note, output string
	}{
		{"skipped", "reviewers:\n  - {id: a, run: x}\n", Skips{Review: true}, Skipped, "--skip-review", ""},
		{"reviewers: [] is a choice", "providers: []\nreviewers: []\n", Skips{}, Skipped, "reviewers: [] in the config", ""},
		{"no provider, no reviewers", "providers: []\n", Skips{}, Failed, "no reviewer configured", "reeve done reviews every change"},
		{"missing command", "reviewers:\n  - {id: a, run: no-such-reviewer-xyz -p}\n", Skips{}, Failed, "1 reviewer can't run",
			"reviewer a needs no-such-reviewer-xyz, which isn't installed\nInstall it, or change reviewers: in .reeve/config.yaml; then rerun reeve done."},
		{"missing script", "reviewers:\n  - {id: a, run: ./bin/review}\n", Skips{}, Failed, "1 reviewer can't run", "reviewer a needs ./bin/review, which isn't installed"},
		{"installed", "reviewers:\n  - {id: a, run: claude -p}\n  - {id: b, run: ./bin/there}\n  - {id: c, run: (cd x && r)}\n", Skips{}, OK, "3 ready", ""},
	} {
		r, _ := fakeRun(t, config.VersionLine()+tc.config)
		r.o.Skips = tc.skips
		r.d.lookPath = onPath("claude")
		testenv.Write(t, filepath.Join(r.root, "bin", "there"), "")
		s := r.d.step("reviewers", r.checkReviewers)
		if s.Status != tc.status || s.Note != tc.note || !strings.HasPrefix(s.Output, tc.output) {
			t.Errorf("%s: %s %q\n%s", tc.name, s.Status, s.Note, s.Output)
		}
	}
}

func TestCommandName(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"claude -p --model opus":   "claude",
		"FOO=1 BAR=x codex exec -": "codex",
		"./bin/review --json":      "./bin/review",
		"(cd x && review)":         "",
		"$REVIEWER -p":             "",
		"'quoted name' x":          "",
		"":                         "",
	} {
		if got := commandName(line); got != want {
			t.Errorf("commandName(%q) = %q, want %q", line, got, want)
		}
	}
}

// Without a provider, the help names every way out, and that the fix must reach main.
func TestNoReviewerHelp(t *testing.T) {
	t.Parallel()
	help := noReviewerHelp()
	for _, want := range []string{"set reviewers: in .reeve/config.yaml", "set reviewers: [] to go without review",
		"reeve reads these from main", "reeve done --skip-review"} {
		if !strings.Contains(help, want) {
			t.Errorf("help lacks %q:\n%s", want, help)
		}
	}
}
