package done

import (
	"fmt"
	"slices"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/slots"
)

// commandLines is the report's Commands section: the branch's changes to
// main's command lines and the not-blocking audits.
func (r *run) commandLines() []string {
	var lines []string
	if b, err := r.branchConfig(); err == nil && b != nil {
		lines = append(commandsDiff(r.settings.Commands, b.Commands, r.gone), testsDiff(r.settings.Tests, b.Tests)...)
	}
	return append(lines, notBlockingLines(r.steps)...)
}

// commandsDiff: an added line ran, unless its slot waits for the merge.
func commandsDiff(main, branch config.Commands, gone func(dir string) bool) []string {
	var out []string
	for _, sl := range config.Slots {
		m, b := main.Of(sl), branch.Of(sl)
		added, waits := main.AddedIn(branch, sl, gone)
		for _, line := range added {
			l := fmt.Sprintf("commands.%s: `%s` added on this branch", sl, line)
			if waits {
				l += " (runs once merged: the branch changes main's commands." + sl + ")"
			}
			out = append(out, l)
		}
		for _, line := range m {
			if !slices.ContainsFunc(b, line.Same) {
				out = append(out, fmt.Sprintf("commands.%s: `%s` removed on this branch", sl, line))
			}
		}
	}
	return out
}

func testsDiff(main, branch []string) []string {
	var out []string
	for _, p := range branch {
		if !slices.Contains(main, p) {
			out = append(out, fmt.Sprintf("tests: `%s` added on this branch (counts once merged)", p))
		}
	}
	for _, p := range main {
		if !slices.Contains(branch, p) {
			out = append(out, fmt.Sprintf("tests: `%s` removed on this branch", p))
		}
	}
	return out
}

func notBlockingLines(steps []Step) []string {
	var out []string
	for _, s := range steps {
		if !s.MayFail && s.Status != NotBlocking {
			continue
		}
		result := string(s.Status)
		switch s.Status {
		case OK:
			result = "passed"
		case NotBlocking:
			result = "failed"
		}
		out = append(out, fmt.Sprintf("%s: %s, not blocking (%s)", s.Name, result, slots.NotBlockingWhy))
	}
	return out
}
