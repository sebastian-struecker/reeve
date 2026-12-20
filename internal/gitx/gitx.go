// Package gitx is the one place reeve runs git. Every git operation reeve needs
// is a typed function here; the runner itself is unexported, so no other
// package builds git arguments.
package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// DefaultBranch is the local branch settings are read from.
const DefaultBranch = "main"

var (
	// ErrNotExist: the ref exists but has no such path.
	ErrNotExist = errors.New("file does not exist at ref")
	ErrNoRef    = errors.New("ref not found")
	ErrDetached = errors.New("HEAD is detached")
)

// BranchRef gives the full ref; git resolves a short name to a tag of the
// same name first.
func BranchRef(branch string) string { return "refs/heads/" + branch }

// DonePushEnv marks reeve done's push, the only one reeve's pre-push hook lets
// through.
const DonePushEnv = "REEVE_DONE_PUSH"

// run returns git's stdout; on failure the error carries its stderr.
func run(dir string, args ...string) ([]byte, error) {
	return runGit(dir, nil, nil, args...)
}

func runEnv(dir string, env []string, args ...string) ([]byte, error) {
	return runGit(dir, env, nil, args...)
}

func runInput(dir string, in io.Reader, args ...string) ([]byte, error) {
	return runGit(dir, nil, in, args...)
}

func runGit(dir string, env []string, in io.Reader, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(cleanEnv(os.Environ()), env...)
	cmd.Stdin = in
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// stdout also on failure: some commands answer with an exit code and
	// still report, as merge-tree does a conflict.
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return stdout.Bytes(), fmt.Errorf("git %s: %s (%w)", strings.Join(args, " "), msg, err)
		}
		return stdout.Bytes(), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.Bytes(), nil
}

// repoEnv point git at another repo. Git sets them for its hooks;
// inherited, they would override dir.
var repoEnv = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_NAMESPACE", "GIT_PREFIX",
}

// cleanEnv also turns replace refs off: a session could use them to make main
// show other files than it holds (reeve's rules among them).
func cleanEnv(env []string) []string {
	out := env[:0:0]
	for _, kv := range englishMessages(env) {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(repoEnv, name) && name != "GIT_REPLACE_REF_BASE" && name != "GIT_NO_REPLACE_OBJECTS" {
			out = append(out, kv)
		}
	}
	return append(out, "GIT_NO_REPLACE_OBJECTS=1")
}

// englishMessages keeps the user's locale but has git write its messages in
// English, which reeve matches (lockHeld). LC_ALL would override
// LC_MESSAGES, so its value moves to LANG, which the categories it
// overrode then fall back to.
func englishMessages(env []string) []string {
	all := ""
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "LC_ALL="); ok {
			all = v
		}
	}
	out := env[:0:0]
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		drop := name == "LC_ALL" || name == "LC_MESSAGES" || name == "LANGUAGE" ||
			all != "" && (name == "LANG" || strings.HasPrefix(name, "LC_"))
		if !drop {
			out = append(out, kv)
		}
	}
	if all != "" {
		out = append(out, "LANG="+all)
	}
	return append(out, "LC_MESSAGES=C")
}

func runLine(dir string, args ...string) (string, error) {
	out, err := run(dir, args...)
	return strings.TrimSpace(string(out)), err
}

func RepoRoot(dir string) (string, error) {
	return runLine(dir, "rev-parse", "--show-toplevel")
}

// CommonDir is the git directory shared by all worktrees, absolute.
func CommonDir(dir string) (string, error) {
	return runLine(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
}

func CurrentBranch(dir string) (string, error) {
	b, err := runLine(dir, "symbolic-ref", "--short", "HEAD")
	if err != nil && strings.Contains(err.Error(), "is not a symbolic ref") {
		return "", fmt.Errorf("%w: %w", ErrDetached, err)
	}
	return b, err
}

// ShowFile: pass a full ref (BranchRef) to avoid ambiguity with tags.
func ShowFile(dir, ref, path string) ([]byte, error) {
	out, err := run(dir, "cat-file", "blob", ref+":"+path)
	if err == nil {
		return out, nil
	}
	// Find out why, without turning other failures into "absent".
	_, refErr := run(dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	switch {
	case exitCode(refErr) == 1: // --quiet: ref absent
		return nil, fmt.Errorf("%s: %w", ref, ErrNoRef)
	case refErr != nil:
		return nil, refErr
	}
	entry, lsErr := run(dir, "ls-tree", "--full-tree", ref, "--", path)
	switch {
	case lsErr != nil:
		return nil, lsErr
	case len(bytes.TrimSpace(entry)) == 0:
		return nil, fmt.Errorf("%s:%s: %w", ref, path, ErrNotExist)
	}
	return nil, err // the path exists but can't be read as a file
}
