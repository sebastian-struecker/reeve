package sync

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/gitx"
)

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
