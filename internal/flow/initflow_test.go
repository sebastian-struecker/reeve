package flow

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/providertest"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func initIn(repo, prov string, o InitOptions) (stdout, stderr string, err error) {
	var out, errb bytes.Buffer
	o.Dir, o.Level, o.Provider, o.Stdout, o.Stderr = repo, config.Standard, prov, &out, &errb
	err = Init(o)
	return out.String(), errb.String(), err
}

// Boundary: what reeve init leaves in a real repo when no plugin is chosen.
func TestInitWithoutProvider(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, nil)
	if _, _, err := initIn(repo, ProviderNone, InitOptions{}); err != nil {
		t.Fatal(err)
	}
	got := testenv.Git(t, repo, "status", "--porcelain", "--ignored", "--untracked-files=all")
	if want := "?? .reeve/config.yaml"; got != want {
		t.Errorf("status:\n%s\nwant:\n%s", got, want)
	}
	rec, err := readInitRecord(repo)
	if err != nil || rec == nil || strings.Join(rec.Created, " ") != ".reeve/config.yaml" {
		t.Errorf("init record %+v, %v", rec, err)
	}
}

// Boundary: a failure after the install undoes the files, the plugin and
// the hooks in a real repo.
func TestInitUndoesOnLateFailure(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, nil)
	testenv.Write(t, filepath.Join(repo, ".git/reeve"), "a file where reeve's folder goes")
	_, stderr, err := initIn(repo, providertest.ID, InitOptions{})
	if err == nil {
		t.Fatal("no error")
	}
	if got := testenv.Git(t, repo, "status", "--porcelain", "--ignored", "--untracked-files=all"); got != "" {
		t.Errorf("left behind:\n%s", got)
	}
	if (providertest.Driver{}).Enabled(repo) {
		t.Error("the plugin is still installed")
	}
	if !strings.Contains(stderr, "undid its changes to this repo and the plugin install") {
		t.Errorf("stderr %q", stderr)
	}
}

// Boundary: the git hooks of a clone of a repo reeve is set up in.
func TestInitGitHooksAlone(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{config.ConfigPath: config.VersionLine()})
	out, _, err := initIn(repo, "", InitOptions{GitHooks: true})
	if err != nil {
		t.Fatal(err)
	}
	if installed, stale := reevesync.GitHooks(repo); !installed || stale {
		t.Errorf("hooks installed %v, stale %v", installed, stale)
	}
	if !strings.Contains(out, "git hooks for this clone") || strings.Contains(out, "reeve is set up") {
		t.Errorf("stdout %q", out)
	}
	if got := testenv.Git(t, repo, "status", "--porcelain", "--untracked-files=all"); got != "" {
		t.Errorf("changed files:\n%s", got)
	}
}

// Boundary: the git hooks and git config of a clone reeve is set up in.
func TestInitNoGitHooksAlone(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	repo := testenv.Repo(t, map[string]string{config.ConfigPath: config.VersionLine()})
	if _, err := reevesync.InstallGitHooks(repo); err != nil {
		t.Fatal(err)
	}
	out, _, err := initIn(repo, "", InitOptions{NoGitHooks: true})
	if err != nil {
		t.Fatal(err)
	}
	if installed, _ := reevesync.GitHooks(repo); installed || reevesync.GitHooksWanted(repo) {
		t.Errorf("hooks installed %v, wanted %v", installed, reevesync.GitHooksWanted(repo))
	}
	for _, want := range []string{"removed  ", "No reeve git hooks in this clone: git won't stop a push that skips reeve done or an agent moving main. reeve init --git-hooks puts them back.\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
}
