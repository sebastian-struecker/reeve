package config

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Commands are the repo's own commands behind reeve's fixed interface.
type Commands struct {
	Test  Lines `yaml:"test,omitempty"`
	Lint  Lines `yaml:"lint,omitempty"`
	Audit Lines `yaml:"audit,omitempty"`
	Setup Lines `yaml:"setup,omitempty"`
	// Run after each edit; {file} becomes the file's shell-quoted path.
	FormatCheck string `yaml:"format_check,omitempty"`
}

// Slots are the commands that run as checks, in reeve done's order of mention.
var Slots = []string{"test", "lint", "audit"}

// SetupSlot's lines prepare a worktree, such as installing dependencies;
// reeve start runs them. It isn't one of Slots: it checks nothing, so a
// branch may change it without approval.
const SetupSlot = "setup"

// LineSlots are every slot that holds command lines, setup first.
var LineSlots = append([]string{SetupSlot}, Slots...)

// Line is one command line: Run, by sh, in Dir, a folder relative to the
// repo root ("" for the root). In YAML a root line is a plain string.
type Line struct {
	Dir string `yaml:"dir,omitempty"`
	Run string `yaml:"run"`
}

// String is the line on one line (a YAML block scalar may hold several),
// after its folder: "npm test", "web: npm test".
func (l Line) String() string {
	if l.Dir == "" {
		return oneLine(l.Run)
	}
	return l.Dir + ": " + oneLine(l.Run)
}

// oneLine joins s's words with single spaces.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (l *Line) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*l = Line{}
		return n.Decode(&l.Run)
	}
	type plain Line
	return n.Decode((*plain)(l))
}

func (l Line) MarshalYAML() (any, error) {
	if l.Dir == "" {
		return l.Run, nil
	}
	type plain Line
	return plain(l), nil
}

// Lines are a slot's command lines: one string, or a list of strings and
// {dir, run} maps.
type Lines []Line

func (l *Lines) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		var line Line
		err := n.Decode(&line)
		*l = Lines{line}
		return err
	case yaml.SequenceNode:
		var list []Line
		err := n.Decode(&list)
		*l = list
		return err
	}
	return fmt.Errorf("line %d: a command line or a list of them", n.Line)
}

// Of gives slot's lines without blank or repeated ones; nil for none or an
// unknown slot.
func (c Commands) Of(slot string) []Line {
	var out []Line
	for _, l := range c.lines(slot) {
		if strings.TrimSpace(l.Run) != "" && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// Same: the same folder and a run that differs only in spacing.
func (l Line) Same(other Line) bool {
	return l.Dir == other.Dir && oneLine(l.Run) == oneLine(other.Run)
}

// AddedIn gives slot's lines that branch adds to c's, each once. waits: branch
// drops or changes one of c's lines, so the slot's change waits for the merge
// whole and a changed line doesn't run beside the old one. A line of c's whose
// folder is gone (gone may be nil) can go without making the slot wait.
func (c Commands) AddedIn(branch Commands, slot string, gone func(dir string) bool) (added []Line, waits bool) {
	mine, theirs := c.Of(slot), branch.Of(slot)
	for _, m := range mine {
		if !slices.ContainsFunc(theirs, m.Same) && (gone == nil || !gone(m.Dir)) {
			waits = true
		}
	}
	for _, b := range theirs {
		if !slices.ContainsFunc(mine, b.Same) && !slices.ContainsFunc(added, b.Same) {
			added = append(added, b)
		}
	}
	return added, waits
}

func (c Commands) lines(slot string) Lines {
	switch slot {
	case "test":
		return c.Test
	case "lint":
		return c.Lint
	case "audit":
		return c.Audit
	case SetupSlot:
		return c.Setup
	}
	return nil
}

// check refuses a folder outside the repo and a folder without a command.
func (c Commands) check(name string) error {
	for _, sl := range LineSlots {
		for i, l := range c.lines(sl) {
			err := ValidDir(l.Dir)
			if err == nil && l.Dir != "" && strings.TrimSpace(l.Run) == "" {
				err = fmt.Errorf("dir %s has no run", l.Dir)
			}
			if err != nil {
				return fmt.Errorf("%s: commands.%s[%d]: %w", name, sl, i, err)
			}
		}
	}
	return nil
}

// ValidDir: "" (the root) or a clean slash path to a folder inside the repo.
func ValidDir(dir string) error {
	switch {
	case dir == "":
		return nil
	case path.IsAbs(dir), strings.Contains(dir, `\`), path.Clean(dir) == "..", strings.HasPrefix(path.Clean(dir), "../"):
		return fmt.Errorf("dir %q is not a folder inside the repo", dir)
	case path.Clean(dir) == ".":
		return fmt.Errorf("dir %q is the root: leave dir out", dir)
	case path.Clean(dir) != dir:
		return fmt.Errorf("dir %q: write it as %q", dir, path.Clean(dir))
	}
	return nil
}

// RequiredCommands: a missing one is drift, never a block.
func RequiredCommands() []string { return []string{"test", "lint"} }
