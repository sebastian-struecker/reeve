package sync

import (
	"regexp"
	"strconv"
	"strings"
	"sync"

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
