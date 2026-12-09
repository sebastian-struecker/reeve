package state

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestTypeGetSetUnset(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	if got, err := GetType(repo, "feature/x"); err != nil || got != "" {
		t.Fatalf("unset: got %q, %v", got, err)
	}
	if err := SetType(repo, "feature/x", "feature"); err != nil {
		t.Fatal(err)
	}
	if err := SetType(repo, "fix/y", "fix"); err != nil {
		t.Fatal(err)
	}
	if got, err := GetType(repo, "feature/x"); err != nil || got != "feature" {
		t.Fatalf("got %q, %v", got, err)
	}
	if out := testenv.Git(t, repo, "config", "branch.feature/x.reeve-type"); out != "feature" {
		t.Fatalf("git config holds %q", out)
	}
	all, err := Types(repo)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"feature/x": "feature", "fix/y": "fix"}; !reflect.DeepEqual(all, want) {
		t.Fatalf("Types = %v", all)
	}
	if err := UnsetType(repo, "feature/x"); err != nil {
		t.Fatal(err)
	}
	if err := UnsetType(repo, "feature/x"); err != nil {
		t.Fatalf("second unset must be a no-op: %v", err)
	}
	if got, _ := GetType(repo, "feature/x"); got != "" {
		t.Fatalf("still set: %q", got)
	}
	all, _ = Types(repo)
	if want := map[string]string{"fix/y": "fix"}; !reflect.DeepEqual(all, want) {
		t.Fatalf("Types = %v", all)
	}
}

func TestTypesEmptyRepo(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	all, err := Types(repo)
	if err != nil || len(all) != 0 {
		t.Fatalf("Types = %v, %v", all, err)
	}
}

func TestUnsetTypeLeavesNoEmptySection(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	cfg := filepath.Join(repo, ".git", "config")
	before := readFile(t, cfg)
	if err := SetType(repo, "feature/x", "feature"); err != nil {
		t.Fatal(err)
	}
	if err := SetBase(repo, "feature/x", "abc"); err != nil {
		t.Fatal(err)
	}
	if err := UnsetType(repo, "feature/x"); err != nil {
		t.Fatal(err)
	}
	if after := readFile(t, cfg); after != before {
		t.Fatalf("config changed:\n%s\nvs\n%s", before, after)
	}
}

func TestUnsetTypeKeepsOtherBranchKeys(t *testing.T) {
	testenv.Integration(t) // git
	t.Parallel()
	repo := testenv.Repo(t, nil)
	testenv.Git(t, repo, "config", "branch.feature/x.description", "mine")
	if err := SetType(repo, "feature/x", "feature"); err != nil {
		t.Fatal(err)
	}
	if err := UnsetType(repo, "feature/x"); err != nil {
		t.Fatal(err)
	}
	if got := testenv.Git(t, repo, "config", "branch.feature/x.description"); got != "mine" {
		t.Fatalf("description = %q", got)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBranchesOf(t *testing.T) {
	t.Parallel()
	got := branchesOf(map[string]string{
		"branch.feature/x.reeve-type": "feature", "branch.feature/x.reeve-base": "abc",
		"branch.v1.2.reeve-base": "def",
	})
	slices.Sort(got)
	if want := []string{"feature/x", "v1.2"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q: once each, dots in the name kept", got, want)
	}
}

func TestByBranch(t *testing.T) {
	t.Parallel()
	got := byBranch(map[string]string{"branch.feature/x.reeve-type": "feature", "branch.v1.2.reeve-type": "fix"}, "reeve-type")
	if want := map[string]string{"feature/x": "feature", "v1.2": "fix"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
