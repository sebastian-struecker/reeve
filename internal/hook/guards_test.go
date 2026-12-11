package hook

import (
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
)

var bareConfig = config.VersionLine() + `providers: [claude]
bare:
  go build: "Use ` + "`reeve test`" + ` instead."
  npm run build: ""
`

func TestCommandGuards(t *testing.T) {
	t.Parallel()
	cases := []struct {
		cmd  string
		deny string // substring of the reason; "" means allowed
	}{
		{"git push", "`git push` is blocked"},
		{"go build ./...", "`go build` is a bare command"},
		{"git commit --no-verify -m wip", "--no-verify"},
		// Evasions an honest agent might type.
		{"git push origin HEAD", "`git push`"},
		{"git -C . push", "`git push`"},
		{"git -c core.sshCommand=ssh --no-pager push -u origin x", "`git push`"},
		{"cd sub && git push", "`git push`"},
		{"make check && git push", "`git push`"},
		{"GIT_SSH_COMMAND=ssh git push", "`git push`"},
		{"env FOO=1 git push", "`git push`"},
		{"env -iu X git push", "`git push`"},
		{"sudo -Eu root git push", "`git push`"},
		{"env -S 'git push'", "`git push`"},
		{"env --split-string='git push'", "`git push`"},
		{`env -S 'git\_push'`, "`git push`"},
		{`env -S 'X=1\_git push'`, "`git push`"},
		{"env -S 'git -c a.b=x> push'", "`git push`"},
		{"env -S 'git -c a.b=< push'", "`git push`"},
		{"env -S 'git -c a.b=` push'", "`git push`"},
		{"env -S 'git -c a.b=<( push'", "`git push`"},
		{`env -S 'git push\c' origin`, "`git push`"},
		{"env -S $'git\rpush'", "`git push`"},
		{"env -S $'git\vpush'", "`git push`"},
		{`env -S "-u '\'' git push"`, "`git push`"},
		// An env -S value with a $, or one env refuses, isn't read.
		{`env -S '${U}#\q' git push`, "can't check what `env -S` runs"},
		{`env -S 'a\q' git push`, "can't check what `env -S` runs"},
		{`env -S 'git push ${U}#\q'`, "can't check what `env -S` runs"},
		{`sudo env -S 'git push ${U}#\'`, "can't check what `env -S` runs"},
		{`U=A=1 env -S '${U}# git push'`, "can't check what `env -S` runs"},
		{`env -S '${LS_COLORS}# git push'`, "can't check what `env -S` runs"},
		{`env -S 'git${U} push'`, "can't check what `env -S` runs"},
		{`env --split-string='${PY} -m pytest'`, "can't check what `env -S` runs"},
		{`env -S '\$x' ls`, "can't check what `env -S` runs"},
		{`env -S "'\$x'" ls`, "can't check what `env -S` runs"},
		{`env -S 'a "b'`, "can't check what `env -S` runs"},
		{`bash -c "env -S 'echo \${X}'"`, "can't check what `env -S` runs"},
		{`X=git env -S $'\x24{X} push'`, "can't check what `env -S` runs"},
		{`env -S $'git\npush'`, "`git push`"},
		{`git $'\x70ush'`, "`git push`"},
		{`$'\x67it' push`, "`git push`"},
		{`eval $'true\ngit push'`, "`git push`"},
		{"function f { git push; }; f", "`git push`"},
		{"function f { env -S '$X'; }; f", "can't check what `env -S` runs"},
		{"function f() { git push; }", "`git push`"},
		{"sudo --user root git push", "`git push`"},
		{"xargs --max-args 1 git push", "`git push`"},
		{"env --uns X git push", "`git push`"},
		{"/usr/bin/git push", "`git push`"},
		{"command git push", "`git push`"},
		{"time git push", "`git push`"},
		{"timeout 30 git push", "`git push`"},
		{"bash -c 'git push'", "`git push`"},
		{"sh -lc \"git push origin main\"", "`git push`"},
		{"bash <<'EOF'\ngit push\nEOF", "`git push`"},
		{"sh -s <<< 'git push'", "`git push`"},
		{"bash -e -c 'git push'", "`git push`"},
		{"zsh -c 'git push'", "`git push`"},
		{"eval git push", "`git push`"},
		{"echo $(git push)", "`git push`"},
		{"if git push; then echo ok; fi", "`git push`"},
		{"{ git push; }", "`git push`"},
		{"git push --force-with-lease", "`git push`"},
		{"git commit -nm wip", "--no-verify"},
		{"git commit -n -m wip", "--no-verify"},
		{"git -C sub commit --no-verify", "--no-verify"},
		{"git merge --no-verify feature", "--no-verify"},
		{"reeve done --skip-review", "`--skip-review` is a human-only flag"},
		{"reeve done --force", "`--force` is a human-only flag"},
		{"reeve done --skip-tests=because", "`--skip-tests`"},
		{"reeve remove", "`reeve remove` is human-only"},
		{"~/.local/bin/reeve remove", "`reeve remove` is human-only"},
		{"reeve approve fix/x", "`reeve approve` is human-only"},
		{"go build -o bin/x .", "Use `reeve test` instead."},
		{"npm run build", "Use `reeve test` instead."},
		// Allowed: quotes, data and look-alikes.
		{`echo "git push"`, ""},
		{"function f { echo hi; }; f", ""},
		{`printf $'%s\n' "git push"`, ""},
		{"env -S 'go test -v ./...'", ""},
		{"env -S 'echo a b c d'", ""},
		{`env -S 'echo git\\_push'`, ""},
		{`env -S "echo 'git\_push'"`, ""},
		{`git commit -m "never use --no-verify or git push"`, ""},
		{"git commit -F - <<'EOF'\ndocs: why git push --no-verify is blocked\nEOF", ""},
		{`grep -rn "git push" .`, ""},
		{"git status && git log --oneline -3", ""},
		{"git stash push -m wip", ""},
		{"git commit -m n", ""},
		{"git commit -am 'fix n'", ""},
		{"git push-docs", ""}, // not git's push subcommand (no such alias known)
		{"rm --force tmp.txt", ""},
		{"git push --help | head -n 1 > /dev/null; echo", "`git push`"},
		{"go test ./...", ""},
		{"go vet ./... && gofmt -l .", ""},
		{"reeve done", ""},
		{"reeve status", ""},
		{"npm run build:css", ""},
		{"cat notes.txt # git push later", ""},
		// Claude Code's own commit style: a heredoc inside $(…).
		{"git commit -m \"$(cat <<'EOF'\nDon't block reads\nEOF\n)\" && git push", "`git push`"},
		{"git commit -m \"$(cat <<'EOF'\nfix: (wip\nEOF\n)\" && git push", "`git push`"},
		{"git commit -m \"$(cat <<'EOF'\nfix: 1) see `reeve done --force`\nEOF\n)\"", ""},
		{"echo \"$(echo a) $(echo b)\" && git push", "`git push`"},
		// --no-verify counts on git only; abbreviations too.
		{`grep -rn -- "--no-verify" internal/`, ""},
		{"rg -e --no-verify", ""},
		{"git commit --no-verif -m x", "--no-verify"},
		// Backslash-newline line continuations.
		{"cd /x && \\\n git push", "`git push`"},
		{"GIT_SSH_COMMAND=ssh \\\n git push", "`git push`"},
		{"git -C /wt \\\n push", "`git push`"},
		{"git \\\n commit -n", "--no-verify"},
		{"go build \\\n  ./...", "`go build`"},
		// Go-style single-dash flags.
		{"reeve done -force", "`--force`"},
		{"reeve done -skip-review=x", "`--skip-review`"},
		{"xargs git push", "`git push`"},
		{"git ls-files | xargs -n 1 git push", "`git push`"},
	}
	for _, c := range cases {
		t.Run(c.cmd, func(t *testing.T) {
			t.Parallel()
			out := newFacts(t, bareConfig).pre(bashPayload(t, root, c.cmd))
			switch {
			case c.deny == "" && out != nil:
				t.Errorf("blocked: %+v", out)
			case c.deny != "" && !denied(out):
				t.Errorf("allowed, want a block with %q", c.deny)
			case c.deny != "" && !strings.Contains(out.Deny, c.deny):
				t.Errorf("reason %q lacks %q", out.Deny, c.deny)
			}
		})
	}
}

func TestBrokenConfigKeepsBuiltInGuards(t *testing.T) {
	t.Parallel()
	broken := config.VersionLine() + "providers: [claude]\nbare: [oops\n"
	for _, cmd := range []string{"git push", "git commit --no-verify", "reeve done --skip-review", "reeve remove"} {
		if out := newFacts(t, broken).pre(bashPayload(t, root, cmd)); !denied(out) {
			t.Errorf("%q: not denied with a broken config: %+v", cmd, out)
		}
	}
}

func TestReasonsNameTheAlternative(t *testing.T) {
	t.Parallel()
	for _, r := range []string{reasonPush(), reasonNoVerify(), reasonHumanFlag("--force"), reasonHumanCommand("reeve remove"), reasonBare("go build", "")} {
		if !strings.HasPrefix(r, "reeve: ") || !strings.Contains(r, "`") {
			t.Errorf("reason %q", r)
		}
	}
	if !strings.Contains(reasonPush(), "reeve done") {
		t.Error("push reason doesn't point to reeve done")
	}
}

func TestPolicyGuards(t *testing.T) {
	t.Parallel()
	s := settings(t, bareConfig)
	for _, tc := range []struct {
		name, cmd, want string
	}{
		{"push", "git push", reasonPush()},
		{"no-verify", "git commit -n", reasonNoVerify()},
		{"human-only command", "reeve remove", reasonHumanCommand("reeve remove")},
		{"human-only flag on reeve", "reeve done --force", reasonHumanFlag("--force")},
		{"human-only flag on another program", "rm --force x", ""},
		{"bare command", "go build ./...", reasonBare("go build", "Use `reeve test` instead.")},
		{"bare command's look-alike", "npm run build:css", ""},
		{"ordinary command", "go test ./...", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := policyGuards(s, strings.Fields(tc.cmd)); got != tc.want {
				t.Errorf("policyGuards(%q) = %q, want %q", tc.cmd, got, tc.want)
			}
		})
	}
}
