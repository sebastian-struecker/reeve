package done

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
)

// branchConfigAsks gathers what weakenedAsks, testsAsk, levelAsk and
// approvalsAsk compare: main's settings and the branch's own config, which
// takes over once merged.
func (r *run) branchConfigAsks(b *config.Config) []ask {
	out := weakenedAsks(r.settings.Commands, b.Commands, r.gone)
	if a, ok := testsAsk(r.settings.Tests, b.Tests); ok {
		out = append(out, a)
	}
	if a, ok := levelAsk(r.settings.Level, b.Level); ok {
		out = append(out, a)
	}
	if a, ok := approvalsAsk(r.settings.Approvals, b.Approvals); ok {
		out = append(out, a)
	}
	return out
}

// weakenedAsks: main's command lines run until the merge and the branch's
// after it, so a branch that drops or changes one of main's lines changes
// main's checks. Adding a line asks nothing, and neither does dropping one
// whose folder the branch deleted: that is a change to the product.
func weakenedAsks(main, branch config.Commands, gone func(dir string) bool) []ask {
	var parts, details []string
	for _, sl := range config.Slots {
		b := branch.Of(sl)
		var dropped []string
		for _, line := range main.Of(sl) {
			if !gone(line.Dir) && !slices.ContainsFunc(b, sameCommand(line)) {
				dropped = append(dropped, "`"+line.String()+"`")
			}
		}
		if len(dropped) == 0 {
			continue
		}
		parts = append(parts, "commands."+sl)
		details = append(details, fmt.Sprintf("commands.%s: %s dropped or changed (the branch has %s)", sl, strings.Join(dropped, ", "), linesText(b)))
	}
	if len(parts) == 0 {
		return nil
	}
	return []ask{{
		Part:   "the change to " + strings.Join(parts, ", "),
		Detail: strings.Join(details, "; ") + "; the branch's lines run once merged",
	}}
}

func linesText(lines []config.Line) string {
	if len(lines) == 0 {
		return "none"
	}
	var out []string
	for _, l := range lines {
		out = append(out, "`"+l.String()+"`")
	}
	return strings.Join(out, ", ")
}

// sameCommand matches a line in the same folder that differs from line only
// in spacing.
func sameCommand(line config.Line) func(config.Line) bool {
	return func(other config.Line) bool { return other.Dir == line.Dir && fields(other.Run) == fields(line.Run) }
}

// testsAsk: a glob the branch drops from tests: stops guarding the files it
// matches once merged. Adding one asks nothing.
func testsAsk(main, branch []string) (ask, bool) {
	var dropped []string
	for _, p := range main {
		if !slices.Contains(branch, p) {
			dropped = append(dropped, "`"+p+"`")
		}
	}
	if len(dropped) == 0 {
		return ask{}, false
	}
	return ask{
		Part:   "the change to tests",
		Detail: fmt.Sprintf("tests: %s dropped on this branch; the files they match stop counting as tests once merged", strings.Join(dropped, ", ")),
	}, true
}

// levelAsk: a lower level once merged turns the breaker, the decline
// approval and blocking audits without a dependency change off.
func levelAsk(main, branch config.Level) (ask, bool) {
	if branch == "" {
		branch = config.Standard // reeve's default
	}
	order := []config.Level{config.Standard, config.Strict}
	if slices.Index(order, branch) >= slices.Index(order, main) {
		return ask{}, false
	}
	return ask{
		Part:   fmt.Sprintf("lowering level to %s", branch),
		Detail: fmt.Sprintf("level: %s on main, %s on this branch (it applies once merged)", main, branch),
	}, true
}

// approvalsAsk: approvals: off once merged turns these questions, this one
// included, into notes.
func approvalsAsk(main, branch config.Approvals) (ask, bool) {
	if !main.Asks() || branch.Asks() {
		return ask{}, false
	}
	return ask{
		Part:   "turning approvals off",
		Detail: "approvals: ask on main, off on this branch (it applies once merged)",
	}, true
}

func fields(cmd string) string { return strings.Join(strings.Fields(cmd), " ") }
