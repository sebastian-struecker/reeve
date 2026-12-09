package sync

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
)

// Git hooks back the plugin's hooks, and stand in for them with a tool that
// has none: at commit and push they stop what the hooks stop at each call. A hook already there moves
// to <name>.pre-reeve and still runs first; reeve remove puts it back.

const hookMarker = "# reeve git hook"

// hookVersion goes up with every change to the hooks' text (a test holds it
// to that), so reeve start rewrites only an older reeve's hooks: never a newer
// reeve's, nor one edited by hand since this reeve wrote it.
const hookVersion = 3

var versionLine = regexp.MustCompile(`(?m)^` + hookMarker + ` version: ([0-9]+)$`)

// versionOf is 0 for a hook from before the versions.
func versionOf(hook []byte) int {
	m := versionLine.FindSubmatch(hook)
	if m == nil {
		return 0
	}
	v, _ := strconv.Atoi(string(m[1]))
	return v
}

const prevSuffix = ".pre-reeve"

// The pre-push messages: an agent's push that updates no ref, an agent
// pushing main, and every other push it stops.
const (
	prePushNothingMsg = "reeve: this push updates no ref (it is up to date, or git rejects it). An agent pushes its session branch with reeve done; a human updates main."
	prePushMainMsg    = "reeve: an agent may not push main: reeve reads its rules from there. Finish the work on a session branch (reeve start) with reeve done; a human updates main."
	prePushSessionMsg = "reeve: push with `reeve done`: it runs the checks and the review, then pushes the branch. A human who means to push this by hand: git push --no-verify"
)

// gitHooks: pre-push stops a push of a session branch, and any push an agent
// runs, unless reeve done makes it; a human pushes other branches as usual.
var gitHooks = sync.OnceValue(func() map[string]string {
	return map[string]string{
		"pre-push": `#!/bin/sh
` + hookMarker + ` (reeve init; reeve remove takes it out).
` + hookMarker + ` version: ` + strconv.Itoa(hookVersion) + `
# A session branch, and any push an agent runs, goes through reeve done, which
# runs the checks and the review first.
input=$(cat)
prev="$(dirname "$0")/pre-push` + prevSuffix + `"
if [ -x "$prev" ]; then
	if [ -n "$input" ]; then printf '%s\n' "$input"; fi | "$prev" "$@" || exit $?
fi
[ "$` + gitx.DonePushEnv + `" = 1 ] && exit 0
` + agentTest() + `
if [ -z "$agent" ]; then
	# A push is a session's when it pushes to or from a session branch, or
	# pushes commits holding a session's unmerged tip (a copy, a sha, a
	# detached HEAD). Each line: <local ref> <local sha> <remote ref> <remote sha>.
	sessions=$(git config --get-regexp '^branch\..*\.reeve-type$' | sed 's/^branch\.\(.*\)\.reeve-type .*$/\1/')
	printf '%s\n' "$input" | {
		while read -r lref lsha rref _; do
			for b in $sessions; do
				[ "$lref" = "refs/heads/$b" ] || [ "$rref" = "refs/heads/$b" ] && exit 1
				tip=$(git rev-parse -q --verify "refs/heads/$b^{commit}") || continue
				git merge-base --is-ancestor "$tip" refs/heads/main 2>/dev/null && continue
				case "$lsha" in *[!0]*) git merge-base --is-ancestor "$tip" "$lsha" 2>/dev/null && exit 1 ;; esac
			done
		done
		exit 0
	} && exit 0
fi
# git hands an up-to-date ref, and one it will reject, to no hook, so input
# can be empty. Of the refs on a line, only the remote one has a space before it.
if [ -n "$agent" ]; then
	[ -z "$input" ] && { echo '` + prePushNothingMsg + `' >&2; exit 1; }
	case "$input" in *" refs/heads/main "*) echo '` + prePushMainMsg + `' >&2; exit 1 ;; esac
fi
echo '` + prePushSessionMsg + `' >&2
exit 1
`,
		"pre-commit": `#!/bin/sh
` + hookMarker + ` (reeve init; reeve remove takes it out).
` + hookMarker + ` version: ` + strconv.Itoa(hookVersion) + `
# A commit passes reeve check first; it prints only what fails.
prev="$(dirname "$0")/pre-commit` + prevSuffix + `"
if [ -x "$prev" ]; then "$prev" "$@" || exit $?; fi
# Until reeve is set up on main (the commit that sets it up), there's nothing to check.
git --no-replace-objects cat-file -e refs/heads/main:.reeve/config.yaml 2>/dev/null || exit 0
command -v reeve >/dev/null 2>&1 || { echo 'reeve git hook: reeve not on PATH; install reeve, or run reeve remove' >&2; exit 1; }
exec reeve check --quiet
`,
		"reference-transaction": `#!/bin/sh
` + hookMarker + ` (reeve init; reeve remove takes it out).
` + hookMarker + ` version: ` + strconv.Itoa(hookVersion) + `
# reeve reads its rules from main, so an agent may not move main (commit, reset,
# merge, update-ref, delete); its work goes on a session branch. It may
# fast-forward main to the remote's main, as reeve clean and reeve start do.
input=$(cat)
prev="$(dirname "$0")/reference-transaction` + prevSuffix + `"
if [ -x "$prev" ]; then
	if [ -n "$input" ]; then printf '%s\n' "$input"; fi | "$prev" "$@" || exit $?
fi
[ "$1" = prepared ] || exit 0
` + agentTest() + `
[ -n "$agent" ] || exit 0
# Replacements could fake main's tree, so main is read without them.
git() { command git --no-replace-objects "$@"; }
cur=$(git rev-parse -q --verify refs/heads/main)
# Until reeve is set up on main (the commit that sets it up), there are no rules
# to keep. reeve init needs main, so a missing main was deleted: it counts.
[ -n "$cur" ] && ! git cat-file -e refs/heads/main:.reeve/config.yaml 2>/dev/null && exit 0
# On older git a symbolic main could move with the branch it names.
if git symbolic-ref -q refs/heads/main >/dev/null; then
	echo 'reeve: main is a symbolic ref, so an agent may not update refs until a human makes it a branch again.' >&2
	exit 1
fi
common=$(CDPATH= cd -P -- "$(git rev-parse --git-common-dir)" && pwd -P) || exit 1
packed="$common/packed-refs"
# The main worktree, as git lists it first and reeve reads a relative remote
# URL from (reeve clean fetches there).
top=$(env -i PATH="$PATH" GIT_DIR="$common" git worktree list --porcelain </dev/null | sed -n '1s/^worktree //p')
# clean_git runs git on this clone from there, with none of the settings or
# programs the agent's command carries in (-c, GIT_SSH_COMMAND, another
# HOME, ...).
clean_git() {
	[ -n "$top" ] || return 1
	u=$(id -un) || return 1
	case "$u" in ''|*[!A-Za-z0-9._-]*) return 1 ;; esac
	eval "home=~$u"
	n=$#
	for v in SSH_AUTH_SOCK TMPDIR http_proxy https_proxy HTTP_PROXY HTTPS_PROXY all_proxy ALL_PROXY no_proxy NO_PROXY; do
		x=$(printenv "$v") && set -- "$@" "$v=$x"
	done
	set -- "$@" PATH="$PATH" HOME="$home" GIT_DIR="$common" git
	# Move git's own arguments, the first n, behind the environment.
	while [ "$n" -gt 0 ]; do set -- "$@" "$1"; shift; n=$((n - 1)); done
	(CDPATH= cd -P -- "$top" && env -i "$@" </dev/null)
}
# The remote is picked as reeve done picks main's: branch.main.remote, origin,
# or the only one, and asked live.
remote_main() {
	remotes=$(clean_git remote) || return 1
	r=$(clean_git config --local branch.main.remote)
	if [ -n "$r" ] && printf '%s\n' "$remotes" | grep -qxF -- "$r"; then :
	elif printf '%s\n' "$remotes" | grep -qx origin; then r=origin
	elif [ "$(printf '%s\n' "$remotes" | grep -c .)" = 1 ]; then r=$remotes
	else return 1
	fi
	clean_git ls-remote -- "$r" refs/heads/main | cut -f1
}
# fast_forward <new>: new is the remote's main, and main only moves on from
# where it is (git hands update-ref's move without an old value as zeros).
fast_forward() {
	[ -n "$cur" ] || return 1
	git merge-base --is-ancestor "$cur" "$1" 2>/dev/null || return 1
	[ "$1" = "$(remote_main)" ]
}
printf '%s\n' "$input" | {
	while read -r old new ref; do
		[ "$ref" = refs/heads/main ] || continue
		[ "$new" = "$cur" ] && continue
		# pack-refs (gc, maintenance) deletes the loose main once packed-refs holds it.
		case "$new" in *[!0]*) ;; *)
			[ "$old" = "$cur" ] && grep -qx "$cur refs/heads/main" "$packed" 2>/dev/null && continue ;;
		esac
		fast_forward "$new" && continue
		exit 1
	done
	exit 0
} && exit 0
echo 'reeve: an agent may not move main, except to fast-forward it to the remote'"'"'s main, as reeve clean does: reeve reads its rules from there. Work on a session branch (reeve start) and finish with reeve done.' >&2
exit 1
`,
	}
})

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// agentTest sets agent when REEVE_AGENT=1 or a provider's agent_env is set, as
// state.InAgent decides.
func agentTest() string {
	lines := []string{"agent=", `[ "$REEVE_AGENT" = 1 ] && agent=1`}
	for _, p := range provider.All() {
		for _, v := range p.AgentEnv {
			if envName.MatchString(v) {
				lines = append(lines, `[ -n "$`+v+`" ] && agent=1`)
			}
		}
	}
	return strings.Join(lines, "\n")
}

var GitHookNames = []string{"pre-commit", "pre-push", "reference-transaction"}

// ErrHooksPath: another tool owns this clone's hooks.
var ErrHooksPath = errors.New("core.hooksPath is set")

// hooksDir: reeve writes only to git's own hooks folder; a core.hooksPath
// folder is usually tracked, or another tool's.
func hooksDir(root string) (string, error) {
	if p, _, _ := gitx.ConfigLookup(root, "core.hooksPath"); p != "" {
		return "", fmt.Errorf("%w (%s), so reeve won't write git hooks there; call `reeve check --quiet` from your pre-commit hook and refuse pushes without %s=1 in your pre-push hook, and an agent's update of refs/heads/main in your reference-transaction hook", ErrHooksPath, p, gitx.DonePushEnv)
	}
	d, err := gitx.FindDirs(root)
	if err != nil {
		return "", err
	}
	return filepath.Join(d.Common, "hooks"), nil
}

func isReeveHook(path string) bool {
	b, err := os.ReadFile(path)
	return err == nil && bytes.Contains(b, []byte(hookMarker))
}

// InstallGitHooks returns the hooks' paths; running it again updates them.
func InstallGitHooks(root string) ([]string, error) {
	dir, err := hooksDir(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var out []string
	for _, name := range GitHookNames {
		p := filepath.Join(dir, name)
		if fsx.Present(p) && !isReeveHook(p) {
			if fsx.Present(p + prevSuffix) {
				return out, fmt.Errorf("%s and %s both exist; merge them by hand, then run reeve init --git-hooks again", p, p+prevSuffix)
			}
			if err := os.Rename(p, p+prevSuffix); err != nil {
				return out, err
			}
		}
		if err := writeHook(p, gitHooks()[name]); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	// Only once they are in: a failed install keeps the opt-out.
	return out, gitx.ConfigUnset(root, optOutKey)
}

// RemoveGitHooks also puts back the hooks they replaced.
func RemoveGitHooks(root string) ([]string, error) {
	dir, err := hooksDir(root)
	if err != nil {
		return nil, nil // reeve never wrote there
	}
	var out []string
	var errs []error
	for _, name := range GitHookNames {
		p := filepath.Join(dir, name)
		if !isReeveHook(p) {
			continue
		}
		if err := os.Remove(p); err != nil {
			errs = append(errs, err)
			continue
		}
		out = append(out, p)
		if fsx.Present(p + prevSuffix) {
			errs = append(errs, os.Rename(p+prevSuffix, p))
		}
	}
	return out, errors.Join(errs...)
}

// optOutKey, set by reeve init --no-git-hooks, keeps reeve from asking for git
// hooks in this clone.
const optOutKey = "reeve.githooks"

// OptOutGitHooks: this clone goes without git hooks, and drift stops asking.
func OptOutGitHooks(root string) error { return gitx.ConfigSet(root, optOutKey, "false") }

// GitHooksWanted: reeve could install its hooks here and the clone didn't opt out.
func GitHooksWanted(root string) bool {
	if _, err := hooksDir(root); err != nil {
		return false
	}
	v, _, err := gitx.ConfigGet(root, optOutKey)
	return err == nil && !isFalse(v)
}

// isFalse: git reads v as false.
func isFalse(v string) bool {
	return slices.Contains([]string{"false", "no", "off", "0"}, strings.ToLower(v))
}

// HooksRedirected: reeve's hooks are in git's own folder but core.hooksPath
// sends git elsewhere, so they don't run; path is that setting. A clone that
// opted out doesn't count.
func HooksRedirected(root string) (path string, redirected bool) {
	p, _, _ := gitx.ConfigLookup(root, "core.hooksPath")
	if p == "" {
		return "", false
	}
	if v, _, _ := gitx.ConfigGet(root, optOutKey); isFalse(v) {
		return "", false
	}
	d, err := gitx.FindDirs(root)
	if err != nil {
		return "", false
	}
	for _, name := range GitHookNames {
		if isReeveHook(filepath.Join(d.Common, "hooks", name)) {
			return p, true
		}
	}
	return "", false
}

// UnsetHooksPath says where core.hooksPath is set and how to unset it.
func UnsetHooksPath(root string) string {
	scope, _ := gitx.ConfigScope(root, "core.hooksPath")
	switch scope {
	case "global", "system", "worktree":
		return fmt.Sprintf("it is set in your %s git config; unset it: git config --%s --unset core.hooksPath", scope, scope)
	case "command":
		return "it comes from GIT_CONFIG_* or git -c; drop that"
	}
	return "unset it: git config --unset core.hooksPath"
}

// GitHooks also reports whether one is missing or not this reeve's.
func GitHooks(root string) (installed, stale bool) {
	dir, err := hooksDir(root)
	if err != nil {
		return false, false
	}
	return hookState(readHooks(dir), gitHooks())
}

// readHooks holds the hooks that could be read, by name.
func readHooks(dir string) map[string][]byte {
	got := map[string][]byte{}
	for _, name := range GitHookNames {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			got[name] = b
		}
	}
	return got
}

// RefreshGitHooks rewrites the hooks an older reeve wrote in this clone, so a
// change to their text needs no reeve init --git-hooks. It adds no hook and
// leaves another tool's, a newer reeve's and a hand-edited one alone; it
// returns the paths it rewrote.
func RefreshGitHooks(root string) ([]string, error) {
	dir, err := hooksDir(root)
	if err != nil {
		return nil, nil // reeve never wrote there
	}
	var out []string
	for _, name := range outdatedHooks(readHooks(dir), gitHooks()) {
		p := filepath.Join(dir, name)
		if err := writeHook(p, gitHooks()[name]); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, nil
}

// writeHook replaces the hook in one rename, so a git running it meanwhile
// never reads half of it: an empty pre-push would let a push through. A
// symlinked hook keeps its link; the file it points to changes.
func writeHook(path, text string) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".reeve-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // fails harmlessly once renamed
	_, err = f.WriteString(text)
	if err = errors.Join(err, f.Chmod(0o755), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// outdatedHooks are the hooks in got that carry reeve's marker and an older
// version than want's.
func outdatedHooks(got map[string][]byte, want map[string]string) []string {
	var out []string
	for _, name := range GitHookNames {
		if b, ok := got[name]; ok && bytes.Contains(b, []byte(hookMarker)) && versionOf(b) < versionOf([]byte(want[name])) {
			out = append(out, name)
		}
	}
	return out
}

// hookState: got holds the hooks that could be read, by name.
func hookState(got map[string][]byte, want map[string]string) (installed, stale bool) {
	for _, name := range GitHookNames {
		b, ok := got[name]
		switch {
		case ok && string(b) == want[name]:
			installed = true
		case ok && bytes.Contains(b, []byte(hookMarker)):
			installed, stale = true, true
		default:
			stale = true
		}
	}
	return installed, installed && stale
}
