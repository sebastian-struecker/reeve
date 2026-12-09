package slots

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

// MainDirs lists main's files once, for steps that run in parallel.
type MainDirs struct {
	once  sync.Once
	files []string
}

// ListMain lists main's files.
func ListMain(root string) ([]string, error) {
	return gitx.ListFiles(root, gitx.BranchRef(gitx.DefaultBranch))
}

// Gone: the branch in root removed dir, the folder a line of main's runs in.
// That line can't run, and dropping it doesn't hold back the lines the branch
// adds. A folder main doesn't have either (a typo in dir:) isn't gone: its
// step runs and fails. A failed listing says no, so the line runs.
func (m *MainDirs) Gone(root string, list func(string) ([]string, error), dir string) bool {
	if dir == "" {
		return false
	}
	if fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir))); err == nil && fi.IsDir() {
		return false
	}
	m.once.Do(func() { m.files, _ = list(root) })
	return slices.ContainsFunc(m.files, func(f string) bool { return strings.HasPrefix(f, dir+"/") })
}
