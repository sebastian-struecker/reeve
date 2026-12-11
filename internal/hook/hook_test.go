package hook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Run answers nothing before it reads a payload for an event it doesn't
// handle or for reeve's own reviewers, and a panic never blocks.
func TestRunStaysSilent(t *testing.T) {
	t.Parallel()
	unread := func() (*event.Call, error) {
		t.Error("the payload was read")
		return nil, nil
	}
	if out := Run("UserPromptSubmit", Options{}, unread); out != nil {
		t.Errorf("unknown event: %+v", out)
	}
	for _, ev := range []string{PreToolUse, PostToolUse, SessionStart} {
		if out := Run(ev, Options{Reviewer: true}, unread); out != nil {
			t.Errorf("reviewer, %s: %+v", ev, out)
		}
	}
	if out := Run(PreToolUse, Options{}, func() (*event.Call, error) { panic("boom") }); out != nil {
		t.Errorf("panic: %+v", out)
	}
	if out := runUnreadable(PreToolUse, ""); out != nil {
		t.Errorf("unreadable without a folder: %+v", out)
	}
}

func TestConfigWarning(t *testing.T) {
	t.Parallel()
	err := errors.New("main:.reeve/config.yaml: bad")
	if got := configWarning(err); got != "reeve: main:.reeve/config.yaml: bad. The built-in guards stay on (git push, --no-verify, human-only flags); fix the file on main." {
		t.Errorf("config: %q", got)
	}
}

var brokenConfig = config.VersionLine() + "providers: [claude]\nbroken: [\n"

// Integration: OpenRepo reads main's .reeve/ through git and its cache in
// .git/reeve/, and stays out of repos that aren't reeve's.
func TestOpenRepo(t *testing.T) {
	testenv.Integration(t)
	t.Run("the cache follows main", func(t *testing.T) {
		repo := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig})
		r, err := OpenRepo(repo)
		if err != nil || r.Settings.Commits != config.Conventional {
			t.Fatalf("first open: %v %+v", err, r)
		}
		if _, err := os.Stat(filepath.Join(repo, ".git", "reeve", "main-settings.json")); err != nil {
			t.Fatalf("no cache: %v", err)
		}
		write(t, filepath.Join(repo, ".reeve", "config.yaml"), config.VersionLine()+"providers: [claude]\ncommits: plain\n")
		git(t, repo, "commit", "-q", "-am", "plain")
		git(t, repo, "pack-refs", "--all") // main now lives in packed-refs
		if r, err = OpenRepo(repo); err != nil || r.Settings.Commits != config.Plain {
			t.Fatalf("after main moved: %v %+v", err, r)
		}
		// A branch edit has no effect, even from a linked worktree.
		wt := filepath.Join(t.TempDir(), "wt")
		git(t, repo, "worktree", "add", "-q", "-b", "feature/x", wt)
		write(t, filepath.Join(wt, ".reeve", "config.yaml"), config.VersionLine()+"providers: [claude]\ncommits: conventional\n")
		git(t, wt, "commit", "-q", "-am", "branch edit")
		if r, err = OpenRepo(wt); err != nil || r.Settings.Commits != config.Plain {
			t.Fatalf("worktree: %v %+v", err, r)
		}
	})
	t.Run("silent outside git", func(t *testing.T) {
		dir := t.TempDir()
		for _, ev := range []string{PreToolUse, SessionStart, PostToolUse} {
			if out := run(ev, payload(t, ev, dir, nil)); out != nil {
				t.Errorf("%s: %+v", ev, out)
			}
		}
		if out := runUnreadable(PreToolUse, dir); out != nil {
			t.Errorf("unreadable outside reeve: %+v", out)
		}
	})
	t.Run("not a reeve repo without config on main", func(t *testing.T) {
		repo := newRepo(t, nil)
		if _, err := OpenRepo(repo); err != errNotReeve {
			t.Fatalf("got %v", err)
		}
		// A config on a branch only doesn't count: settings are read from main.
		git(t, repo, "checkout", "-q", "-b", "feature/x")
		write(t, filepath.Join(repo, ".reeve", "config.yaml"), brokenConfig)
		git(t, repo, "add", "-A")
		git(t, repo, "commit", "-q", "-m", "branch config")
		for _, ev := range []string{PreToolUse, SessionStart} {
			if out := run(ev, payload(t, ev, repo, nil)); out != nil {
				t.Errorf("%s: %+v", ev, out)
			}
		}
		if _, err := os.Stat(filepath.Join(repo, ".git", "reeve")); !os.IsNotExist(err) {
			t.Fatalf(".git/reeve was created: %v", err)
		}
	})
	t.Run("silent without a main branch", func(t *testing.T) {
		repo := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig})
		git(t, repo, "branch", "-m", "main", "trunk")
		if out := run(PreToolUse, bashPayload(t, repo, "git push")); out != nil {
			t.Fatalf("got %+v", out)
		}
	})
	t.Run("a read failure keeps the built-in guards", func(t *testing.T) {
		repo := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig})
		unknown := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig})
		if out := run(PreToolUse, bashPayload(t, repo, "ls")); out != nil {
			t.Fatalf("first call: %+v", out)
		}
		os.Remove(filepath.Join(repo, ".git", "reeve", "main-settings.json"))
		t.Setenv("PATH", "") // git can't run
		if out := run(PreToolUse, bashPayload(t, repo, "git push")); !denied(out) || out.Message == "" {
			t.Fatalf("got %+v", out)
		}
		if log := readLog(t, repo); !strings.Contains(log, "PreToolUse") {
			t.Fatalf("log %q", log)
		}
		// Never seen by reeve: no .git/reeve/, so reeve stays out.
		if out := run(PreToolUse, bashPayload(t, unknown, "git push")); out != nil {
			t.Fatalf("unknown repo: %+v", out)
		}
		if _, err := os.Stat(filepath.Join(unknown, ".git", "reeve")); !os.IsNotExist(err) {
			t.Fatalf(".git/reeve created: %v", err)
		}
	})
}

// Integration: what the hook keeps in .git/reeve/: private state files, capped
// logs, the warned sessions, the error log.
func TestHookFilesInGitFolder(t *testing.T) {
	testenv.Integration(t)
	t.Run("state files are private", func(t *testing.T) {
		repo := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig})
		write(t, filepath.Join(repo, ".reeve", "config.yaml"), "version: [\n")
		git(t, repo, "commit", "-qm", "break config", "--", ".reeve/config.yaml")
		run(PreToolUse, filePayload(t, repo, "Read", filepath.Join(repo, "README")))

		reeve := filepath.Join(repo, ".git", "reeve")
		entries, err := os.ReadDir(reeve)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, e := range entries {
			// Appended files (logs, the warned list) keep 0644.
			if e.IsDir() || strings.HasSuffix(e.Name(), ".log") || strings.HasSuffix(e.Name(), ".jsonl") || e.Name() == "config-warned" {
				continue
			}
			seen[e.Name()] = true
			fi, err := e.Info()
			if err != nil {
				t.Fatal(err)
			}
			if fi.Mode().Perm() != 0o600 {
				t.Errorf("%s: mode %v, want 0600", e.Name(), fi.Mode().Perm())
			}
		}
		if !seen["main-settings.json"] {
			t.Fatalf("no main-settings.json among the state files in %s: %v", reeve, seen)
		}
	})
	t.Run("a broken config warns once per session", func(t *testing.T) {
		repo := newRepo(t, map[string]string{".reeve/config.yaml": brokenConfig})
		readme := filePayload(t, repo, "Read", filepath.Join(repo, "README"))
		if out := run(PreToolUse, bashPayload(t, repo, "git push")); !denied(out) || !strings.Contains(out.Message, ".reeve/config.yaml") || !strings.Contains(out.Message, "guards stay on") {
			t.Fatalf("first call, a push: %+v, want denied with the warning", out)
		}
		if out := run(PreToolUse, readme); out != nil {
			t.Fatalf("second call in the same session warned again: %+v", out)
		}
		if out := run(SessionStart, payload(t, SessionStart, repo, map[string]any{"session": "s2"})); out == nil || out.Message == "" {
			t.Fatalf("new session: %+v", out)
		}
	})
	// Before it runs, a call reeve can't read is denied, since the guards can't
	// check it; after it, nothing is blocked.
	t.Run("an unreadable call is logged and denied before it runs", func(t *testing.T) {
		repo := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig})
		if out := runUnreadable(PostToolUse, repo); out != nil {
			t.Fatalf("PostToolUse: %+v", out)
		}
		if out := runUnreadable(PreToolUse, repo); !denied(out) || !strings.Contains(out.Deny, "couldn't read this tool call") {
			t.Fatalf("got %+v", out)
		}
		if log := readLog(t, repo); !strings.Contains(log, "PreToolUse") {
			t.Fatalf("log %q", log)
		}
	})
	// Past maxLogSize the oldest half is dropped.
	t.Run("logs are capped", func(t *testing.T) {
		repo := newRepo(t, map[string]string{".reeve/config.yaml": brokenConfig})
		dir := filepath.Join(repo, ".git", "reeve")
		old := strings.Repeat("old line\n", maxLogSize/9+100)
		for _, name := range []string{"hook-errors.log", "config-warned"} {
			write(t, filepath.Join(dir, name), old)
		}
		runUnreadable(PreToolUse, repo) // logs an error
		run(PreToolUse, filePayload(t, repo, "Read", filepath.Join(repo, "README")))
		for _, name := range []string{"hook-errors.log", "config-warned"} {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
			if len(b) > maxLogSize || lines[0] != "old line" || lines[len(lines)-1] == "old line" {
				t.Errorf("%s: %d bytes, first %q, last %q", name, len(b), lines[0], lines[len(lines)-1])
			}
		}
	})
}

// Integration: Repo.rel resolves symlinks and finds the repo's other
// worktrees through git's folders.
func TestRepoRelAcrossWorktrees(t *testing.T) {
	testenv.Integration(t)
	repo := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig})
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, repo, "worktree", "add", "-q", "-b", "feature/x", wt)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(repo, link); err != nil {
		t.Fatal(err)
	}
	r, err := OpenRepo(wt)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, want string
		ok         bool
	}{
		{filepath.Join(wt, "a", "b.go"), "a/b.go", true},
		{filepath.Join(repo, "docs", "a.txt"), "docs/a.txt", true},   // the main checkout
		{filepath.Join(link, "new", "file.go"), "new/file.go", true}, // through a symlink, not there yet
		{filepath.Join(t.TempDir(), "x"), "", false},
		{"relative/x", "", false},
	} {
		if got, ok := r.rel(tc.path); got != tc.want || ok != tc.ok {
			t.Errorf("rel(%q) = %q, %v; want %q, %v", tc.path, got, ok, tc.want, tc.ok)
		}
	}
	if dirs := r.gitDirs(); dirs[0] != filepath.Join(repo, ".git") || !strings.HasPrefix(dirs[1], filepath.Join(repo, ".git", "worktrees")) {
		t.Errorf("git's folders %q", dirs)
	}
}

const panicEvent = "reeve-test-panic"

func init() {
	handlers[panicEvent] = func(*call, *Repo) outcome { panic("boom") }
}

// A panic in a handler after the repo is open blocks nothing but a tool call
// the guards couldn't check, and is logged.
func TestHandlePanic(t *testing.T) {
	t.Parallel()
	boom := func(*call, *Repo) outcome { panic("boom") }
	for _, tc := range []struct {
		name string
		deny bool
	}{{PreToolUse, true}, {PostToolUse, false}, {SessionStart, false}} {
		o := (&call{}).handle(tc.name, nil, boom)
		if denied(o.res) != tc.deny || o.err == nil || !strings.Contains(o.err.Error(), "boom") {
			t.Errorf("%s: %+v", tc.name, o)
		}
	}
}

// A panic in a handler for another event, after the repo is open, never
// blocks.
func TestHandlerPanicNeverBlocks(t *testing.T) {
	testenv.Integration(t)
	repo := newRepo(t, map[string]string{".reeve/config.yaml": goodConfig})
	if out := run(panicEvent, bashPayload(t, repo, "ls")); out != nil {
		t.Fatalf("panic: %+v", out)
	}
}
