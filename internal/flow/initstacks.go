package flow

import (
	"bufio"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/stacks"
)

// suggestion is one recognised stack's top command per slot, as commands:
// lines in the stack's folder.
type suggestion struct {
	key, file string
	lines     map[string]config.Line // slot → line
}

// suggestions are the recognised stacks' top commands, root first. A line
// an earlier stack offers isn't offered again (a Makefile's make test,
// which Go's suggestion already runs), and a stack left with none is
// dropped. A workspace's install, which its members share, comes first and
// on its own, so saying no to one stack doesn't lose it.
func suggestions(recs []stacks.Recognition) []suggestion {
	all := make([]map[string]config.Line, len(recs))
	for i, r := range recs {
		all[i] = recognisedLines(r)
	}
	shared := sharedSetup(recs, all)
	out := workspaceSuggestions(shared)
	seen := map[string]bool{}
	for i, r := range recs {
		s := suggestion{key: r.Key, file: r.File, lines: map[string]config.Line{}}
		for sl, line := range all[i] {
			key := sl + " " + line.String()
			if seen[key] || sl == config.SetupSlot && slices.Contains(shared, line) {
				continue
			}
			seen[key] = true
			s.lines[sl] = line
		}
		if len(s.lines) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// sharedSetup are the setup lines a member runs at the root, each once: its
// workspace's install.
func sharedSetup(recs []stacks.Recognition, all []map[string]config.Line) []config.Line {
	var out []config.Line
	for i, r := range recs {
		line, ok := all[i][config.SetupSlot]
		if ok && r.Dir != "" && line.Dir == "" && !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	return out
}

func workspaceSuggestions(lines []config.Line) []suggestion {
	var out []suggestion
	for _, l := range lines {
		out = append(out, suggestion{key: "workspace", file: "the root's lockfile", lines: map[string]config.Line{config.SetupSlot: l}})
	}
	return out
}

// recognisedLines are r's suggested lines by slot, its setup line included.
func recognisedLines(r stacks.Recognition) map[string]config.Line {
	lines := map[string]config.Line{}
	for sl, cmd := range stacks.Suggest(r) {
		lines[sl] = config.Line{Dir: r.Dir, Run: cmd}
	}
	if line, ok := stacks.SetupLine(r); ok {
		lines[config.SetupSlot] = line
	}
	return lines
}

// testGlobs are the recognised stacks' test file globs, each once, for
// tests:.
func testGlobs(recs []stacks.Recognition) []string {
	var out []string
	for _, r := range recs {
		for _, p := range r.Stack.Tests {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

// text is "go (go.mod): test: go test ./...; lint: go vet ./..."; the key
// names a folder's stack, so its lines show without the folder.
func (s suggestion) text() string {
	var parts []string
	for _, sl := range config.LineSlots {
		if line, ok := s.lines[sl]; ok {
			parts = append(parts, sl+": "+strings.Join(strings.Fields(line.Run), " "))
		}
	}
	return fmt.Sprintf("%s (%s): %s", s.key, s.file, strings.Join(parts, "; "))
}

// askStacks offers each stack's suggestion. Only a yes (or Enter) takes
// one; input that runs out takes no more.
func askStacks(in *bufio.Reader, out io.Writer, sugs []suggestion) (taken, left []suggestion) {
	for i, s := range sugs {
		if i == 0 {
			fmt.Fprint(out, "\nreeve done runs the commands in config.yaml's commands:; reeve suggests:\n")
		}
		fmt.Fprintf(out, "  %s\nAdd these to commands:? [Y/n] ", s.text())
		answer, ended := runx.ReadAnswer(in)
		if !ended {
			fmt.Fprintln(out)
			return taken, append(left, sugs[i:]...)
		}
		if answer == "" || runx.Yes(answer) {
			taken = append(taken, s)
		} else {
			left = append(left, s)
		}
	}
	return taken, left
}

// commandsBlock is config.yaml's commands: with the taken lines, in the
// order taken; "" for none.
func commandsBlock(taken []suggestion) (string, error) {
	var c config.Commands
	for _, s := range taken {
		for sl, lines := range map[string]*config.Lines{config.SetupSlot: &c.Setup, "test": &c.Test, "lint": &c.Lint, "audit": &c.Audit} {
			if line, ok := s.lines[sl]; ok {
				*lines = append(*lines, line)
			}
		}
	}
	if len(c.Setup)+len(c.Test)+len(c.Lint)+len(c.Audit) == 0 {
		return "", nil
	}
	return encodeYAML(struct {
		Commands config.Commands `yaml:"commands"`
	}{c})
}

// testsBlock is config.yaml's tests:; "" for none.
func testsBlock(globs []string) (string, error) {
	if len(globs) == 0 {
		return "", nil
	}
	return encodeYAML(struct {
		Tests []string `yaml:"tests"`
	}{globs})
}

func encodeYAML(v any) (string, error) {
	var b strings.Builder
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	err := enc.Encode(v)
	return b.String(), err
}

// foundText: the commands taken, then the suggestions left for later.
func foundText(taken, left []suggestion) string {
	var b strings.Builder
	for _, s := range taken {
		fmt.Fprintf(&b, "  commands %s\n", s.text())
	}
	if len(left) == 0 {
		return b.String()
	}
	b.WriteString("reeve suggests these commands; add the ones you want to commands: in " + config.ConfigPath + ":\n")
	for _, s := range left {
		fmt.Fprintf(&b, "  %s\n", s.text())
	}
	return b.String()
}
