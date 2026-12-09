package done

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/review"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestSaveFindings(t *testing.T) {
	t.Parallel()
	r, _ := fakeRun(t, config.VersionLine()+"providers: [claude]\nreviewers: []\n")
	r.headSHA, r.mainSHA = "head1", "main1"
	f := review.Finding{ID: "f1", Reviewer: "a", File: "a.go", Title: "t"}
	st := &store{}
	if err := r.saveFindings(st, map[string]string{}, []review.Finding{f}, true, map[string]bool{"a": true}); err != nil {
		t.Fatal(err)
	}
	if len(r.findings) != 1 || r.findings[0].ID != "f1" || r.answers == nil {
		t.Errorf("findings %v, answers %v", r.findings, r.answers)
	}
	if st.Reviewed.Head != r.headSHA || st.Reviewed.Main != r.mainSHA {
		t.Errorf("reviewed %+v", st.Reviewed)
	}
	saved, err := loadStore(r.work, r.branch)
	if err != nil || len(saved.Findings) != 1 || saved.Reviewed.Head != r.headSHA {
		t.Errorf("stored %+v, %v", saved, err)
	}
	// Not reviewed: the store keeps its last review.
	st = &store{}
	if err := r.saveFindings(st, map[string]string{}, nil, false, nil); err != nil {
		t.Fatal(err)
	}
	if st.Reviewed.Head != "" {
		t.Errorf("not reviewed, yet marked: %+v", st.Reviewed)
	}
}

func TestWorktreeScanFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	testenv.Write(t, filepath.Join(root, "clean.txt"), "hello\n")
	testenv.Write(t, filepath.Join(root, "bin"), "a\x00b")
	os.Symlink("clean.txt", filepath.Join(root, "link"))
	got, err := worktreeScanFiles(root, []string{"clean.txt", "bin", "link", "deleted"})
	want := []scanFile{
		{path: "clean.txt", size: 6, data: []byte("hello\n")},
		{path: "bin", size: 3, data: []byte("a\x00b")},
		{path: "link", size: -1},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
}
