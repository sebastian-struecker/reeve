package hook

import (
	"path/filepath"
	"strings"
	"testing"
)

// Turning reeve's checks off: the agent variables, commands the guards can't
// read, git settings that skip hooks, and git's own folder.
func TestTamperGuards(t *testing.T) {
	t.Parallel()
	facts := func(t *testing.T) *memFacts { return newFacts(t, goodConfig) }
	cases := []struct {
		cmd  string
		deny string // substring of the reason; "" means allowed
	}{
		{"git -c core.hooksPath=/dev/null commit -m x", "`core.hooksPath`"},
		{"git -c core.hookspath=/dev/null commit -m x", "`core.hookspath`"},
		{"git -c alias.p=push p", "`alias.p`"},
		{"git --config-env=alias.x=X x", "`alias.x`"},
		{"git config core.hooksPath /tmp/none", "`core.hooksPath`"},
		{"git config --global alias.up push", "`alias.up`"},
		{"git config set core.hooksPath x", "`core.hooksPath`"},
		{"git config reeve.githooks false", "`reeve.githooks`"},
		{"GIT_CONFIG_PARAMETERS=\"'core.hooksPath'='/x'\" git commit", "`GIT_CONFIG_PARAMETERS`"},
		{"GIT_CONFIG_COUNT=1 git commit", "`GIT_CONFIG_COUNT`"},
		{"env -S 'GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_VALUE_0=/dev/null git' commit -m x", "`GIT_CONFIG_COUNT`"},
		{"rm .git/hooks/pre-push", "`.git/hooks/pre-push`"},
		{"chmod -x .git/hooks/pre-push", "`.git/hooks/pre-push`"},
		{"echo x > .git/reeve/main-settings.json", "`.git/reeve/main-settings.json`"},
		{"cp /tmp/h .git/hooks/pre-commit", "`.git/hooks/pre-commit`"},
		{"echo abc > .git/refs/heads/main", "`.git/refs/heads/main`"},
		{"rm -r .git/reftable", "`.git/reftable`"},
		{"git config core.hooksPath get", "`core.hooksPath`"},
		{"git config core.hooksPath list", "`core.hooksPath`"},
		{"git config include.path /tmp/evil", "`include.path`"},
		{"git -c include.path=/tmp/evil commit -m x", "`include.path`"},
		{"git config includeIf.gitdir:/x/.path /tmp/evil", "`includeIf.gitdir:/x/.path`"},
		{"git config core.hooksPath -- --getnone", "`core.hooksPath`"},
		{"git config remote.origin.url /tmp/evil", "`remote.origin.url`"},
		{"git remote set-url origin /tmp/evil", "`git remote set-url`"},
		{"git config --edit", "the editor can write any of git's settings"},
		// Allowed.
		{"REEVE_AGENT=1 reeve done", ""},
		{`git commit -m "fix: $X"`, ""},
		{`git commit -m "$T" -m "$B"`, ""},
		{`git commit -F "$TMPDIR/msg"`, ""},
		{"git commit --amend -C HEAD", ""},
		{"xargs -I{} grep -l x {}", ""},
		{`git -C "$(git rev-parse --show-toplevel)" status`, ""},
		{"git -C $WT log", ""},
		{"git cherry-pick $SHA", ""},
		{"git rebase origin/$BASE", ""},
		{`git commit --fixup="$SHA"`, ""},
		{`git commit -am "$(cat msg)"`, ""},
		{`git commit -m"$(cat msg)"`, ""},
		{"git commit -m \"$(cat <<'EOF'\nfix: x\n\nbody\nEOF\n)\"", ""},
		{`git -C "$WT" commit -m x`, ""},
		{"export PATH=$HOME/bin:$PATH", ""},
		{"git ls-files -z | xargs -0 git rm", ""},
		{"git config get core.hooksPath", ""},
		{`git commit -m "$(cat msg.txt)"`, ""},
		{"git log --since=$(date +%F)", ""},
		{"env CI=1 grep -i todo main.go", ""},
		{"env NODE_ENV=test npx jest -i", ""},
		{"kubectl exec -c app pod -- ls", ""},
		{"grep -rn unset REEVE_AGENT", ""},
		{"local -n ref=x", ""},
		{"declare -n ref=x", ""},
		{"git config --get core.hooksPath", ""},
		{"git config user.name x", ""},
		{"git -c core.sshCommand=ssh fetch", ""},
		{"git st", ""},
		{"echo $CLAUDECODE", ""},
		{"go test ./... && echo $?", ""},
		{"cat .git/config", ""},
		{"env -P /bin git push", "`git push`"},
		{"env --argv0 x git push", "`git push`"},
		{"env FOO=1 go test ./...", ""},
	}
	for _, c := range cases {
		t.Run(c.cmd, func(t *testing.T) {
			t.Parallel()
			out := facts(t).pre(bashPayload(t, root, c.cmd))
			switch {
			case c.deny == "" && denied(out):
				t.Errorf("blocked: %+v", out)
			case c.deny != "" && !denied(out):
				t.Errorf("allowed, want a block with %q", c.deny)
			case c.deny != "" && !strings.Contains(out.Deny, c.deny):
				t.Errorf("reason %q lacks %q", out.Deny, c.deny)
			}
		})
	}
}

func TestFileToolsCantWriteGitsFolder(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"Write", "Edit"} {
		for _, p := range []string{".git/hooks/pre-push", ".git/config", ".git/reeve/decisions/x.json"} {
			out := newFacts(t, goodConfig).pre(filePayload(t, root, tool, filepath.Join(root, p)))
			if !denied(out) || !strings.Contains(out.Deny, "can't be changed") {
				t.Errorf("%s %s: %+v", tool, p, out)
			}
		}
	}
	if out := newFacts(t, goodConfig).pre(filePayload(t, root, "Write", ".git/config")); !denied(out) {
		t.Errorf("a relative path into .git: %+v", out)
	}
}

// From a linked worktree, git's folder is the main one's: still protected.
func TestTamperGuardsFromAWorktree(t *testing.T) {
	t.Parallel()
	worktree := func(t *testing.T) *memFacts {
		f := newFacts(t, goodConfig)
		f.top, f.worktrees = "/wt", []string{root}
		f.git = []string{root + "/.git", root + "/.git/worktrees/wt"}
		return f
	}
	for _, p := range []string{root + "/.git/hooks/pre-push", root + "/.git/worktrees/wt/config.worktree"} {
		if out := worktree(t).pre(filePayload(t, "/wt", "Write", p)); !denied(out) {
			t.Errorf("Write %s: %+v", p, out)
		}
	}
	if out := worktree(t).pre(bashPayload(t, "/wt", "rm "+root+"/.git/hooks/pre-commit")); !denied(out) {
		t.Errorf("rm: %+v", out)
	}
	if out := worktree(t).pre(filePayload(t, "/wt", "Write", "/wt/main.go")); denied(out) {
		t.Errorf("an ordinary file: %+v", out)
	}
}

func TestGitRemoteTamper(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cmd, want string
	}{
		{"git config remote.origin.url /tmp/evil", "remote.origin.url"},
		{"git config --global url./tmp/evil.insteadOf git@github.com:", "url./tmp/evil.insteadOf"},
		{"git config core.sshCommand ./fake-ssh", "core.sshCommand"},
		{"git config http.proxy http://x", "http.proxy"},
		{"git config branch.main.remote fork", "branch.main.remote"},
		{"git remote add fork /tmp/evil", "git remote add"},
		{"git -C sub remote set-url origin /tmp/evil", "git remote set-url"},
		{"git remote -v rename origin old", "git remote rename"},
		{"git remote rm origin", "git remote rm"},
		{"git config remote.origin.url", ""},
		{"git config set remote.origin.url /tmp/evil", "remote.origin.url"},
		{"git config --unset remote.origin.url", "remote.origin.url"},
		{"git config --add url.x.insteadOf y", "url.x.insteadOf"},
		{"git config -f .git/config remote.origin.url /tmp/evil", "remote.origin.url"},
		{"git branch -u fork/main main", "git branch --set-upstream-to"},
		{"git branch -vu fork/main main", "git branch --set-upstream-to"},
		{"git branch -ufork/main", "git branch --set-upstream-to"},
		{"git branch -f --track main fork/main", "git branch --set-upstream-to"},
		{"git branch -ft main fork/main", "git branch --set-upstream-to"},
		{"git config -e", "git config --edit"},
		{"git config --edit --global", "git config --edit"},
		{"git config edit", "git config --edit"},
		{"git checkout --track -B main fork/main", "git branch --set-upstream-to"},
		{"git switch -C main --track fork/main", "git branch --set-upstream-to"},
		{"git branch --set-upstream-to=fork/main", "git branch --set-upstream-to"},
		// Allowed: reading, other keys and branches, and -c, which reeve's
		// git hook doesn't read.
		{"git config --get remote.origin.url", ""},
		{"git config --show-origin remote.origin.url", ""},
		{"git config -f other.cfg remote.origin.url", ""},
		{"git branch -u origin/feature/x feature/x", ""},
		{"git branch -d feature/x", ""},
		{"git branch -t feature/y origin/main", ""},
		{"git branch -v", ""},
		{"git checkout -b feature/y --track origin/main", ""},
		{"git switch main", ""},
		{"git checkout -B main", ""},
		{"git config branch.feature/x.remote origin", ""},
		{"git remote -v", ""},
		{"git remote get-url origin", ""},
		{"git remote show origin", ""},
		{"git -c url.x.insteadOf=y fetch", ""},
		{"git fetch origin", ""},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			t.Parallel()
			cmd := effective(ParseCommands(tc.cmd))[0]
			got, ok := gitRemoteTamper(cmd)
			if ok != (tc.want != "") || ok && got != tc.want {
				t.Errorf("gitRemoteTamper(%q) = %q, %v; want %q", tc.cmd, got, ok, tc.want)
			}
		})
	}
}

func TestGitConfigTamper(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		cmd, want string
	}{
		{"git -c core.hooksPath=x commit", "core.hooksPath"},
		{"git -ccore.hooksPath=x commit", "core.hooksPath"},
		{"git --config-env=alias.x=X x", "alias.x"},
		{"git -C sub -c reeve.githooks=false commit", "reeve.githooks"},
		{"git config core.hooksPath x", "core.hooksPath"},
		{"git config --get core.hooksPath", ""},
		{"git config get core.hooksPath", ""},
		{"git config -- core.hooksPath", ""}, // a read
		{"git config -- core.hooksPath x", "core.hooksPath"},
		{"git config user.name x", ""},
		{"GIT_CONFIG_COUNT=1 git commit", "GIT_CONFIG_COUNT"},
		{"env -S 'echo x GIT_CONFIG_COUNT=1 y' z", "GIT_CONFIG_COUNT"},
		{"env -S 'GIT_CONFIG_COUNT=1 git' commit", "GIT_CONFIG_COUNT"},
		{"git -c core.sshCommand=ssh fetch", ""},
		{"ls -c core.hooksPath=x", ""},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			t.Parallel()
			cmd := effective(ParseCommands(tc.cmd))[0]
			got, ok := gitConfigTamper(cmd)
			if ok != (tc.want != "") || ok && got != tc.want {
				t.Errorf("gitConfigTamper(%q) = %q, %v; want %q", tc.cmd, got, ok, tc.want)
			}
		})
	}
}
