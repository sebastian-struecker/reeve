package sync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestHookState(t *testing.T) {
	t.Parallel()
	want, current := map[string]string{}, map[string][]byte{}
	for _, name := range GitHookNames {
		want[name] = hookMarker + " " + name
		current[name] = []byte(want[name])
	}
	for _, tc := range []struct {
		name             string
		got              map[string][]byte
		installed, stale bool
	}{
		{"all current", current, true, false},
		{"none", nil, false, false},
		{"one missing", map[string][]byte{"pre-commit": current["pre-commit"], "pre-push": current["pre-push"]}, true, true},
		{"one from an older reeve", map[string][]byte{"pre-commit": current["pre-commit"], "pre-push": []byte(hookMarker + " old")}, true, true},
		{"only an older reeve's", map[string][]byte{"pre-push": []byte(hookMarker + " old")}, true, true},
		{"only another tool's", map[string][]byte{"pre-commit": []byte("#!/bin/sh\nlint\n")}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if installed, stale := hookState(tc.got, want); installed != tc.installed || stale != tc.stale {
				t.Fatalf("installed %v, stale %v", installed, stale)
			}
		})
	}
}

// The pre-push hook prints its messages in single quotes.
func TestPrePushMessagesQuote(t *testing.T) {
	t.Parallel()
	for _, m := range []string{prePushNothingMsg, prePushMainMsg, prePushSessionMsg} {
		if strings.Contains(m, "'") {
			t.Errorf("a single quote ends the shell string: %s", m)
		}
	}
}

func TestOutdatedHooks(t *testing.T) {
	t.Parallel()
	hook := func(v int, body string) string {
		return fmt.Sprintf("%s\n%s version: %d\n%s", hookMarker, hookMarker, v, body)
	}
	want := map[string]string{}
	for _, name := range GitHookNames {
		want[name] = hook(2, name)
	}
	for _, tc := range []struct {
		name string
		got  map[string][]byte
		out  []string
	}{
		{"none", nil, nil},
		{"current", map[string][]byte{"pre-push": []byte(want["pre-push"])}, nil},
		{"an older reeve's", map[string][]byte{"pre-push": []byte(hook(1, "old")), "pre-commit": []byte(want["pre-commit"])}, []string{"pre-push"}},
		{"one from before the versions", map[string][]byte{"pre-push": []byte(hookMarker + " old")}, []string{"pre-push"}},
		{"a newer reeve's stays", map[string][]byte{"pre-push": []byte(hook(3, "new"))}, nil},
		{"one edited by hand stays", map[string][]byte{"pre-push": []byte(hook(2, "edited"))}, nil},
		{"another tool's stays", map[string][]byte{"pre-commit": []byte("#!/bin/sh\nlint\n")}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := outdatedHooks(tc.got, want); !slices.Equal(got, tc.out) {
				t.Fatalf("got %q, want %q", got, tc.out)
			}
		})
	}
}

// hooksHash is the hooks' text at hookVersion. A change to the text fails
// this test until hookVersion goes up, so reeve start rewrites the old hooks.
const hooksHash = "6e457d768e1d1ebcf0936f1b70d54c514efd569e4b65a918dd390e165c7b2209"

func TestHookVersionMovesWithText(t *testing.T) {
	t.Parallel()
	h := sha256.New()
	for _, name := range GitHookNames {
		fmt.Fprintf(h, "%s\n%s\n", name, gitHooks()[name])
		if v := versionOf([]byte(gitHooks()[name])); v != hookVersion {
			t.Errorf("%s has version %d, want %d", name, v, hookVersion)
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != hooksHash {
		t.Fatalf("the hooks' text changed: raise hookVersion (now %d) and set hooksHash to %s", hookVersion, got)
	}
}

// Boundary: the hooks folder. Refreshing rewrites an older reeve's hook and
// adds none that is missing.
func TestRefreshGitHooks(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	paths, err := InstallGitHooks(repo)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(paths[0])
	testenv.Write(t, filepath.Join(dir, "pre-push"), hookMarker+" old\n")
	if err := os.Remove(filepath.Join(dir, "pre-commit")); err != nil {
		t.Fatal(err)
	}
	got, err := RefreshGitHooks(repo)
	if err != nil || len(got) != 1 || filepath.Base(got[0]) != "pre-push" {
		t.Fatalf("refreshed %q, %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "pre-push")); string(b) != gitHooks()["pre-push"] {
		t.Fatalf("pre-push not rewritten:\n%s", b)
	}
	if fi, err := os.Stat(filepath.Join(dir, "pre-push")); err != nil || fi.Mode()&0o111 == 0 {
		t.Fatalf("pre-push not executable: %v %v", fi, err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*.reeve-*")); len(left) > 0 {
		t.Fatalf("temp files left: %q", left)
	}
	if _, err := os.Stat(filepath.Join(dir, "pre-commit")); !os.IsNotExist(err) {
		t.Fatalf("pre-commit added: %v", err)
	}
}

// Boundary: the file system. A symlinked hook keeps its link, and the file it
// points to gets the new text.
func TestWriteHookFollowsALink(t *testing.T) {
	testenv.Integration(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "shared-pre-push")
	testenv.Write(t, target, "old\n")
	link := filepath.Join(dir, "pre-push")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := writeHook(link, "new\n"); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("link replaced: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(target); string(b) != "new\n" {
		t.Fatalf("target holds %q", b)
	}
}

// Boundary: core.hooksPath in git's config. Its folder is usually tracked,
// or another tool's.
func TestGitHooksRefuseCoreHooksPath(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	testenv.Git(t, repo, "config", "core.hooksPath", ".husky")
	if _, err := InstallGitHooks(repo); err == nil || !strings.Contains(err.Error(), "core.hooksPath") {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".husky")); !os.IsNotExist(err) {
		t.Fatal("wrote into core.hooksPath")
	}
	if installed, stale := GitHooks(repo); installed || stale {
		t.Fatal("no hooks, no drift")
	}
}

// Boundary: the hooks folder and the opt-out in git's config. A clone
// without reeve's hooks is drift until it installs them or opts out;
// installing again takes the opt-out back.
func TestDriftNoGitHooks(t *testing.T) {
	testenv.Integration(t)
	repo, l := inStep(t)
	if _, err := RemoveGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	checkOne(t, repo, l, Drift{"this clone has no reeve git hooks, so git doesn't stop a push that skips reeve done or an agent moving main", "reeve init --git-hooks (or reeve init --no-git-hooks to go without)"})
	if err := OptOutGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	if got, err := Check(repo, l); err != nil || len(got) != 0 {
		t.Fatalf("opted out: %v, %v", got, err)
	}
	if _, err := InstallGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	if !GitHooksWanted(repo) {
		t.Fatal("installing kept the opt-out")
	}
	if err := os.Remove(filepath.Join(gitDir(t, repo), "hooks", "pre-push")); err != nil {
		t.Fatal(err)
	}
	checkOne(t, repo, l, Drift{"reeve's git hooks are missing or out of date in this clone", "reeve init --git-hooks"})
}

// Boundary: git's config. reeve's hooks in git's folder, with core.hooksPath
// sending git elsewhere, don't run; an opted-out clone doesn't count.
func TestHooksRedirected(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	if _, ok := HooksRedirected(repo); ok {
		t.Fatal("no hooks, no setting")
	}
	if _, err := InstallGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	if _, ok := HooksRedirected(repo); ok {
		t.Fatal("installed, no setting")
	}
	testenv.Git(t, repo, "config", "core.hooksPath", ".husky")
	if p, ok := HooksRedirected(repo); !ok || p != ".husky" {
		t.Fatalf("redirected: %q %v", p, ok)
	}
	if got := UnsetHooksPath(repo); got != "unset it: git config --unset core.hooksPath" {
		t.Fatalf("local: %q", got)
	}
	testenv.Git(t, repo, "config", optOutKey, "false")
	if _, ok := HooksRedirected(repo); ok {
		t.Fatal("opted out")
	}
}

// Boundary: the hooks folder. A hook already there moves aside and comes
// back on removal.
func TestInstallGitHooksKeepsTheUsersHook(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	hooks := filepath.Join(gitDir(t, repo), "hooks")
	own := "#!/bin/sh\necho own\n"
	testenv.Write(t, filepath.Join(hooks, "pre-commit"), own)
	paths, err := InstallGitHooks(repo)
	if err != nil || len(paths) != len(GitHookNames) {
		t.Fatalf("install: %q, %v", paths, err)
	}
	if got := readFile(t, filepath.Join(hooks, "pre-commit"+prevSuffix)); got != own {
		t.Fatalf("moved aside: %q", got)
	}
	for _, name := range GitHookNames {
		if !isReeveHook(filepath.Join(hooks, name)) {
			t.Fatalf("%s: no reeve marker", name)
		}
	}
	if installed, stale := GitHooks(repo); !installed || stale {
		t.Fatalf("installed %v, stale %v", installed, stale)
	}

	removed, err := RemoveGitHooks(repo)
	if err != nil || len(removed) != len(GitHookNames) {
		t.Fatalf("remove: %q, %v", removed, err)
	}
	if got := readFile(t, filepath.Join(hooks, "pre-commit")); got != own {
		t.Fatalf("restored: %q", got)
	}
	if _, err := os.Stat(filepath.Join(hooks, "pre-push")); !os.IsNotExist(err) {
		t.Fatalf("pre-push left: %v", err)
	}
	if _, err := os.Stat(filepath.Join(hooks, "pre-commit"+prevSuffix)); !os.IsNotExist(err) {
		t.Fatalf("%s left: %v", prevSuffix, err)
	}
}

// Boundary: git runs the pre-push hook. A session's commits are stopped
// whatever the refspec, an agent pushing main is told main is a human's,
// one whose push updates no ref (up to date, or rejected) that it updates none;
// a human's other pushes, reeve done's and --no-verify
// go through.
func TestPrePushStopsSessionCommits(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	remote := t.TempDir()
	testenv.Git(t, remote, "init", "-q", "--bare")
	testenv.Git(t, repo, "remote", "add", "origin", remote)
	if _, err := InstallGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	testenv.Git(t, repo, "checkout", "-q", "-b", "side")
	testenv.Write(t, filepath.Join(repo, "side.txt"), "side\n")
	testenv.Git(t, repo, "add", "side.txt")
	testenv.Git(t, repo, "commit", "-q", "-m", "side")
	testenv.Git(t, repo, "checkout", "-q", "main")
	testenv.Git(t, repo, "checkout", "-q", "-b", "chore/thing")
	testenv.Git(t, repo, "config", "branch.chore/thing.reeve-type", "chore")
	testenv.Write(t, filepath.Join(repo, "work.txt"), "work\n")
	testenv.Git(t, repo, "add", "work.txt")
	testenv.Git(t, repo, "commit", "-q", "-m", "work")
	tip := testenv.Git(t, repo, "rev-parse", "HEAD")
	testenv.Git(t, repo, "branch", "copy")

	for _, tc := range []struct {
		name   string
		env    []string
		args   []string
		detach bool
		refuse string // the message, or "" for a push that goes through
	}{
		{"an agent pushes another branch to main", []string{"REEVE_AGENT=1"}, []string{"side:refs/heads/main"}, false, prePushMainMsg},
		{"a human pushes main", nil, []string{"main"}, false, ""},
		// After the human's push, so main is up to date.
		{"an agent pushes an up-to-date main", []string{"REEVE_AGENT=1"}, []string{"main"}, false, prePushNothingMsg},
		{"an agent deletes main", []string{"REEVE_AGENT=1"}, []string{":main"}, false, prePushMainMsg},
		{"an agent deletes main with --delete", []string{"REEVE_AGENT=1"}, []string{"--delete", "main"}, false, prePushMainMsg},
		{"an agent pushes main among other refs", []string{"REEVE_AGENT=1"}, []string{"side", "side:refs/heads/main"}, false, prePushMainMsg},
		{"the session branch", nil, []string{"chore/thing"}, false, prePushSessionMsg},
		{"an agent pushes the session branch", []string{"REEVE_AGENT=1"}, []string{"chore/thing"}, false, prePushSessionMsg},
		{"an agent pushes the session to main", []string{"REEVE_AGENT=1"}, []string{"HEAD:refs/heads/main"}, false, prePushMainMsg},
		{"the session's HEAD to main", nil, []string{"HEAD:refs/heads/main"}, false, prePushSessionMsg},
		{"the session's tip by sha", nil, []string{tip + ":refs/heads/by-sha"}, false, prePushSessionMsg},
		{"a copy of the session branch", nil, []string{"copy"}, false, prePushSessionMsg},
		{"a detached HEAD at the session's tip", nil, []string{"HEAD:refs/heads/detached"}, true, prePushSessionMsg},
		{"--no-verify", nil, []string{"--no-verify", "chore/thing:refs/heads/by-hand"}, false, ""},
		{"reeve done's push, from an agent", []string{gitx.DonePushEnv + "=1", "REEVE_AGENT=1"}, []string{"chore/thing"}, false, ""},
		// Last: the remote main moves ahead of the local one.
		{"a human moves the remote main ahead", nil, []string{"side:refs/heads/main"}, false, ""},
		{"an agent pushes a main git rejects", []string{"REEVE_AGENT=1"}, []string{"main"}, false, prePushNothingMsg},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.detach {
				testenv.Git(t, repo, "checkout", "-q", "--detach")
				defer testenv.Git(t, repo, "checkout", "-q", "chore/thing")
			}
			cmd := exec.Command("git", append([]string{"push", "-q", "origin"}, tc.args...)...)
			cmd.Dir, cmd.Env = repo, append(humanEnv(), tc.env...)
			out, err := cmd.CombinedOutput()
			if (err == nil) != (tc.refuse == "") {
				t.Fatalf("pushed %v, want %v:\n%s", err == nil, tc.refuse == "", out)
			}
			if !strings.Contains(string(out), tc.refuse) {
				t.Fatalf("stderr: %s\nwant: %s", out, tc.refuse)
			}
		})
	}
}

// humanEnv drops what tells the hook an agent or reeve done pushes, which the
// test's own process may have.
func humanEnv() []string {
	drop := []string{"REEVE_AGENT", gitx.DonePushEnv}
	for _, p := range provider.All() {
		drop = append(drop, p.AgentEnv...)
	}
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.Contains(drop, k)
	})
}

// gitAtLeast reports whether the git on PATH is major.minor or later.
func gitAtLeast(t *testing.T, major, minor int) bool {
	t.Helper()
	out, err := exec.Command("git", "version").Output()
	if err != nil {
		t.Fatal(err)
	}
	var maj, min int
	if _, err := fmt.Sscanf(string(out), "git version %d.%d", &maj, &min); err != nil {
		t.Fatalf("git version %q: %v", out, err)
	}
	return maj > major || maj == major && min >= minor
}

func gitDir(t *testing.T, repo string) string {
	t.Helper()
	return filepath.Join(repo, testenv.Git(t, repo, "rev-parse", "--git-common-dir"))
}

// Boundary: git runs the reference-transaction hook on every ref update. An
// agent can't move main once reeve is set up there; a human can, and an agent
// can move its own branch and pack refs.
func TestReferenceTransactionKeepsMainFromAgents(t *testing.T) {
	testenv.Integration(t)
	agent := append(humanEnv(), "REEVE_AGENT=1")
	for _, tc := range []struct {
		name  string
		setup [][]string // run by a human first
		env   []string
		args  []string
		ok    bool
	}{
		{"an agent commits on main, skipping pre-commit", nil, agent, []string{"commit", "--no-verify", "-qam", "loosen"}, false},
		{"an agent resets main", nil, agent, []string{"reset", "-q", "--soft", "HEAD~1"}, false},
		{"an agent runs update-ref", nil, agent, []string{"update-ref", "refs/heads/main", "HEAD~1"}, false},
		{"an agent deletes main", nil, agent, []string{"update-ref", "-d", "refs/heads/main"}, false},
		{"an agent pushes into main", [][]string{{"branch", "side", "HEAD~1"}, {"checkout", "-q", "--detach"}}, agent, []string{"push", "-q", "--no-verify", ".", "+side:main"}, false},
		{"an agent points main at its branch", [][]string{{"branch", "side", "HEAD~1"}}, agent, []string{"symbolic-ref", "refs/heads/main", "refs/heads/side"}, false},
		{"an agent recreates a deleted main", [][]string{{"branch", "side"}, {"checkout", "-q", "side"}, {"branch", "-D", "main"}}, agent, []string{"branch", "main", "side~1"}, false},
		{"an agent replaces main's commit to hide reeve", [][]string{{"branch", "side", "HEAD~1"}, {"replace", "HEAD", "side"}}, agent, []string{"update-ref", "refs/heads/main", "side"}, false},
		{"an agent's reset that leaves main where it is", nil, agent, []string{"reset", "-q", "--soft", "HEAD"}, true},
		{"an agent packs refs", nil, agent, []string{"pack-refs", "--all"}, true},
		{"an agent makes its own branch", nil, agent, []string{"branch", "-f", "side", "HEAD~1"}, true},
		{"a human commits on main", nil, humanEnv(), []string{"commit", "--no-verify", "-qam", "loosen"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// Before 2.46, git ran no reference-transaction hook for symbolic refs.
			if tc.args[0] == "symbolic-ref" && !gitAtLeast(t, 2, 46) {
				t.Skip("git before 2.46 runs no reference-transaction hook for symbolic-ref")
			}
			repo := hookedRepo(t)
			for _, args := range tc.setup {
				gitEnv(t, repo, humanEnv(), true, args...)
			}
			before := gitEnv(t, repo, humanEnv(), false, "--no-replace-objects", "rev-parse", "-q", "--verify", "refs/heads/main")
			out := gitEnv(t, repo, tc.env, tc.ok, tc.args...)
			after := gitEnv(t, repo, humanEnv(), false, "--no-replace-objects", "rev-parse", "-q", "--verify", "refs/heads/main")
			if !tc.ok && (after != before || !strings.Contains(out, "an agent may not")) {
				t.Fatalf("main %q -> %q:\n%s", before, after, out)
			}
		})
	}
}

// Boundary: the reference-transaction hook asks the remote for main over git's
// transport. An agent may fast-forward main to exactly the remote's main;
// settings, another HOME or another remote can't make up that answer.
func TestReferenceTransactionLetsAgentsFollowTheRemote(t *testing.T) {
	testenv.Integration(t)
	agent := append(humanEnv(), "REEVE_AGENT=1")
	for _, tc := range []struct {
		name string
		args func(evil, home string) ([]string, []string) // env additions, git args
		ok   bool
	}{
		{"update-ref to the remote's main", func(_, _ string) ([]string, []string) {
			return nil, []string{"update-ref", "refs/heads/main", "refs/remotes/origin/main"}
		}, true},
		{"with CDPATH exported", func(_, home string) ([]string, []string) {
			return []string{"CDPATH=" + home}, []string{"update-ref", "refs/heads/main", "refs/remotes/origin/main"}
		}, true},
		{"merge --ff-only in the checkout", func(_, _ string) ([]string, []string) {
			return nil, []string{"merge", "-q", "--ff-only", "refs/remotes/origin/main"}
		}, true},
		{"back from the remote's main", func(_, _ string) ([]string, []string) {
			return nil, []string{"update-ref", "refs/heads/main", "main~1"}
		}, false},
		{"on past the remote's main", func(_, _ string) ([]string, []string) {
			return nil, []string{"update-ref", "refs/heads/main", "refs/remotes/evil/main"}
		}, false},
		{"another remote's main through -c url.insteadOf", func(evil, _ string) ([]string, []string) {
			return nil, []string{"-c", "url." + evil + ".insteadOf=REMOTE", "update-ref", "refs/heads/main", "refs/remotes/evil/main"}
		}, false},
		{"another remote's main through another HOME", func(_, home string) ([]string, []string) {
			return []string{"HOME=" + home}, []string{"update-ref", "refs/heads/main", "refs/remotes/evil/main"}
		}, false},
		{"another remote's main through GIT_CONFIG_GLOBAL", func(_, home string) ([]string, []string) {
			return []string{"GIT_CONFIG_GLOBAL=" + filepath.Join(home, ".gitconfig")}, []string{"update-ref", "refs/heads/main", "refs/remotes/evil/main"}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo, remote, evil := remoteAhead(t)
			home := t.TempDir()
			testenv.Write(t, filepath.Join(home, ".gitconfig"), "[url \""+evil+"\"]\n\tinsteadOf = "+remote+"\n")
			extra, args := tc.args(evil, home)
			for i, a := range args {
				args[i] = strings.ReplaceAll(a, "REMOTE", remote)
			}
			before := gitEnv(t, repo, humanEnv(), true, "rev-parse", "main")
			env := append([]string{}, agent...)
			if slices.ContainsFunc(extra, func(kv string) bool { return strings.HasPrefix(kv, "HOME=") }) {
				// testenv points git's global config away from HOME.
				env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "GIT_CONFIG_GLOBAL=") })
			}
			out := gitEnv(t, repo, append(env, extra...), tc.ok, args...)
			after := gitEnv(t, repo, humanEnv(), true, "rev-parse", "main")
			if !tc.ok && (after != before || !strings.Contains(out, "an agent may not")) {
				t.Fatalf("main %q -> %q:\n%s", before, after, out)
			}
		})
	}
}

// Boundary: the same hook where the remote's name or URL could be read with
// the agent's settings or from the session's worktree.
func TestReferenceTransactionPicksTheRealRemote(t *testing.T) {
	testenv.Integration(t)
	agent := append(humanEnv(), "REEVE_AGENT=1")
	t.Run("no origin: -c adds one, and a folder named origin answers", func(t *testing.T) {
		t.Parallel()
		repo, _, evil := remoteAhead(t)
		gitEnv(t, repo, humanEnv(), true, "remote", "rename", "origin", "upstream")
		gitEnv(t, repo, humanEnv(), true, "remote", "remove", "evil")
		gitEnv(t, repo, humanEnv(), true, "clone", "-q", "--bare", evil, filepath.Join(repo, "origin"))
		target := gitEnv(t, evil, humanEnv(), true, "rev-parse", "main")
		out := gitEnv(t, repo, agent, false, "-c", "remote.origin.url=x", "update-ref", "refs/heads/main", target)
		if !strings.Contains(out, "an agent may not") {
			t.Fatal(out)
		}
		gitEnv(t, repo, agent, true, "update-ref", "refs/heads/main", "refs/remotes/upstream/main")
	})
	t.Run("a relative URL read from a session's worktree", func(t *testing.T) {
		t.Parallel()
		repo, remote, evil := remoteAhead(t)
		up := filepath.Join(filepath.Dir(repo), "up.git")
		gitEnv(t, repo, humanEnv(), true, "clone", "-q", "--bare", remote, up)
		gitEnv(t, repo, humanEnv(), true, "remote", "set-url", "origin", "../up.git")
		wt := filepath.Join(filepath.Dir(repo), "wts", "x")
		gitEnv(t, repo, humanEnv(), true, "worktree", "add", "-q", "-b", "x", wt)
		gitEnv(t, repo, humanEnv(), true, "clone", "-q", "--bare", evil, filepath.Join(filepath.Dir(repo), "wts", "up.git"))
		target := gitEnv(t, evil, humanEnv(), true, "rev-parse", "main")
		if out := gitEnv(t, wt, agent, false, "update-ref", "refs/heads/main", target); !strings.Contains(out, "an agent may not") {
			t.Fatal(out)
		}
		gitEnv(t, wt, agent, true, "update-ref", "refs/heads/main", "refs/remotes/origin/main")
	})
}

// Boundary: the hook in a clone whose git folder lives apart (--separate-git-dir):
// a relative remote URL is read from the main worktree git lists, as reeve
// clean's fetch reads it.
func TestReferenceTransactionSeparateGitDir(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	agent := append(humanEnv(), "REEVE_AGENT=1")
	root := t.TempDir()
	src, remote, _ := remoteAhead(t)
	wt, gd := filepath.Join(root, "wt"), filepath.Join(root, "gd")
	gitEnv(t, root, humanEnv(), true, "clone", "-q", "--separate-git-dir="+gd, src, wt)
	if _, err := InstallGitHooks(wt); err != nil {
		t.Fatal(err)
	}
	gitEnv(t, root, humanEnv(), true, "clone", "-q", "--bare", remote, filepath.Join(root, "up.git"))
	gitEnv(t, wt, humanEnv(), true, "remote", "set-url", "origin", "../up.git")
	gitEnv(t, wt, humanEnv(), true, "fetch", "-q", "origin")
	gitEnv(t, wt, agent, true, "merge", "-q", "--ff-only", "refs/remotes/origin/main")
}

// remoteAhead is a hooked repo whose origin's main is one commit ahead, both
// fetched; evil is another remote, fetched as evil, two commits ahead.
func remoteAhead(t *testing.T) (repo, remote, evil string) {
	t.Helper()
	repo = hookedRepo(t)
	gitEnv(t, repo, humanEnv(), true, "checkout", "-q", "--", ".")
	for _, name := range []string{"remote.git", "evil.git"} {
		bare := filepath.Join(t.TempDir(), name)
		gitEnv(t, repo, humanEnv(), true, "clone", "-q", "--bare", repo, bare)
		other := filepath.Join(t.TempDir(), "other")
		gitEnv(t, repo, humanEnv(), true, "clone", "-q", bare, other)
		gitEnv(t, other, humanEnv(), true, "commit", "-q", "--allow-empty", "-m", "merged on the remote")
		if name == "evil.git" {
			gitEnv(t, other, humanEnv(), true, "commit", "-q", "--allow-empty", "-m", "not on the remote")
			evil = bare
		} else {
			remote = bare
		}
		gitEnv(t, other, humanEnv(), true, "push", "-q", "--no-verify", "origin", "main")
	}
	gitEnv(t, repo, humanEnv(), true, "remote", "add", "origin", remote)
	gitEnv(t, repo, humanEnv(), true, "remote", "add", "evil", evil)
	gitEnv(t, repo, humanEnv(), true, "fetch", "-q", "origin")
	gitEnv(t, repo, humanEnv(), true, "fetch", "-q", "evil")
	return repo, remote, evil
}

// Boundary: the reference-transaction hook before reeve is on main, and with a
// hook of the user's that it runs first.
func TestReferenceTransactionBeforeSetupAndChained(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	own := "#!/bin/sh\ncat >/dev/null\n[ \"$1\" = prepared ] && [ -e \"$(git rev-parse --git-common-dir)/refuse\" ] && exit 1\nexit 0\n"
	testenv.Write(t, filepath.Join(gitDir(t, repo), "hooks", "reference-transaction"), own)
	if err := os.Chmod(filepath.Join(gitDir(t, repo), "hooks", "reference-transaction"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	agent := append(humanEnv(), "REEVE_AGENT=1")
	testenv.Write(t, filepath.Join(repo, ".reeve", "config.yaml"), "level: standard\n")
	gitEnv(t, repo, agent, true, "add", ".reeve")
	gitEnv(t, repo, agent, true, "commit", "--no-verify", "-q", "-m", "set up reeve")
	testenv.Write(t, filepath.Join(gitDir(t, repo), "refuse"), "")
	gitEnv(t, repo, humanEnv(), false, "branch", "side")
}

// hookedRepo is a repo with reeve's git hooks and reeve set up on main, the second commit.
func hookedRepo(t *testing.T) string {
	t.Helper()
	repo := testenv.Repo(t, nil)
	if _, err := InstallGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	testenv.Write(t, filepath.Join(repo, ".reeve", "config.yaml"), "level: standard\n")
	gitEnv(t, repo, humanEnv(), true, "add", ".reeve")
	gitEnv(t, repo, humanEnv(), true, "commit", "--no-verify", "-q", "-m", "set up reeve")
	testenv.Write(t, filepath.Join(repo, ".reeve", "config.yaml"), "level: strict\n")
	return repo
}

// gitEnv runs git in dir with env; with ok it must succeed, without it
// must fail, except for a "--no-replace-objects" read, which may do either.
func gitEnv(t *testing.T, dir string, env []string, ok bool, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	if (err == nil) != ok && args[0] != "--no-replace-objects" {
		t.Fatalf("git %s: succeeded %v, want %v:\n%s", strings.Join(args, " "), err == nil, ok, out)
	}
	return strings.TrimSpace(string(out))
}
