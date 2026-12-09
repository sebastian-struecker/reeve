package hook

import (
	"path/filepath"
	"slices"
	"strings"
)

// hookKey: the git settings that skip hooks or redefine a command, the
// includes that could carry them in, and reeve's own (reeve.githooks opts a clone
// out of its hooks).
func hookKey(key string) bool {
	k := strings.ToLower(key)
	for _, p := range []string{"alias.", "reeve.", "include.", "includeif."} {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return k == "core.hookspath"
}

// gitConfigTamper: `git -c core.hooksPath=…`, `--config-env alias.x=…`,
// `git config core.hooksPath …` (unless it only reads), and the GIT_CONFIG_*
// variables that carry settings in.
func gitConfigTamper(c Cmd) (string, bool) {
	for _, word := range append(append([]string{}, c.Stripped...), c.Words...) {
		if name, _, ok := strings.Cut(word, "="); ok && isAssignment(word) && strings.HasPrefix(name, "GIT_CONFIG") {
			return name, true
		}
	}
	w := c.Words
	if len(w) == 0 || filepath.Base(w[0]) != "git" {
		return "", false
	}
	if key, ok := gitConfigOption(w[1:]); ok {
		return key, true
	}
	if sub, rest := gitSub(w[1:]); sub == "config" {
		return gitConfigWrite(rest, hookKey)
	}
	return "", false
}

// remoteKey: the settings that say which remote holds main and how git reaches
// it. reeve's git hook lets an agent move main to the remote's main, so they
// are the human's. The hook reads them without the agent's -c.
func remoteKey(key string) bool {
	k := strings.ToLower(key)
	for _, p := range []string{"remote.", "url.", "http."} {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return k == "core.sshcommand" || k == "core.gitproxy" || k == "branch.main.remote"
}

// gitRemoteTamper: `git config` setting a remote key, or `git remote` adding,
// renaming, removing or re-pointing a remote.
func gitRemoteTamper(c Cmd) (string, bool) {
	w := c.Words
	if len(w) == 0 || filepath.Base(w[0]) != "git" {
		return "", false
	}
	sub, rest := gitSub(w[1:])
	switch sub {
	case "config":
		return gitConfigWrite(rest, remoteKey)
	case "branch", "checkout", "switch":
		return gitBranchUpstream(rest)
	case "remote":
		for len(rest) > 0 && (rest[0] == "-v" || rest[0] == "--verbose") {
			rest = rest[1:]
		}
		if len(rest) > 0 && slices.Contains([]string{"add", "set-url", "rename", "remove", "rm"}, rest[0]) {
			return "git remote " + rest[0], true
		}
	}
	return "", false
}

// gitConfigOption finds a hook key among git's -c and --config-env options.
func gitConfigOption(args []string) (string, bool) {
	for i := 0; i < len(args) && strings.HasPrefix(args[i], "-"); i++ {
		a, next := args[i], ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		switch {
		case a == "-c" || a == "--config-env":
			if key, _, _ := strings.Cut(next, "="); hookKey(key) {
				return key, true
			}
			i++
		case strings.HasPrefix(a, "-c") || strings.HasPrefix(a, "--config-env="):
			v := strings.TrimPrefix(strings.TrimPrefix(a, "--config-env="), "-c")
			if key, _, _ := strings.Cut(v, "="); hookKey(key) {
				return key, true
			}
		case gitGlobalWithValue[a]:
			i++
		}
	}
	return "", false
}

// gitConfigWrite: `git config` setting a key guarded says so. Reading one
// is fine: get, list, --get*, or a key without a value. Editing the file
// (an editor the agent picks can write anything) is never fine.
func gitConfigWrite(rest []string, guarded func(string) bool) (string, bool) {
	words, mode := configWords(rest)
	if mode == "edit" || len(words) > 0 && words[0] == "edit" {
		return "git config --edit", true
	}
	if len(words) > 0 && mode == "" {
		switch words[0] {
		case "get", "list":
			mode, words = "read", words[1:]
		case "set", "unset", "rename-section", "remove-section":
			mode, words = "write", words[1:]
		}
	}
	if len(words) == 0 || !guarded(words[0]) || mode == "read" {
		return "", false
	}
	if mode == "write" || len(words) > 1 {
		return words[0], true
	}
	return "", false
}

// configValueFlags are git config's options that take the next word.
var configValueFlags = map[string]bool{"-f": true, "--file": true, "--blob": true, "--type": true, "--default": true, "--comment": true, "--value": true}

// configWords: git config's words that aren't options, and "read" or "write"
// when an option says which it does.
func configWords(rest []string) (words []string, mode string) {
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		switch {
		case a == "--":
			return append(words, rest[i+1:]...), mode
		case a == "-l" || a == "--list" || strings.HasPrefix(a, "--get"):
			mode = "read"
		case a == "-e" || a == "--edit":
			mode = "edit"
		case a == "--add" || a == "--replace-all" ||
			strings.HasPrefix(a, "--unset") || a == "--rename-section" || a == "--remove-section":
			mode = "write"
		case configValueFlags[a]:
			i++
		case !strings.HasPrefix(a, "-"):
			words = append(words, a)
		}
	}
	return words, mode
}

// gitBranchUpstream: `git branch -u <upstream> main`, --set-upstream-to, or
// --track on main (also `git checkout -B main --track …`, `git switch -C`)
// writes branch.main.remote. -u without a branch named sets
// the current one's, which may be main.
func gitBranchUpstream(rest []string) (string, bool) {
	upstream, track, named := false, false, []string{}
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		switch {
		case a == "--set-upstream-to" || a == "--unset-upstream":
			upstream = true
			if a == "--set-upstream-to" {
				i++
			}
		case strings.HasPrefix(a, "--set-upstream-to="):
			upstream = true
		case a == "--track" || strings.HasPrefix(a, "--track="):
			track = true
		case len(a) > 1 && a[0] == '-' && a[1] != '-':
			u, t, takesNext := shortBranchFlags(a[1:])
			upstream, track = upstream || u, track || t
			if takesNext {
				i++
			}
		case !strings.HasPrefix(a, "-"):
			named = append(named, a)
		}
	}
	onMain := slices.Contains(named, "main")
	if upstream && (len(named) == 0 || onMain) || track && onMain {
		return "git branch --set-upstream-to", true
	}
	return "", false
}

// shortBranchFlags reads a bundle such as -vu: -u's upstream is the rest of
// the bundle, or the next word when -u ends it.
func shortBranchFlags(bundle string) (upstream, track, takesNext bool) {
	for i, c := range bundle {
		switch c {
		case 't':
			track = true
		case 'u':
			return true, track, i == len(bundle)-1
		}
	}
	return false, track, false
}
