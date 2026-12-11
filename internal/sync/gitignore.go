package sync

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/provider"
)

const (
	blockStart = "# >>> reeve: managed by `reeve init`, removed by `reeve remove` >>>"
	blockEnd   = "# <<< reeve <<<"
)

// GitignoreLines are the providers' local files; reeve init puts those the
// repo doesn't ignore itself into the block.
func GitignoreLines(providers []string) []string {
	var lines []string
	for _, p := range provider.Of(providers) {
		for _, f := range p.LocalFiles {
			if !slices.Contains(lines, f) {
				lines = append(lines, f)
			}
		}
	}
	return lines
}

// gitignoreParts: before excludes the newline reeve puts in front of the
// block; after starts right after the end marker's line.
type gitignoreParts struct {
	before, after string
	lines         []string
	found         bool
	startLine     int // 1-based line numbers of the markers in the file
	endLine       int
}

func splitGitignore(content string) (gitignoreParts, error) {
	var p gitignoreParts
	offset, lineNo := 0, 0
	start := -1
	for offset < len(content) {
		lineNo++
		end := strings.IndexByte(content[offset:], '\n')
		next := len(content)
		if end >= 0 {
			next = offset + end + 1
		}
		line := strings.TrimRight(content[offset:next], "\r\n")
		switch {
		case start < 0 && line == blockStart:
			start = offset
			p.startLine = lineNo
		case start >= 0 && line == blockEnd:
			p.found = true
			p.endLine = lineNo
			p.before = strings.TrimSuffix(content[:start], "\n")
			p.after = content[next:]
			return p, nil
		case start >= 0:
			p.lines = append(p.lines, line)
		}
		offset = next
	}
	if start >= 0 {
		return p, fmt.Errorf(".gitignore: reeve's block (line %d) has no end marker %q; fix it by hand", p.startLine, blockEnd)
	}
	p.before = content
	return p, nil
}

func (p gitignoreParts) render(lines []string) string {
	if len(lines) == 0 {
		if p.after != "" && p.before != "" && !strings.HasSuffix(p.before, "\n") {
			return p.before + "\n" + p.after
		}
		return p.before + p.after
	}
	block := blockStart + "\n" + strings.Join(lines, "\n") + "\n" + blockEnd + "\n"
	if p.before == "" {
		return block + p.after
	}
	return p.before + "\n" + block + p.after
}

func readGitignore(root string) (content string, exists bool, err error) {
	b, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	return string(b), err == nil, err
}

// repoIgnore counts only the repo's own .gitignore files: a match from
// core.excludesFile or .git/info/exclude is none, since a teammate's clone
// lacks it. Git ranks .gitignore files above both.
func repoIgnore(root, path string) (bool, *gitx.IgnoreMatch, error) {
	ignored, m, err := gitx.CheckIgnoreRepoFiles(root, path)
	if err != nil || m == nil {
		return false, nil, err
	}
	src := filepath.ToSlash(m.Source)
	if filepath.IsAbs(m.Source) || filepath.Base(src) != ".gitignore" || strings.HasPrefix(src, ".git/") {
		return false, nil, nil
	}
	return ignored, m, nil
}

// gitignorePlan's block holds the lines the repo's .gitignore files don't
// already ignore and the user doesn't un-ignore with a !pattern; with none
// left there is no block.
type gitignorePlan struct {
	content, want    string
	exists, hasBlock bool     // the file exists; it holds reeve's block
	need             []string // the lines in the wanted block
	// notes explain lines the user un-ignores with a !pattern, which reeve
	// respects.
	notes []string
}

func planGitignore(root string, lines []string) (gitignorePlan, error) {
	content, exists, err := readGitignore(root)
	if err != nil {
		return gitignorePlan{}, err
	}
	p, err := splitGitignore(content)
	if err != nil {
		return gitignorePlan{}, err
	}
	facts := make([]ignoreFact, 0, len(lines))
	for _, l := range lines {
		ignored, m, err := repoIgnore(root, l)
		if err != nil {
			return gitignorePlan{}, err
		}
		facts = append(facts, ignoreFact{l, ignored, m})
	}
	return decideGitignore(content, exists, p, facts), nil
}

// ignoreFact is repoIgnore's answer for one line.
type ignoreFact struct {
	line    string
	ignored bool
	m       *gitx.IgnoreMatch
}

func decideGitignore(content string, exists bool, p gitignoreParts, facts []ignoreFact) gitignorePlan {
	plan := gitignorePlan{content: content, exists: exists, hasBlock: p.found}
	for _, f := range facts {
		m := f.m
		ours := m != nil && p.found && m.Source == ".gitignore" && m.Line > p.startLine && m.Line < p.endLine
		negated := m != nil && !f.ignored && !ours // the user un-ignores it on purpose
		if m != nil && !f.ignored {
			plan.notes = append(plan.notes, fmt.Sprintf("%s:%d un-ignores %s (%s); reeve respects that and doesn't ignore it, so git may show it as untracked", m.Source, m.Line, f.line, m.Pattern))
		}
		if (!f.ignored || ours) && !negated {
			plan.need = append(plan.need, f.line)
		}
	}
	plan.want = p.render(plan.need)
	return plan
}

type Block struct {
	Created bool // .gitignore didn't exist before
	Changed bool // .gitignore was written
	Present bool // the block is there now
}

// stale ignores line endings and the final newline: an edit by hand that
// leaves the block as reeve writes it counts as in step.
func (p gitignorePlan) stale() bool {
	return !sameText(p.want, p.content) || (!p.exists && p.want != "")
}

func sameText(a, b string) bool {
	norm := func(s string) string { return strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n") }
	return norm(a) == norm(b)
}

func (p gitignorePlan) write(root string) (Block, error) {
	b := Block{Present: len(p.need) > 0}
	if !p.stale() {
		return b, nil
	}
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(p.want), 0o644); err != nil {
		return Block{}, err
	}
	b.Created, b.Changed = !p.exists, true
	return b, nil
}

// UpdateGitignore first notes on w each line the user un-ignores. reeve init
// rolls back on an error.
func UpdateGitignore(root string, providers []string, w io.Writer) (Block, error) {
	p, err := planGitignore(root, GitignoreLines(providers))
	if err != nil {
		return Block{}, err
	}
	for _, n := range p.notes {
		fmt.Fprintf(w, "note: %s\n", n)
	}
	return p.write(root)
}

// RemoveGitignoreBlock restores the rest byte for byte; with
// deleteIfEmpty (init created the file) an emptied file is deleted.
func RemoveGitignoreBlock(root string, deleteIfEmpty bool) error {
	content, exists, err := readGitignore(root)
	if err != nil || !exists {
		return err
	}
	p, err := splitGitignore(content)
	if err != nil || !p.found {
		return err
	}
	out := p.render(nil)
	path := filepath.Join(root, ".gitignore")
	if out == "" && deleteIfEmpty {
		return os.Remove(path)
	}
	return os.WriteFile(path, []byte(out), 0o644)
}

func HasGitignoreBlock(root string) (bool, error) {
	content, _, err := readGitignore(root)
	if err != nil {
		return false, err
	}
	p, err := splitGitignore(content)
	return p.found, err
}
