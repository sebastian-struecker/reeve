package stacks

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// outsideGit answers as gitx.Ignored does outside a repo: no subfolder counts.
func outsideGit(string, []string) (map[string]bool, error) {
	return nil, errors.New("not a git repository")
}

// ignoring answers as gitx.Ignored does in a repo that ignores ign.
func ignoring(ign ...string) ignoredFunc {
	return func(_ string, paths []string) (map[string]bool, error) {
		m := map[string]bool{}
		for _, p := range paths {
			if slices.Contains(ign, p) {
				m[p] = true
			}
		}
		return m, nil
	}
}

// recogniseOn recognises root outside git.
func recogniseOn(root string) []Recognition {
	return recognise(root, outsideGit)
}

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, c := range files {
		testenv.Write(t, filepath.Join(dir, p), c)
	}
	return dir
}

func keys(recs []Recognition) []string {
	var out []string
	for _, r := range recs {
		out = append(out, r.Key)
	}
	return out
}
