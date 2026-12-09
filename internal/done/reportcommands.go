package done

import (
	"fmt"
	"slices"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/slots"
)

// commandLines is the report's Commands section: the branch's changes to
// main's command lines, which run once merged, and the not-blocking audits.
func (r *run) commandLines() []string {
	var lines []string
	if b, err := r.d.readBranch(r.root); err == nil && b != nil {
		lines = append(commandsDiff(r.settings.Commands, b.Commands), testsDiff(r.settings.Tests, b.Tests)...)
	}
	return append(lines, notBlockingLines(r.steps)...)
}

func commandsDiff(main, branch config.Commands) []string {
	var out []string
	for _, sl := range config.Slots {
		m, b := main.Of(sl), branch.Of(sl)
		for _, line := range b {
			if !slices.ContainsFunc(m, sameCommand(line)) {
				out = append(out, fmt.Sprintf("commands.%s: `%s` added on this branch (runs once merged)", sl, line))
			}
		}
		for _, line := range m {
			if !slices.ContainsFunc(b, sameCommand(line)) {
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
