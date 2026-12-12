package propose

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/stacks"
)

// Options are one reeve commands.
type Options struct {
	Dir      string
	Input    []byte // the draft: a commands: block, as in config.yaml
	Write    bool   // write the config once every line passed
	Timeout  time.Duration
	Progress io.Writer // a line as each command starts; nil for none
	Shell    shell     // nil: runx
}

// Result is reeve's answer to a draft.
type Result struct {
	OK       bool      `json:"ok"`
	Problems []string  `json:"problems"` // what keeps the lines from running
	Lines    []Verdict `json:"lines"`
	Written  string    `json:"written,omitempty"` // the config file, once written
}

// Propose checks the draft, runs its lines unless the floor already fails,
// and with Write writes them to the working tree's config, never committed.
func Propose(o Options) (Result, error) {
	root, err := gitx.RepoRoot(o.Dir)
	if err != nil {
		return Result{}, err
	}
	cmds, err := parseDraft(o.Input)
	if err != nil {
		return Result{}, err
	}
	if _, err := renderFile(root, cmds); err != nil { // config's own checks, before anything runs
		return Result{}, err
	}
	r := Result{Problems: floorProblems(stacks.Recognise(root), cmds), Lines: []Verdict{}}
	if len(r.Problems) > 0 {
		return r, nil
	}
	if r, err = runLines(root, cmds, o); err != nil || !r.OK || !o.Write {
		return r, err
	}
	// Read again: the config may have changed while the lines ran.
	out, err := renderFile(root, cmds)
	if err != nil {
		return r, err
	}
	r.Written = config.ConfigPath
	return r, os.WriteFile(filepath.Join(root, config.ConfigPath), out, 0o644)
}

// renderFile is the working tree's config with c's lines.
func renderFile(root string, c config.Commands) ([]byte, error) {
	cur, err := os.ReadFile(filepath.Join(root, config.ConfigPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New(config.ConfigPath + " is missing: run reeve init first")
	}
	if err != nil {
		return nil, err
	}
	return renderConfig(cur, c)
}

// parseDraft refuses any key but commands:, format_check, which runs on
// each edit and stays the human's, and a draft without lines.
func parseDraft(data []byte) (config.Commands, error) {
	var d struct {
		Commands config.Commands `yaml:"commands"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	err := dec.Decode(&d)
	switch {
	case errors.Is(err, io.EOF):
		return config.Commands{}, errors.New("the draft is empty: give a commands: block on stdin")
	case err != nil:
		return config.Commands{}, fmt.Errorf("the draft: %w", err)
	case d.Commands.FormatCheck != "":
		return config.Commands{}, errors.New("the draft: format_check is the human's to set")
	}
	for _, sl := range config.LineSlots {
		if len(d.Commands.Of(sl)) > 0 {
			return d.Commands, nil
		}
	}
	// It replaces every slot, so none would delete the config's lines.
	return config.Commands{}, errors.New("the draft has no lines")
}

// floorProblems: where a stack is recognised, a test and a lint line.
func floorProblems(recs []stacks.Recognition, c config.Commands) []string {
	problems := []string{}
	if len(recs) == 0 {
		return problems
	}
	var found []string
	for _, r := range recs {
		found = append(found, fmt.Sprintf("%s (%s)", r.Key, r.File))
	}
	for _, sl := range config.RequiredCommands() {
		if len(c.Of(sl)) == 0 {
			problems = append(problems, fmt.Sprintf("no %s line: reeve recognised %s, so it needs one", sl, strings.Join(found, ", ")))
		}
	}
	return problems
}
