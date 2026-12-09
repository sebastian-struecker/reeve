package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/testenv"

	"github.com/rogpeppe/go-internal/testscript"
	"go.yaml.in/yaml/v3"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/providertest"
)

// Test-only commands live here, never in the real binary.
func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"reeve": func() {
			if os.Getenv("REEVETEST_FAKETOOL") == "1" {
				providertest.Register()
			}
			os.Exit(run(scriptHost(), os.Args[1:], os.Stdout, os.Stderr))
		},
		"faketool":    func() { os.Exit(fakeTool()) },
		"reeveconfig": func() { os.Exit(reeveconfig()) },
		"claude":      func() { os.Exit(fakeClaude()) },
	})
}

// scriptHost is the machine as a script plays it. The scripts may run under
// an agent, so only REEVETEST_AGENT_PROCESS=1 plays one above reeve.
// REEVETEST_TTY=1 plays a terminal, so scripts can drive y/N prompts. An
// agent's reeve done waits for an approval only REEVETEST_APPROVAL_WAIT.
func scriptHost() host {
	h := machine(func() bool { return os.Getenv("REEVETEST_AGENT_PROCESS") == "1" })
	if os.Getenv("REEVETEST_TTY") == "1" {
		h.tty = true
	}
	h.approvalWait, _ = time.ParseDuration(os.Getenv("REEVETEST_APPROVAL_WAIT"))
	return h
}

// reeveconfig prints the merged settings reeve would use in the current directory.
func reeveconfig() int {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFail
	}
	l, err := config.Load(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "reeveconfig:", err)
		return exitFail
	}
	out, err := yaml.Marshal(l.Settings)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return exitFail
	}
	os.Stdout.Write(out)
	return exitOK
}

// Boundary: the end-to-end scripts run reeve against real repos.
func TestScripts(t *testing.T) {
	testenv.Integration(t)
	testscript.Run(t, testscript.Params{
		Dir:   "testdata/script",
		Setup: isolate,
		Cmds: map[string]func(ts *testscript.TestScript, neg bool, args []string){
			"initrepo": initRepo,
			"exits":    exits,
		},
	})
}

// exits <code> <program> [args...] checks the program's exit code; its
// output stays for the next assertions.
func exits(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) < 2 {
		ts.Fatalf("usage: exits <code> <program> [args...]")
	}
	want, err := strconv.Atoi(args[0])
	if err != nil {
		ts.Fatalf("exits: bad code %q", args[0])
	}
	got := 0
	if err := ts.Exec(args[1], args[2:]...); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			ts.Fatalf("exits: %v", err)
		}
		got = exit.ExitCode()
	}
	if got != want {
		ts.Fatalf("exit code %d, want %d", got, want)
	}
}

// isolate points HOME into the work dir, makes git ignore
// user and system config, and puts reeve and the fake claude first on PATH;
// claude records its calls in $WORK/claude.log.
func isolate(env *testscript.Env) error {
	if err := configVersions(env); err != nil {
		return err
	}
	home := filepath.Join(env.WorkDir, "home")
	bin := filepath.Join(env.WorkDir, ".bin")
	for _, d := range []string{home, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	if err := linkSelf(filepath.Join(bin, "claude")); err != nil {
		return err
	}
	env.Setenv("REEVE_STUB_LOG", filepath.Join(env.WorkDir, "claude.log"))
	env.Setenv("REEVE_STUB_STATE", filepath.Join(env.WorkDir, "claude-state"))
	// WORKREAL is $WORK with symlinks resolved, as git and claude see it.
	real, err := filepath.EvalSymlinks(env.WorkDir)
	if err != nil {
		return err
	}
	env.Setenv("WORKREAL", real)
	env.Setenv("HOME", home)
	env.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	env.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	env.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	env.Setenv("GIT_AUTHOR_NAME", "reeve test")
	env.Setenv("GIT_AUTHOR_EMAIL", "reeve@example.com")
	env.Setenv("GIT_COMMITTER_NAME", "reeve test")
	env.Setenv("GIT_COMMITTER_EMAIL", "reeve@example.com")
	reeveBin := filepath.Join(env.WorkDir, "dist", "bin")
	if err := os.MkdirAll(reeveBin, 0o755); err != nil {
		return err
	}
	if err := linkSelf(filepath.Join(reeveBin, "reeve")); err != nil {
		return err
	}
	env.Setenv("PATH", strings.Join([]string{reeveBin, bin, env.Getenv("PATH")}, string(os.PathListSeparator)))
	return nil
}

// configVersions keeps scripts free of the config version number.
// $CONFIG_VERSION is the version this reeve reads. Commands expand it; in the
// script's files, once unpacked, it is replaced here.
func configVersions(env *testscript.Env) error {
	version := strconv.Itoa(config.Version)
	env.Setenv("CONFIG_VERSION", version)
	return filepath.WalkDir(env.WorkDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil || !configVar.Match(data) {
			return err
		}
		out := configVar.ReplaceAll(data, []byte(version))
		return os.WriteFile(path, out, 0o644) // keeps an existing file's mode
	})
}

var configVar = regexp.MustCompile(`\$(\{CONFIG_VERSION\}|CONFIG_VERSION\b)`)

// linkSelf puts this test binary at dst (hard link, else a copy); run under
// dst's base name, it acts as that command in TestMain.
func linkSelf(dst string) error {
	// testscript put a copy of this binary named reeve first on PATH.
	src, err := exec.LookPath("reeve")
	if err != nil {
		return err
	}
	if err := os.Link(src, dst); err != nil {
		return copyFile(src, dst)
	}
	return nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o755)
}

// initrepo <dir> makes a git repo on main with one commit.
func initRepo(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 1 {
		ts.Fatalf("usage: initrepo <dir>")
	}
	dir := ts.MkAbs(args[0])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		ts.Fatalf("%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("scratch\n"), 0o644); err != nil {
		ts.Fatalf("%v", err)
	}
	for _, a := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "README"},
		{"commit", "-q", "-m", "init"},
	} {
		ts.Check(ts.Exec("git", append([]string{"-C", dir}, a...)...))
	}
}
