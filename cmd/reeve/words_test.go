package main

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// banned are references to the planning documents reeve was built from.
var banned = []struct {
	what string
	re   *regexp.Regexp
}{
	{"a rule ID", regexp.MustCompile(`\b[BDGRT][0-9]+[a-z]?\b|\bT[0-9]+\.[0-9]+\b`)},
	{"a section number", regexp.MustCompile(`(\(|, |§|\bspec )[1-9][a-h]\b|\b[1-9][a-h](,[^\n)]*)?\)`)},
	{"the spec", regexp.MustCompile(`(?i)\bspec\s+([0-9]|[BGT][0-9])|\(spec\b|spec\.md`)},
	{"a phase", regexp.MustCompile(`(?i)\bphase [0-9]`)},
	{"a checkpoint", regexp.MustCompile(`(?i)checkpoint`)},
	{"a planning folder", regexp.MustCompile(`problem-space|solution-space|\btasks/|(?i:manifesto)|docs/vision|(^|[\s(\x60])design/($|[\s)\x60,.])`)},
}

// TestNoPlanningReferences scans the files git tracks or would track;
// outside git, every file but dist/ and .git/.
func TestNoPlanningReferences(t *testing.T) {
	root := "../.."
	tracked := gitFiles(root)
	// The walk, not git's list, finds the files: the test cache watches
	// the folders it reads, so a new file reruns the test.
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			if rel == "dist" || rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		// go.sum holds checksums, which can spell a rule ID by chance.
		if rel == filepath.Join("cmd", "reeve", "words_test.go") || d.Name() == "go.sum" || (tracked != nil && !tracked[filepath.ToSlash(rel)]) {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil || strings.ContainsRune(string(data), 0) {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			for _, b := range banned {
				if m := b.re.FindString(line); m != "" {
					t.Errorf("%s:%d: %s (%q): say what it means instead", filepath.ToSlash(rel), i+1, b.what, m)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// gitFiles returns nil outside git.
func gitFiles(root string) map[string]bool {
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		return nil
	}
	files := map[string]bool{}
	for _, f := range strings.Split(string(out), "\x00") {
		files[f] = true
	}
	return files
}
