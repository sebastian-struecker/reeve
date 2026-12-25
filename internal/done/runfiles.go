package done

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/sebastian-struecker/reeve/internal/state"
)

// readAt reads a repo-relative file as one version has it (main's or the
// branch's); ok is false when that version has no such file.
type readAt func(file string) (data []byte, ok bool)

// runners are the files in a check's folder that say what its command runs.
var runners = []string{"Makefile", "GNUmakefile", "makefile", "justfile", "Justfile", "package.json"}

// runFiles lists the files a check run in dir depends on that a branch can
// edit: the runners in dir and the repo paths the command names
// (`./scripts/test.sh`, `scripts/lint.sh`).
func runFiles(dir, command string) []string {
	var out []string
	for _, f := range runners {
		out = append(out, path.Join(dir, f))
	}
	for _, w := range strings.FieldsFunc(command, func(r rune) bool { return strings.ContainsRune(" \t\n;&|()<>", r) }) {
		w = strings.Trim(w, `'"`)
		if repoPath(w) {
			out = append(out, path.Join(dir, w))
		}
	}
	return out
}

var scriptExts = []string{".sh", ".bash", ".py", ".js", ".mjs", ".cjs", ".ts", ".rb", ".pl", ".php"}

// repoPath: a word that names a file in the repo, not a flag, a variable or
// an absolute path; `./...` is a package pattern.
func repoPath(w string) bool {
	if w == "" || strings.ContainsAny(w[:1], "-$/~") || strings.Contains(w, "://") || strings.ContainsAny(w, "=*") || strings.Contains(w, "...") {
		return false
	}
	return strings.Contains(w, "/") || slices.Contains(scriptExts, path.Ext(w))
}

// runPart is what matters of a run file: a package.json's scripts, any
// other file whole, so a new dependency asks nothing.
func runPart(file string, data []byte) string {
	if path.Base(file) != "package.json" {
		return string(data)
	}
	var p map[string]json.RawMessage // exact keys: a struct field matches "Scripts" too
	if json.Unmarshal(data, &p) != nil {
		return string(data)
	}
	return string(p["scripts"])
}

// lineAsks: main's lines run in the branch's tree, so a branch that edits
// a file one of them runs changes main's check.
func lineAsks(checks []check, main, head readAt) []ask {
	steps := map[string][]string{}
	var order []string
	for _, c := range checks {
		for _, f := range runFiles(c.dir, c.command) {
			if _, seen := steps[f]; !seen {
				order = append(order, f)
			}
			if !slices.Contains(steps[f], c.step) {
				steps[f] = append(steps[f], c.step)
			}
		}
	}
	var out []ask
	for _, f := range order {
		if a, ok := runFileAsk(f, main, head, steps[f]); ok {
			out = append(out, a)
		}
	}
	return out
}

func runFileAsk(file string, main, head readAt, steps []string) (ask, bool) {
	steps = slices.Clone(steps)
	sort.Strings(steps)
	return fileAsk(file, main, head, runPart, "main's "+strings.Join(steps, ", ")+" run it")
}

// fileAsk is an edit to file, or ok false when the part of it that counts is
// the same on both sides; why says what makes it main's to say.
func fileAsk(file string, main, head readAt, part func(file string, data []byte) string, why string) (ask, bool) {
	m, onMain := main(file)
	h, onHead := head(file)
	if onMain == onHead && (!onMain || part(file, m) == part(file, h)) {
		return ask{}, false
	}
	detail := fmt.Sprintf("%s %s on this branch, and %s", file, howChanged(onMain, onHead), why)
	// An approval holds for this change: main's content and the branch's.
	// Another edit, or main changing the file, asks again.
	run := &state.RunChange{File: file, Main: part(file, m), Branch: part(file, h)}
	key := strings.Join([]string{detail, run.Main, run.Branch}, "\x00")
	// Terminal: too long for a prompt in the session. A signature may
	// approve it where the approver can be shown exactly what the key holds.
	a := ask{File: file, Part: "the change to " + file, Detail: detail, Key: key, Terminal: true}
	if a.Unsignable = unsignableRun(file, detail, run); a.Unsignable == "" {
		a.Signable, a.Run = true, run
	}
	return a, true
}

func howChanged(onMain, onHead bool) string {
	switch {
	case !onHead:
		return "deleted"
	case !onMain:
		return "added"
	}
	return "changed"
}

// maxRunPart caps each side of a run file reeve pending carries.
const maxRunPart = 64 << 10

// unsignableRun says why an approver can't be shown the change whole: a
// side over the cap, bytes JSON can't carry as they are (not UTF-8), or a
// NUL, which the key's parts are joined with, so the key wouldn't say
// where one side ends.
func unsignableRun(file, detail string, run *state.RunChange) string {
	for _, side := range []struct{ name, part string }{{"main's", run.Main}, {"the branch's", run.Branch}, {"the name", detail}} {
		switch {
		case len(side.part) > maxRunPart:
			return fmt.Sprintf("%s %s is over %d KiB", side.name, file, maxRunPart>>10)
		case !utf8.ValidString(side.part) || strings.Contains(side.part, "\x00"):
			return fmt.Sprintf("%s %s isn't text", side.name, file)
		}
	}
	return ""
}
