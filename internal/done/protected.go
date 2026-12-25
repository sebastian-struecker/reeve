package done

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// side is main's or the branch's version of the files.
type side struct {
	read readAt
	// id names what is at a path, "" for nothing, also where read can't
	// give a text: a submodule, or a name with a line break.
	id func(file string) string
}

func refSide(root, ref string) side {
	return side{refReader(root, ref), func(file string) string { return gitx.EntryID(root, ref, file) }}
}

// protectedPaths: a rename is a delete plus an add here, so moving a file
// away counts too.
func protectedPaths(files []gitx.FileStatus, isProtected func(string) bool) []string {
	var out []string
	for _, f := range files {
		if isProtected(f.Path) {
			out = append(out, f.Path)
		}
	}
	return out
}

// withProtected adds the edits to the protected files to those of the files
// main's checks run. A file that is both asks once, for its whole text.
func withProtected(run []ask, protected []string, main, head side) []ask {
	for _, f := range protected {
		same := func(a ask) bool { return a.File == f }
		why := "main protects it"
		if slices.ContainsFunc(run, same) {
			why = "main protects it and its checks run it"
		}
		if a, ok := protectedFileAsk(f, main, head, why); ok {
			run = append(slices.DeleteFunc(run, same), a)
		}
	}
	return run
}

func protectedFileAsk(file string, main, head side, why string) (ask, bool) {
	if unreadable(file, main) || unreadable(file, head) {
		return entryAsk(file, main.id(file), head.id(file), why)
	}
	return fileAsk(file, main.read, head.read, wholeFile, why)
}

func unreadable(file string, s side) bool {
	_, ok := s.read(file)
	return !ok && s.id(file) != ""
}

// entryAsk is an edit to something whose text can't be shown: the approval
// holds for its ids, and only the terminal can give it.
func entryAsk(file, mainID, headID, why string) (ask, bool) {
	if mainID == headID {
		return ask{}, false
	}
	name := textx.PrintableLine(file)
	detail := fmt.Sprintf("%s %s on this branch, and %s", name, howChanged(mainID != "", headID != ""), why)
	return ask{
		File: file, Part: "the change to " + name, Detail: detail, Terminal: true,
		Key:        strings.Join([]string{detail, file, mainID, headID}, "\x00"),
		Unsignable: name + " is a submodule or has a line break in its name",
	}, true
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

// protectedChanged: the protected files, or which files main protects, aren't
// what the last review held the change against. base is the state it
// reviewed, on today's main: the reviewers read the branch's copy, so taking
// back an edit to one matters as much as a change on main.
func (r *run) protectedChanged(st *store, base string) (bool, error) {
	if !slices.Equal(st.Reviewed.Protected, r.settings.Protected) {
		return true, nil
	}
	if len(r.settings.Protected) == 0 {
		return false, nil
	}
	for _, d := range [][2]string{{st.Reviewed.Main, r.mainSHA}, {base, "HEAD"}} {
		files, err := gitx.DiffFiles(r.root, d[0], d[1])
		if err != nil {
			return false, err
		}
		if len(protectedPaths(files, r.settings.IsProtected)) > 0 {
			return true, nil
		}
	}
	return false, nil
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
