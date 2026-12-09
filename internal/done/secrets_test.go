package done

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/secrets"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestSortScan(t *testing.T) {
	t.Parallel()
	text, unscanned := sortScan([]scanFile{
		{path: "a.go", size: 3, data: []byte("a\n")},
		{path: "logo.png", size: 3, data: []byte("\x00\x01p")},
		{path: "big.dat", size: secrets.MaxSize + 1},
		{path: "sub", size: -1},
		{path: "lfs.bin", size: 50, data: []byte("version https://git-lfs.github.com/spec/v1\n")},
	})
	if !reflect.DeepEqual(scanPaths(text), []string{"a.go"}) {
		t.Errorf("text %v", scanPaths(text))
	}
	want := []secrets.Unscanned{
		{Path: "logo.png", Kind: "binary file"}, {Path: "big.dat", Kind: secrets.TooLarge},
		{Path: "sub", Kind: "not a regular file"}, {Path: "lfs.bin", Kind: "Git LFS file"},
	}
	if !reflect.DeepEqual(unscanned, want) {
		t.Errorf("unscanned %v", unscanned)
	}
}

func TestAddedOrChanged(t *testing.T) {
	t.Parallel()
	got := addedOrChanged([]gitx.FileStatus{{Status: 'A', Path: "a"}, {Status: 'D', Path: "d"}, {Status: 'M', Path: "m"}})
	if !reflect.DeepEqual(got, []string{"a", "m"}) {
		t.Errorf("got %v", got)
	}
}

func TestWithContent(t *testing.T) {
	t.Parallel()
	files := []scanFile{{path: "a", size: 1}, {path: "sub", size: -1}, {path: "big", size: secrets.MaxSize + 1}, {path: "b", size: 1}}
	got := withContent(files, []gitx.Object{{Type: "blob", Data: []byte("A")}, {Type: "blob", Data: []byte("B")}})
	if string(got[0].data) != "A" || got[1].data != nil || got[2].data != nil || string(got[3].data) != "B" {
		t.Errorf("got %+v", got)
	}
}

func TestSecretsVerdict(t *testing.T) {
	t.Parallel()
	bin := []secrets.Unscanned{{Path: "logo.png", Kind: "binary file"}}
	hits := []secrets.Hit{{File: "app/config.go", Line: 2, Pattern: "aws-access-key"}}
	for _, tc := range []struct {
		name      string
		nText     int
		unscanned []secrets.Unscanned
		hits      []secrets.Hit
		status    Status
		note, out string
	}{
		{"nothing changed", 0, nil, nil, "", "no file added or changed", ""},
		{"clean", 2, nil, nil, "", "2 files clean", ""},
		{"a binary is noted, not failed", 1, bin, nil, "", "1 file clean, 1 not scanned", "logo.png: binary file, not scanned"},
		{"a hit fails", 1, bin, hits, Failed, "1 possible secret to redact", "app/config.go:2: aws-access-key\nlogo.png: binary file, not scanned"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			st, note, out := secretsVerdict(tc.nText, tc.unscanned, tc.hits)
			if st != tc.status || note != tc.note || out != tc.out {
				t.Errorf("got %q %q %q", st, note, out)
			}
		})
	}
}

// Boundary: the branch's files read from git at HEAD and diffed against
// main; a hit in any of them stops the run before the slow stage.
func TestSecretInAChangedFileStopsTheRun(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	testenv.Write(t, filepath.Join(dir, "app/config.go"), "package app\n\nconst key = \"AKIA"+strings.Repeat("ABCD2345", 2)+"\"\n")
	testenv.Write(t, filepath.Join(dir, "logo.png"), "\x00\x01png")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "config")
	code, out, errs := runDone(t, dir)
	if code != ExitFail || !strings.Contains(errs, "app/config.go:3: aws-access-key") || !strings.Contains(out, "failed  secrets scan") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errs)
	}
	if strings.Contains(out, "test ") || !strings.Contains(errs, "reeve done: the cheap stage failed, so no reviewer ran") {
		t.Fatalf("the run went past the cheap stage:\n%s\n%s", out, errs)
	}
}

// Boundary: the working tree against main, tracked and untracked files.
func TestCheckSecretsWorktree(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\n")
	key := "AKIA" + strings.Repeat("ABCD2345", 2)
	testenv.Write(t, filepath.Join(dir, "tracked.go"), "package x\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "tracked")
	testenv.Write(t, filepath.Join(dir, "tracked.go"), "package x\n\nvar k = \""+key+"\"\n")
	testenv.Write(t, filepath.Join(dir, "new.txt"), "k="+key+"\n")
	changes, err := gitx.WorktreeChanges(dir, gitx.BranchRef(gitx.DefaultBranch))
	var s Step
	checkSecrets(&s, dir, changes, err)
	if s.Status != Failed || !strings.Contains(s.Output, "tracked.go:3: aws-access-key") || !strings.Contains(s.Output, "new.txt:1: aws-access-key") ||
		strings.Count(s.Output, "tracked.go:3:") != 1 {
		t.Fatalf("%+v", s)
	}
	// Staged, then taken out of the working copy, which is main's again:
	// the commit would still hold it.
	testenv.Git(t, dir, "checkout", "-q", "--", "tracked.go")
	os.Remove(filepath.Join(dir, "new.txt"))
	cfg := filepath.Join(dir, config.ConfigPath)
	mainCfg, _ := os.ReadFile(cfg)
	testenv.Write(t, cfg, string(mainCfg)+"# k: "+key+"\n")
	testenv.Git(t, dir, "add", config.ConfigPath)
	testenv.Write(t, cfg, string(mainCfg))
	changes, err = gitx.WorktreeChanges(dir, gitx.BranchRef(gitx.DefaultBranch))
	s = Step{}
	checkSecrets(&s, dir, changes, err)
	if s.Status != Failed || !strings.Contains(s.Output, config.ConfigPath+":") || strings.Contains(s.Output, "tracked.go") {
		t.Fatalf("staged: %+v", s)
	}
}

func TestWithApprovedHits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		note     string
		passed   bool
		approved int
		want     string
	}{
		{"3 files clean", true, 0, "3 files clean"},
		{"1 file clean", true, 1, "1 file scanned, 1 possible secret approved by you"},
		{"1 possible secret to redact", false, 2, "1 possible secret to redact, 2 possible secrets approved by you"},
	} {
		if got := withApprovedHits(tc.note, tc.passed, tc.approved); got != tc.want {
			t.Errorf("%q: got %q", tc.note, got)
		}
	}
}

// Boundary: the branch's files at HEAD. A hit fails the step until the
// human approves it; then it passes, and only that line does.
func TestSecretsStepPassesApprovedHits(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	testenv.Write(t, filepath.Join(dir, "fixture.txt"), "AKIA"+strings.Repeat("ABCD2345", 2)+"\n")
	testenv.Git(t, dir, "add", ".")
	testenv.Git(t, dir, "commit", "-q", "-m", "fixture")
	scan := func(approved []approval) (bool, *run, string) {
		r, out := fakeRun(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
		r.root, r.approved = dir, approved
		r.files, _ = gitx.DiffFiles(dir, gitx.BranchRef(gitx.DefaultBranch), "HEAD")
		r.mainSHA = testenv.Git(t, dir, "rev-parse", gitx.BranchRef(gitx.DefaultBranch))
		return r.secretsStep(), r, out.String()
	}
	ok, r, out := scan(nil)
	if ok || !strings.Contains(out, "failed  secrets scan") || parts(r.waiting()) != "1 possible secret" {
		t.Fatalf("not approved: ok %v, waiting %q\n%s", ok, parts(r.waiting()), out)
	}
	yes := withApprovals(nil, r.waiting(), "2026-12-01 09:00")
	if ok, r, out = scan(yes); !ok || !strings.Contains(out, "1 possible secret approved by you") || r.needsApproval() {
		t.Errorf("approved: ok %v\n%s", ok, out)
	}
	testenv.Write(t, filepath.Join(dir, "fixture.txt"), "AKIA"+strings.Repeat("ABCD2345", 2)+" again\n")
	testenv.Git(t, dir, "commit", "-q", "-am", "another line")
	if ok, _, _ = scan(yes); ok {
		t.Error("an approval held for another line")
	}
}
