package done

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// protectedAsks: an edit to a file main's protected: names. A rename is a
// delete plus an add here, so moving a file away asks too.
func protectedAsks(files []gitx.FileStatus, isProtected func(string) bool, main, head readAt) []ask {
	var out []ask
	for _, f := range files {
		if !isProtected(f.Path) {
			continue
		}
		if a, ok := fileAsk(f.Path, main, head, wholeFile, "main protects it"); ok {
			out = append(out, a)
		}
	}
	return out
}

func wholeFile(_ string, data []byte) string { return string(data) }

// protectedAsk: an entry the branch drops from protected: stops protecting
// its files once merged. Adding one asks nothing.
func protectedAsk(main, branch []string) (ask, bool) {
	var dropped []string
	for _, p := range main {
		if !slices.Contains(branch, p) {
			dropped = append(dropped, "`"+p+"`")
		}
	}
	if len(dropped) == 0 {
		return ask{}, false
	}
	return signableAsk("the change to protected",
		fmt.Sprintf("protected: %s dropped on this branch; a branch may edit its files without asking once merged", strings.Join(dropped, ", "))), true
}

// protectedMoved: main's protected files, or which files it protects, aren't
// what the last review held the change against.
func (r *run) protectedMoved(st *store) (bool, error) {
	if !slices.Equal(st.Reviewed.Protected, r.settings.Protected) {
		return true, nil
	}
	if len(r.settings.Protected) == 0 || st.Reviewed.Main == r.mainSHA {
		return false, nil
	}
	files, err := gitx.DiffFiles(r.root, st.Reviewed.Main, r.mainSHA)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(files, func(f gitx.FileStatus) bool { return r.settings.IsProtected(f.Path) }), nil
}

// fileDiffs shows the text of the changed files among items, as an approval
// holds for exactly that text; for one too large or not text, how to see it.
func fileDiffs(root, tip string, items []state.Item) (string, error) {
	mainRef := gitx.BranchRef(gitx.DefaultBranch)
	main, head := refReader(root, mainRef), refReader(root, tip)
	var b strings.Builder
	for _, it := range items {
		if it.Unsignable != "" {
			fmt.Fprintf(&b, "\n%s, so it isn't shown here; see: git diff %s %s\n", textx.PrintableLine(it.Unsignable), gitx.DefaultBranch, short(tip))
		}
		if it.Run == nil {
			continue
		}
		if !holds(it, main, head) {
			return "", fmt.Errorf("%s isn't what the last reeve done compared, as when %s moved since; run reeve done there again (the agent does), then reeve approve", it.Run.File, gitx.DefaultBranch)
		}
		diff, err := gitx.TextDiff(root, mainRef, tip, -1, it.Run.File)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n%s", textx.Printable(string(diff)))
	}
	return b.String(), nil
}

// holds: the item's key is for the file as main and the branch have it now,
// so the diff shows what a yes approves.
func holds(it state.Item, main, head readAt) bool {
	same := func(at readAt, part string) bool {
		data, _ := at(it.Run.File)
		return string(data) == part || runPart(it.Run.File, data) == part
	}
	return it.Key == state.RunKey(it.Shown, *it.Run) && same(main, it.Run.Main) && same(head, it.Run.Branch)
}
