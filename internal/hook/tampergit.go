package hook

import (
	"path/filepath"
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
		return gitConfigWrite(rest)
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

// gitConfigWrite: `git config` setting a hook key; reading one is fine.
func gitConfigWrite(rest []string) (string, bool) {
	reads := false
	key := ""
	for i, a := range rest {
		if a == "--" {
			if key == "" && i+1 < len(rest) && hookKey(rest[i+1]) {
				key = rest[i+1]
			}
			break
		}
		switch {
		case i == 0 && (a == "get" || a == "list"): // the subcommand, not a value
			reads = true
		case a == "-l" || a == "--list" || strings.HasPrefix(a, "--get"):
			reads = true
		case !strings.HasPrefix(a, "-") && key == "" && hookKey(a):
			key = a
		}
	}
	return key, key != "" && !reads
}
