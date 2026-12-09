// Package testenv isolates reeve's tests from the machine and builds their
// repos. It imports only the standard library, so gitx's own tests can use it.
package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Option changes what Main sets up.
type Option func(home string)

// ClaudeStub puts a claude first on PATH that fails, so a test that forgets
// to fake the reviewer never runs the real Claude.
func ClaudeStub() Option {
	return func(home string) {
		bin := filepath.Join(home, "bin")
		must(os.MkdirAll(bin, 0o755))
		must(os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho 'tests never run the real claude: fake the reviewer' >&2\nexit 99\n"), 0o755))
		must(os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH")))
	}
}

// Main runs a package's tests with HOME and git's config pointed at a temp
// folder, and a fixed git identity.
func Main(m *testing.M, opts ...Option) {
	home, err := os.MkdirTemp("", "reeve-test-home-")
	must(err)
	// Inside a git hook (reeve's pre-commit runs the tests), git's repo
	// variables would point the tests' git at the real repo.
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX",
		"GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT"} {
		must(os.Unsetenv(k))
	}
	for _, kv := range Env(home) {
		k, v, _ := strings.Cut(kv, "=")
		must(os.Setenv(k, v))
	}
	for _, o := range opts {
		o(home)
	}
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

// Env is Main's isolation as key=value pairs, for testscript's Setup.
func Env(home string) []string {
	return []string{
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + filepath.Join(home, ".gitconfig"),
		"REEVE_REVIEWER=",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com",
	}
}

// Integration marks a test that crosses a real boundary (git, the file
// system, another program); go test -short skips it.
func Integration(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test; skipped with -short")
	}
}

// Repo makes a git repo on main with a README and files committed, and
// returns its path with symlinks resolved.
func Repo(t testing.TB, files map[string]string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	Git(t, dir, "init", "-q", "-b", "main")
	Write(t, filepath.Join(dir, "README"), "scratch\n")
	for p, c := range files {
		Write(t, filepath.Join(dir, p), c)
	}
	Git(t, dir, "add", "-A")
	Git(t, dir, "commit", "-q", "-m", "init")
	return dir
}

// Git runs git in dir and returns its trimmed output; a failure fails the test.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

// Write writes path, making its folders.
func Write(t testing.TB, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Stub writes an executable shell script named name into a temp folder and
// returns the folder, for a test to put on PATH.
func Stub(t testing.TB, name, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
