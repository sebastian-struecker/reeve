// Package sync keeps a repo's reeve files in step with this reeve: the .gitignore
// block, the git hooks and the drift check.
package sync

import (
	"fmt"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
)

// Drift is one way a repo is behind this reeve, with the one thing that fixes it.
type Drift struct {
	Problem string
	Fix     string
}

func (d Drift) String() string { return d.Problem + "; fix: " + d.Fix }

const (
	FixPlugins = "reeve init --plugins"
)

// Check lists how the repo at root is behind this reeve. l is read from main.
// Drift is a warning: callers never change an exit code because of it.
func Check(root string, l *config.Loaded) ([]Drift, error) {
	return decideDrift(l, gatherDrift(root, l))
}

// driftFacts is what the drift check reads from the clone.
type driftFacts struct {
	pluginOff                               map[string]bool // by provider ID
	hooksInstalled, hooksStale, hooksWanted bool
	gitignore                               gitignorePlan
	gitignoreErr                            error
}

func gatherDrift(root string, l *config.Loaded) driftFacts {
	f := driftFacts{pluginOff: map[string]bool{}}
	for _, p := range provider.Of(l.Providers) {
		f.pluginOff[p.ID] = !p.Driver.Enabled(root)
	}
	f.hooksInstalled, f.hooksStale = GitHooks(root)
	f.hooksWanted = !f.hooksInstalled && GitHooksWanted(root)
	f.gitignore, f.gitignoreErr = planGitignore(root, GitignoreLines(l.Providers))
	return f
}

// decideDrift stops at a .gitignore it can't plan, with the drift so far.
func decideDrift(l *config.Loaded, f driftFacts) ([]Drift, error) {
	out := pluginDrift(l.Providers, f.pluginOff)
	out = append(out, hooksDrift(f.hooksInstalled, f.hooksStale, f.hooksWanted)...)
	if f.gitignoreErr != nil {
		return out, f.gitignoreErr
	}
	out = append(out, gitignoreDrift(f.gitignore)...)
	out = append(out, requiredDrift(l)...)
	out = append(out, ReviewerDrift(l.Reviewers, l.ReviewersSet)...)
	out = append(out, levelDrift(l.Level)...)
	return out, nil
}

func pluginDrift(providers []string, off map[string]bool) []Drift {
	var out []Drift
	for _, p := range provider.Of(providers) {
		if off[p.ID] {
			out = append(out, Drift{fmt.Sprintf("the reeve plugin for %s isn't enabled for this repo", p.Name), FixPlugins})
		}
	}
	return out
}

func hooksDrift(installed, stale, wanted bool) []Drift {
	switch {
	case stale:
		return []Drift{{"reeve's git hooks are missing or out of date in this clone", "reeve init --git-hooks"}}
	case !installed && wanted:
		return []Drift{{"this clone has no reeve git hooks, so git doesn't stop a push that skips reeve done or an agent moving main", "reeve init --git-hooks (or reeve init --no-git-hooks to go without)"}}
	}
	return nil
}

// gitignoreDrift names the files to ignore; an edit by hand fixes it, as
// any line of the repo's own that ignores them counts.
func gitignoreDrift(plan gitignorePlan) []Drift {
	const onBranch = " (on a branch, then reeve done)"
	switch {
	case !plan.stale():
		return nil
	case len(plan.need) == 0:
		return []Drift{{"reeve's .gitignore block isn't needed: no provider needs its files, or the repo ignores them itself", "delete the block from .gitignore" + onBranch}}
	case !plan.hasBlock:
		return []Drift{{"reeve's .gitignore block is missing", "add " + strings.Join(plan.need, ", ") + " to .gitignore" + onBranch}}
	}
	return []Drift{{"reeve's .gitignore block is out of date", "make the block in .gitignore list " + strings.Join(plan.need, ", ") + onBranch}}
}

// ReviewerDrift: no reviewer fails reeve done's reviewers step, unless
// reviewers: [] turned review off.
func ReviewerDrift(reviewers []config.Reviewer, set bool) []Drift {
	if len(reviewers) > 0 || set {
		return nil
	}
	return []Drift{{"no reviewer, so reeve done fails its reviewers step",
		fmt.Sprintf("set reviewers: in %s (reeve done lists every option)", config.ConfigPath)}}
}

// NoReviewerOptions are the ways out of having no reviewer, one per line, and
// that the change must reach main.
func NoReviewerOptions() []string {
	return []string{
		"- set reviewers: in " + config.ConfigPath + " (any command that reads the brief on stdin and prints a JSON array of findings),",
		"- list a provider for its default reviewers (providers: [" + strings.Join(provider.IDs(), ", ") + "]), or",
		"- set reviewers: [] to go without review.",
		"reeve reads these from " + gitx.DefaultBranch + ": a human commits the change there, or pushes the branch that",
		"makes it once with reeve done --skip-review from a terminal.",
	}
}

// levelDrift: level no longer does anything; strict's breaker is a reviewer now.
func levelDrift(level string) []Drift {
	if level == "" {
		return nil
	}
	fix := "delete level: from " + config.ConfigPath + " (on a branch, then reeve done)"
	if level == "strict" {
		fix += "; to keep the breaker, list it with the default reviewer in reviewers: (docs/config.md, Reviewers)"
	}
	return []Drift{{"level: " + level + " no longer does anything", fix}}
}

func requiredDrift(l *config.Loaded) []Drift {
	var missing []string
	for _, k := range config.RequiredCommands() {
		if len(l.Commands.Of(k)) == 0 {
			missing = append(missing, "commands."+k)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return []Drift{{
		fmt.Sprintf("reeve needs %s, not set", strings.Join(missing, ", ")),
		fmt.Sprintf("set %s in %s (on a branch, then reeve done)", strings.Join(missing, ", "), config.ConfigPath),
	}}
}

func driftLines(drift []Drift, err error) []string {
	var lines []string
	for _, d := range drift {
		lines = append(lines, d.String())
	}
	if err != nil {
		lines = append(lines, "drift check incomplete: "+err.Error())
	}
	return lines
}

// ReportLines is the drift for done's report, an incomplete check included.
func ReportLines(root string, l *config.Loaded) []string {
	return driftLines(Check(root, l))
}
