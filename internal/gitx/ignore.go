package gitx

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// IgnoreMatch is the last pattern that matches a path (git check-ignore -v).
type IgnoreMatch struct {
	Source  string // file holding the pattern, as git prints it
	Line    int
	Pattern string // starts with "!" for a negation
}

// CheckIgnore also returns the deciding pattern. The path needn't exist;
// tracked paths are checked by pattern too (--no-index).
func CheckIgnore(dir, path string) (bool, *IgnoreMatch, error) {
	return checkIgnore(dir, "check-ignore", "-v", "-n", "--no-index", "--", path)
}

func checkIgnore(dir string, args ...string) (bool, *IgnoreMatch, error) {
	out, err := run(dir, args...)
	if err != nil && exitCode(err) != 1 {
		return false, nil, err
	}
	return parseCheckIgnore(out)
}

// parseCheckIgnore reads `check-ignore -v -n`: "::\tpath" when nothing
// matches, else "source:line:pattern\tpath".
func parseCheckIgnore(out []byte) (bool, *IgnoreMatch, error) {
	line := strings.TrimRight(string(out), "\n")
	info, _, _ := strings.Cut(line, "\t")
	if info == "::" || info == "" {
		return false, nil, nil
	}
	m := parseIgnoreInfo(info)
	if m == nil {
		return false, nil, fmt.Errorf("git check-ignore: unexpected output %q", line)
	}
	return !strings.HasPrefix(m.Pattern, "!"), m, nil
}

// Ignored uses one `git check-ignore --stdin` and the index, so a path
// holding tracked files is never ignored. Outside a repo it errors.
func Ignored(dir string, paths []string) (map[string]bool, error) {
	ignored := map[string]bool{}
	if len(paths) == 0 {
		return ignored, nil
	}
	var in bytes.Buffer
	for _, p := range paths {
		in.WriteString(p)
		in.WriteByte(0)
	}
	out, err := runInput(dir, &in, "check-ignore", "--stdin", "-z")
	if err != nil && exitCode(err) != 1 { // 1: none ignored
		return nil, err
	}
	for _, p := range splitNUL(out) {
		ignored[p] = true
	}
	return ignored, nil
}

// CheckIgnoreRepoFiles counts only the work tree's .gitignore files, not
// core.excludesFile or info/exclude.
func CheckIgnoreRepoFiles(root, path string) (bool, *IgnoreMatch, error) {
	tmp, err := os.MkdirTemp("", "reeve-ignore-")
	if err != nil {
		return false, nil, err
	}
	defer os.RemoveAll(tmp)
	if _, err := run(tmp, "init", "-q", "--bare", "empty.git"); err != nil {
		return false, nil, err
	}
	os.Remove(filepath.Join(tmp, "empty.git", "info", "exclude"))
	return checkIgnore(root, "--git-dir="+filepath.Join(tmp, "empty.git"), "--work-tree="+root,
		"-c", "core.excludesFile="+os.DevNull, "-c", "core.bare=false", "check-ignore", "-v", "-n", "--no-index", "--", path)
}

// parseIgnoreInfo splits "source:N:pattern" at the first ":<digits>:".
func parseIgnoreInfo(info string) *IgnoreMatch {
	for j := range len(info) {
		if info[j] != ':' {
			continue
		}
		k := j + 1
		for k < len(info) && info[k] >= '0' && info[k] <= '9' {
			k++
		}
		if k > j+1 && k < len(info) && info[k] == ':' {
			n, err := strconv.Atoi(info[j+1 : k])
			if err != nil {
				return nil
			}
			return &IgnoreMatch{Source: info[:j], Line: n, Pattern: info[k+1:]}
		}
	}
	return nil
}
