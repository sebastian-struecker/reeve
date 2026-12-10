package flow

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

type StatusOptions struct {
	Dir    string
	Stdout io.Writer
}

// Status lists this repo's sessions. It only reads.
func Status(o StatusOptions) error {
	repo, err := gitx.MainWorktree(o.Dir)
	if err != nil {
		return err
	}
	if err := config.Initialized(repo); err != nil {
		return err
	}
	return printRepoSessions(o.Stdout, repo)
}

func printRepoSessions(w io.Writer, repo string) error {
	sessions, err := state.ListSessions(repo)
	if err != nil {
		return err
	}
	fmt.Fprint(w, formatSessions(repo, sessions))
	return nil
}

func formatSessions(repo string, sessions []state.Session) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s)\n", filepath.Base(repo), repo)
	if len(sessions) == 0 {
		b.WriteString("  no reeve sessions\n")
		return b.String()
	}
	bw, tw := 0, 0
	for _, s := range sessions {
		bw, tw = max(bw, len(s.Branch)), max(tw, len(s.Type))
	}
	merged := 0
	for _, s := range sessions {
		b.WriteString(sessionLines(s, bw, tw))
		if s.Merged {
			merged++
		}
	}
	if merged > 0 {
		fmt.Fprintf(&b, "  %d merged %s: run `reeve clean`\n", merged, textx.Plural(merged, "session", "sessions"))
	}
	return b.String()
}

func sessionLines(s state.Session, bw, tw int) string {
	wt := s.Worktree
	if wt == "" {
		wt = "(no worktree)"
	}
	out := fmt.Sprintf("%-*s  %-*s  %s", bw, s.Branch, tw, s.Type, wt)
	if s.Merged {
		out += "  merged: run `reeve clean`"
	}
	out += "\n"
	if why := goneNotMerged(s); why != "" {
		out += "    " + why + "\n    " + deleteHint(s) + "\n"
	}
	if s.Outcome != "" {
		out += "    last done: " + s.Outcome
		if s.Moved {
			out += " (the branch has commits since)"
		}
		out += "\n"
	}
	if s.Report != "" {
		out += fmt.Sprintf("    report: %s\n", s.Report)
	}
	return out
}

// goneNotMerged says why reeve keeps a session whose remote branch is gone,
// or "". A gone remote branch usually means its pull request was merged,
// perhaps a newer version of it than this clone's branch.
func goneNotMerged(s state.Session) string {
	if s.Merged || !s.Gone {
		return ""
	}
	return withWhy("its remote branch is gone, but it isn't merged", s.NotMerged)
}

// withWhy adds why, when there is one, to what.
func withWhy(what, why string) string {
	if why == "" {
		return what
	}
	return what + ": " + why
}

// deleteHint is how to delete a session reeve won't call merged.
func deleteHint(s state.Session) string {
	del := "git branch -D " + s.Branch
	if s.Worktree != "" {
		del = "git worktree remove " + runx.ShellQuote(s.Worktree) + " && " + del
	}
	return "if " + gitx.DefaultBranch + " has its work (its pull request merged a newer version), delete it yourself: " + del
}
