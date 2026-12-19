package gitx

import (
	"errors"
	"os/exec"
	"strings"
)

// exitCode returns -1 when err isn't an exit.
func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}

// yes reads the answer of a git command that exits 1 for no.
func yes(err error) (bool, error) {
	switch {
	case err == nil:
		return true, nil
	case exitCode(err) == 1:
		return false, nil
	}
	return false, err
}

func ConfigGet(dir, key string) (string, bool, error) {
	return configGet(dir, "--local", "--get", key)
}

func configGet(dir string, args ...string) (string, bool, error) {
	out, err := run(dir, append([]string{"config"}, args...)...)
	if found, err := yes(err); !found {
		return "", false, err
	}
	return strings.TrimSpace(string(out)), true, nil
}

func ConfigSet(dir, key, value string) error {
	_, err := runLocked(dir, "config", "--local", key, value)
	return err
}

// ConfigUnset accepts an absent key.
func ConfigUnset(dir, key string) error {
	_, err := runLocked(dir, "config", "--local", "--unset-all", key)
	if exitCode(err) == 5 {
		return nil
	}
	return err
}

// ConfigGetRegexp returns the local entries whose names match, as name →
// value (last value wins).
func ConfigGetRegexp(dir, re string) (map[string]string, error) {
	out, err := run(dir, "config", "--local", "--null", "--get-regexp", re)
	if exitCode(err) == 1 {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	return parseConfigNull(out), nil
}

// parseConfigNull reads --null records, "name\nvalue\x00".
func parseConfigNull(out []byte) map[string]string {
	m := map[string]string{}
	for _, rec := range splitNUL(out) {
		name, value, _ := strings.Cut(rec, "\n")
		m[name] = value
	}
	return m
}

// RemoveSectionIfEmpty removes a section such as `branch.feature/x` once it
// holds no keys, so no empty header is left behind.
func RemoveSectionIfEmpty(dir, section string) error {
	out, err := run(dir, "config", "--local", "--list", "--name-only")
	if err != nil {
		return err
	}
	if sectionHasKeys(out, section) {
		return nil
	}
	_, err = runLocked(dir, "config", "--local", "--remove-section", section)
	if exitCode(err) == 128 && strings.Contains(err.Error(), "no such section") {
		return nil
	}
	return err
}

// sectionHasKeys reads `config --list --name-only`; section names compare
// without case, as git's do.
func sectionHasKeys(names []byte, section string) bool {
	prefix := strings.ToLower(section) + "."
	for _, name := range strings.Split(string(names), "\n") {
		if strings.HasPrefix(strings.ToLower(name), prefix) {
			return true
		}
	}
	return false
}

// ConfigLookup reads key at any level (system, global, local), as git
// itself would.
func ConfigLookup(dir, key string) (string, bool, error) {
	return configGet(dir, "--get", key)
}

// ConfigScope says which config set key, as git names it: system, global,
// local, worktree or command; "" when nothing does.
func ConfigScope(dir, key string) (string, error) {
	out, err := run(dir, "config", "--show-scope", "--get", key)
	if found, err := yes(err); !found {
		return "", err
	}
	return parseScope(out), nil
}

// parseScope reads --show-scope's "scope\tvalue".
func parseScope(out []byte) string {
	scope, _, _ := strings.Cut(string(out), "\t")
	return scope
}
