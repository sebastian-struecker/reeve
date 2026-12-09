package flow

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
)

// initSummary is what reeve init prints once it is done.
func initSummary(r initReport) string {
	var b strings.Builder
	b.WriteString(setupText(r))
	b.WriteString(foundText(r.taken, r.left))
	b.WriteString(beforeDoneText(r))
	b.WriteString(commitText(r.hasBlock))
	b.WriteString(gitHooksText(r.hooks))
	if r.hooksNote != "" {
		b.WriteString(r.hooksNote + "\n")
	}
	if len(r.providers) == 0 {
		b.WriteString(noPluginHint)
	}
	return b.String()
}

func setupText(r initReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "reeve is set up in this repo (level %s).\n", r.level)
	fmt.Fprintf(&b, "  created  %s\n", config.ConfigPath)
	if r.hasBlock {
		fmt.Fprintf(&b, "  .gitignore  reeve's block ignores %s\n", strings.Join(reevesync.GitignoreLines(r.chosen), ", "))
	}
	for _, p := range r.providers {
		fmt.Fprintf(&b, "  plugin   enabled for this repo only (%s: %s)\n", p.ID, strings.Join(p.LocalFiles, ", "))
	}
	if len(r.providers) == 0 {
		fmt.Fprintf(&b, "  plugin   none; to add one later, name its provider under providers: in %s (on a branch, then reeve done), then run reeve init --plugins\n", config.ConfigPath)
	}
	if len(r.tests) == 0 {
		fmt.Fprintf(&b, "  tests    no test files recognised; list their globs under tests: in %s\n", config.ConfigPath)
	} else {
		fmt.Fprintf(&b, "  tests    %s\n", strings.Join(r.tests, ", "))
	}
	return b.String()
}

// beforeDoneText lists, in one place, what the config still lacks: the
// required commands (without them reeve done skips its tests and lint) and a
// reviewer (without one it fails). Init writes no reviewers:, so the chosen
// providers' are all there are.
func beforeDoneText(r initReport) string {
	var todo []string
	if missing := missingCommands(r.taken); len(missing) > 0 {
		item := fmt.Sprintf("set commands: %s in %s", strings.Join(missing, " and "), config.ConfigPath)
		if len(r.left) > 0 {
			item += " (reeve's suggestions are above)"
		}
		todo = append(todo, item+"; without them reeve done skips those checks")
	}
	if len(reevesync.ReviewerDrift(config.ProviderReviewers(r.chosen), r.noReview)) > 0 {
		todo = append(todo, "set reviewers: in "+config.ConfigPath+", or reviewers: [] to go without review; without either, reeve done fails")
	}
	if len(todo) == 0 {
		return ""
	}
	return "\nBefore your first reeve done:\n  - " + strings.Join(todo, "\n  - ") + "\n"
}

// missingCommands are the required slots no taken suggestion fills.
func missingCommands(taken []suggestion) []string {
	var out []string
	for _, k := range config.RequiredCommands() {
		if !slices.ContainsFunc(taken, func(s suggestion) bool { _, ok := s.lines[k]; return ok }) {
			out = append(out, k)
		}
	}
	return out
}

func commitText(hasBlock bool) string {
	add := "git add .reeve"
	if hasBlock {
		add += " .gitignore"
	}
	msg := gitx.Message{Type: "chore", Subject: "set up reeve"}.Text(defaultConventional())
	return fmt.Sprintf("\nCommit this on %s yourself (reeve never commits):\n  %s && git commit -m %q\n", gitx.DefaultBranch, add, msg)
}

func gitHooksText(hooks []string) string {
	if len(hooks) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\ngit hooks for this clone (reeve remove takes them out):\n")
	for _, h := range hooks {
		fmt.Fprintf(&b, "  %s\n", h)
	}
	b.WriteString("  pre-commit runs reeve check; pre-push lets only reeve done push a session branch or an agent's push; reference-transaction keeps an agent from moving main\n")
	return b.String()
}

// noPluginHint is a line for the file an agent's tool reads, such as
// AGENTS.md, when no plugin hands it reeve's rules.
const noPluginHint = `
No plugin, so nothing tells an agent how to work here. Add this to the
instructions file its tool reads (AGENTS.md, for most):

  This repo uses reeve. Run ` + "`reeve rules`" + ` and follow what it prints.
`
