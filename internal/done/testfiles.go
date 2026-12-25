package done

import (
	"fmt"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// testDeletes are main's test files the branch deletes, or renames to a
// path that isn't a test file; a rename from one test file to another is free.
func testDeletes(dels []gitx.Deletion, isTest func(string) bool) []string {
	var out []string
	for _, d := range dels {
		if isTest(d.Path) && (d.To == "" || !isTest(d.To)) {
			out = append(out, d.Path)
		}
	}
	return out
}

// recordTestDeletes keeps the test files main has that the branch takes
// away, judged by main's tests: globs, for the approval.
func (r *run) recordTestDeletes() error {
	dels, err := gitx.Deletions(r.root, r.mainSHA, "HEAD")
	if err != nil {
		return err
	}
	r.testDeletes = testDeletes(dels, r.settings.IsTestFile)
	main := refReader(r.root, r.mainSHA)
	r.testsOnMain = map[string][]byte{}
	for _, f := range r.testDeletes {
		r.testsOnMain[f], _ = main(f)
	}
	return nil
}

const testFilesStep = "test files"

// testFilesStep reports what recordTestDeletes found; it never fails, and
// waits when a delete still needs approval.
func (r *run) testFilesStep(s *Step) {
	var open []string
	for _, it := range state.Unapproved(testItems(r.testDeletes, r.testsOnMain), r.approved) {
		open = append(open, it.Part)
	}
	s.Status, s.Note, s.Output = testFilesNote(r.testDeletes, open, r.settings.Approvals.Asks())
}

// testFilesNote: open are the deletes no approval holds for.
func testFilesNote(deletes, open []string, asks bool) (status Status, note, output string) {
	if len(deletes) == 0 {
		return OK, "none deleted", ""
	}
	note = fmt.Sprintf("%d deleted", len(deletes))
	switch {
	case !asks:
		return OK, note, "" // the unasked note names them
	case len(open) == 0:
		return OK, note + ", approved by you", strings.Join(deletes, "\n")
	case len(open) < len(deletes):
		return Wait, fmt.Sprintf("%s: %d %s your approval", note, len(open), textx.Plural(len(open), "needs", "need")), strings.Join(open, "\n")
	}
	return Wait, note + ": needs your approval", strings.Join(open, "\n")
}

func testFileCount(n int) string {
	return fmt.Sprintf("%d test %s", n, textx.Plural(n, "file", "files"))
}
