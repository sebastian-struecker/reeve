package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func blob(s string) gitx.Object { return gitx.Object{Type: "blob", Data: []byte(s)} }

func TestMainFilesParse(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		files     MainFiles
		level     Level
		errHas    []string // substrings; none: no error
		notInited bool
	}{
		{"a config", MainFiles{Config: blob(VersionLine() + "level: strict\n")},
			Strict, nil, false},
		{"no config is ErrNotInitialized with the defaults", MainFiles{},
			Standard, nil, true},
		{"a broken config names main and gives the defaults", MainFiles{Config: blob(VersionLine() + "levle: x\n")},
			Standard, []string{"main:.reeve/config.yaml", `"levle"`, "line 2"}, false},
		{"a config that isn't a file", MainFiles{Config: gitx.Object{Type: "tree"}},
			Standard, []string{"main:.reeve/config.yaml is not a file"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			l, err := tt.files.Parse()
			if l == nil || l.Settings == nil {
				t.Fatalf("Parse returned no settings: %v", err)
			}
			if errors.Is(err, ErrNotInitialized) != tt.notInited {
				t.Errorf("err %v: ErrNotInitialized is %v, want %v", err, !tt.notInited, tt.notInited)
			}
			for _, s := range tt.errHas {
				if err == nil || !strings.Contains(err.Error(), s) {
					t.Errorf("err %v, want it to hold %q", err, s)
				}
			}
			if len(tt.errHas) == 0 && !tt.notInited && err != nil {
				t.Errorf("err %v", err)
			}
			if l.Level != tt.level {
				t.Errorf("level %q, want %q", l.Level, tt.level)
			}
		})
	}
}

func TestMainFilesParseNamesMain(t *testing.T) {
	t.Parallel()
	_, err := MainFiles{Config: blob(VersionLine() + "commands:\n  tset: x\n")}.Parse()
	want := `main:.reeve/config.yaml: unknown key "commands.tset" (line 3)`
	if err == nil || err.Error() != want {
		t.Fatalf("err %v, want %s", err, want)
	}
}

func TestLoadReadsMainAndIgnoresBranchAndWorkingTreeEdits(t *testing.T) {
	testenv.Integration(t) // git: refs/heads/main against a branch, a worktree and uncommitted files
	repo := testenv.Repo(t, map[string]string{
		".reeve/config.yaml": VersionLine() + "providers: [claude]\nlevel: strict\ncommands:\n  test: make test\n",
	})
	wt := filepath.Join(t.TempDir(), "wt")
	testenv.Git(t, repo, "worktree", "add", "-q", "-b", "feature/x", wt)
	testenv.Write(t, filepath.Join(wt, ".reeve", "config.yaml"), VersionLine()+"level: standard\n")
	testenv.Git(t, wt, "commit", "-q", "-am", "branch edit")
	testenv.Write(t, filepath.Join(wt, ".reeve", "config.yaml"), VersionLine()+"commands:\n  test: other\n")
	testenv.Write(t, filepath.Join(repo, ".reeve", "config.yaml"), VersionLine()+"level: standard\n")

	for _, dir := range []string{wt, repo} {
		got, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got.Level != Strict || !slices.Equal(got.Commands.Test, Lines{{Run: "make test"}}) {
			t.Errorf("%s: settings %+v, want main's", dir, got.Settings)
		}
		if !reflect.DeepEqual(got.Reviewers, ProviderReviewers([]string{"claude"})) {
			t.Errorf("%s: missing reviewers must come from the providers", dir)
		}
	}
}

func TestLoadIgnoresTagNamedMain(t *testing.T) {
	testenv.Integration(t) // git: a tag and a branch both named main
	repo := testenv.Repo(t, map[string]string{".reeve/config.yaml": VersionLine() + "level: strict\n"})
	testenv.Git(t, repo, "checkout", "-q", "-b", "feature/x")
	testenv.Write(t, filepath.Join(repo, ".reeve", "config.yaml"), VersionLine()+"level: standard\n")
	testenv.Git(t, repo, "commit", "-q", "-am", "weaken")
	testenv.Git(t, repo, "tag", "main")
	got, err := Load(repo)
	if err != nil {
		t.Fatal(err)
	}
	if got.Level != Strict {
		t.Fatalf("level %q: a tag named main must not override the branch", got.Level)
	}
}

func TestLoadNoMainBranch(t *testing.T) {
	testenv.Integration(t) // git: a missing ref
	repo := testenv.Repo(t, map[string]string{".reeve/config.yaml": VersionLine()})
	testenv.Git(t, repo, "branch", "-m", "main", "master")
	_, err := Load(repo)
	if err == nil || errors.Is(err, ErrNotInitialized) || !strings.Contains(err.Error(), "this repo has no main branch") {
		t.Fatalf("got %v", err)
	}
}

// A config only on disk or only on another branch doesn't set reeve up.
func TestLoadNotInitialized(t *testing.T) {
	testenv.Integration(t) // git: main without the file it reads
	t.Run("on disk", func(t *testing.T) {
		repo := testenv.Repo(t, nil)
		testenv.Write(t, filepath.Join(repo, ConfigPath), VersionLine())
		if _, err := Load(repo); !errors.Is(err, ErrNotInitialized) {
			t.Fatalf("want ErrNotInitialized, got %v", err)
		}
	})
	t.Run("on a branch", func(t *testing.T) {
		repo := testenv.Repo(t, nil)
		testenv.Git(t, repo, "checkout", "-q", "-b", "feature/y")
		testenv.Write(t, filepath.Join(repo, ConfigPath), VersionLine())
		testenv.Git(t, repo, "add", ConfigPath)
		testenv.Git(t, repo, "commit", "-q", "-m", "config on a branch")
		if _, err := Load(repo); !errors.Is(err, ErrNotInitialized) {
			t.Fatalf("want ErrNotInitialized, got %v", err)
		}
	})
}

func TestLevelMatrix(t *testing.T) {
	t.Parallel()
	type row struct{ breaker, decline bool }
	want := map[Level]row{
		Standard: {breaker: false, decline: false},
		Strict:   {breaker: true, decline: true},
	}
	for l, w := range want {
		got := row{l.BreakerLens(), l.DeclineApproval()}
		if got != w {
			t.Errorf("%s: got %+v, want %+v", l, got, w)
		}
	}
}

// What ReadBranch does with the file's content is ParseConfig's; this covers
// which branch and file it reads.
func TestReadBranch(t *testing.T) {
	testenv.Integration(t) // git: the current branch; the file system: the worktree's file
	repo := testenv.Repo(t, map[string]string{ConfigPath: VersionLine()})
	if c, err := ReadBranch(repo); c != nil || err != nil {
		t.Fatalf("main: %+v %v", c, err)
	}
	testenv.Git(t, repo, "checkout", "-q", "--detach")
	if c, err := ReadBranch(repo); c != nil || err != nil {
		t.Fatalf("detached: %+v %v", c, err)
	}
	testenv.Git(t, repo, "checkout", "-q", "-b", "feature/x")
	testenv.Write(t, filepath.Join(repo, ConfigPath), VersionLine()+"level: strict\n")
	if c, err := ReadBranch(repo); err != nil || c == nil || c.Level != Strict {
		t.Fatalf("branch: %+v %v", c, err)
	}
	testenv.Write(t, filepath.Join(repo, ConfigPath), "version: [\n")
	if c, err := ReadBranch(repo); c != nil || err == nil {
		t.Fatalf("broken: %+v %v", c, err)
	}
	if err := os.Remove(filepath.Join(repo, ConfigPath)); err != nil {
		t.Fatal(err)
	}
	if c, err := ReadBranch(repo); c != nil || err != nil {
		t.Fatalf("missing: %+v %v", c, err)
	}
}

func TestNotInitialized(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		inTree bool
		want   string
	}{
		{"nothing anywhere asks for reeve init", false, "reeve is not set up in this repo: main has no .reeve/config.yaml"},
		{"only in the working tree asks for a commit", true, `.reeve/ isn't on main yet; commit it on main: git add .reeve && git commit -m "chore: set up reeve"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := notInitialized(tt.inTree)
			if err.Error() != tt.want || !errors.Is(err, ErrNotInitialized) {
				t.Errorf("got %q (Is ErrNotInitialized: %v), want %q", err, errors.Is(err, ErrNotInitialized), tt.want)
			}
		})
	}
}
