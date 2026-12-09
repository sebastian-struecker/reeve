package done

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
)

// branchConfigAsks gathers what weakenedAsks, testsAsk, reviewersAsk and
// approvalsAsk compare: main's settings and the branch's own config, which
// takes over once merged.
func (r *run) branchConfigAsks(b *config.Config) []ask {
	out := weakenedAsks(r.settings.Commands, b.Commands, r.gone)
	if a, ok := testsAsk(r.settings.Tests, b.Tests); ok {
		out = append(out, a)
	}
	if a, ok := reviewersAsk(r.settings.Reviewers, branchReviewers(b)); ok {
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
			if !gone(line.Dir) && !slices.ContainsFunc(b, line.Same) {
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

// branchReviewers are the reviewers the branch's config gives once merged:
// its own list, or without one its providers' defaults.
func branchReviewers(b *config.Config) []config.Reviewer {
	if b.Reviewers != nil {
		return b.Reviewers
	}
	return config.ProviderReviewers(b.Providers)
}

// reviewersAsk: a reviewer of main's that the branch drops, or whose run
// line or lens it changes, stops reviewing as it did once merged. Adding
// one asks nothing.
func reviewersAsk(main, branch []config.Reviewer) (ask, bool) {
	var dropped, changed, key []string
	for _, m := range main {
		i := slices.IndexFunc(branch, func(b config.Reviewer) bool { return b.ID == m.ID })
		switch {
		case i < 0:
			dropped = append(dropped, "`"+m.ID+"`")
		case branch[i].Run != m.Run || branch[i].Lens != m.Lens:
			changed = append(changed, "`"+m.ID+"`")
			key = append(key, branch[i].ID, branch[i].Run, branch[i].Lens)
		}
	}
	if len(dropped)+len(changed) == 0 {
		return ask{}, false
	}
	var what []string
	if len(dropped) > 0 {
		what = append(what, strings.Join(dropped, ", ")+" dropped")
	}
	if len(changed) > 0 {
		what = append(what, strings.Join(changed, ", ")+" changed")
	}
	detail := fmt.Sprintf("reviewers: %s on this branch (it applies once merged)", strings.Join(what, "; "))
	// An approval holds for what the changed reviewers run.
	return ask{Part: "the change to reviewers", Detail: detail, Key: strings.Join(append([]string{detail}, key...), "\x00")}, true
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
