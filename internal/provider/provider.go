// Package provider is the list of agent tools reeve works with, from their
// provider.yaml and driver; code outside it never names a tool.
package provider

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/provider/claude"
	providerfiles "github.com/sebastian-struecker/reeve/providers"
)

const FileName = "provider.yaml"

type Reviewer struct {
	ID   string `yaml:"id"`
	Run  string `yaml:"run"`
	Lens string `yaml:"lens,omitempty"`
}

// providers/README.md describes each key.
type Provider struct {
	ID            string        `yaml:"-"`
	Name          string        `yaml:"name"`
	Order         int           `yaml:"order"`
	Launch        string        `yaml:"launch"`
	AgentEnv      []string      `yaml:"agent_env"`
	AgentProcess  []string      `yaml:"agent_process"`
	Events        []string      `yaml:"events"`
	BlocksBefore  bool          `yaml:"blocks_before"`
	LongCommand   string        `yaml:"long_command"`
	LongTimeout   time.Duration `yaml:"long_timeout"`
	EnterWorktree string        `yaml:"enter_worktree"`
	LeaveWorktree string        `yaml:"leave_worktree"`
	LocalFiles    []string      `yaml:"local_files"`
	Reviewers     []Reviewer    `yaml:"reviewers"`
	BareHook      bool          `yaml:"bare_hook"`

	Driver Driver `yaml:"-"`
}

// Driver is a provider's code. Only layer 1 starts programs, so a driver runs
// the tool's CLI itself.
type Driver interface {
	Decode(payload []byte) (*event.Call, error)
	Encode(eventName string, r *event.Result) ([]byte, error)
	// CheckInstall refuses an install that would harm the repo at root.
	CheckInstall(root string) error
	// Install enables the plugin for root only; kept is what it changed
	// outside the repo that an uninstall leaves. plugins is the folder
	// reeve's install keeps its plugins in, or "" when it has none.
	Install(root, plugins string) (kept string, err error)
	Uninstall(root string) error
	Enabled(root string) bool
}

var drivers = map[string]Driver{"claude": claude.Driver{}}

// extra are providers registered in code (a test build's fake one).
var extra []*Provider

var (
	mu     sync.Mutex
	loaded []*Provider
)

// Register is for test builds; call it before anything reads the list.
func Register(id string, yamlData []byte, d Driver) {
	p, err := parse(id, yamlData)
	if err != nil {
		panic(err)
	}
	p.Driver = d
	mu.Lock()
	defer mu.Unlock()
	extra = append(extra, p)
	loaded = nil
}

// All returns every provider, by order. make check validates the shipped
// files, so a broken one panics.
func All() []*Provider {
	mu.Lock()
	defer mu.Unlock()
	if loaded == nil {
		ps, err := Load(providerfiles.FS)
		if err != nil {
			panic(err)
		}
		ps = append(ps, extra...)
		if err := validateAll(ps); err != nil {
			panic(err)
		}
		slices.SortFunc(ps, func(a, b *Provider) int { return cmp.Compare(a.Order, b.Order) })
		loaded = ps
	}
	return loaded
}

func IDs() []string {
	var ids []string
	for _, p := range All() {
		ids = append(ids, p.ID)
	}
	return ids
}

func Get(id string) (*Provider, bool) {
	for _, p := range All() {
		if p.ID == id {
			return p, true
		}
	}
	return nil, false
}

// Bare returns the provider whose plugin called `reeve hook <event>` without
// --provider, before providers existed.
func Bare() (*Provider, bool) {
	for _, p := range All() {
		if p.BareHook {
			return p, true
		}
	}
	return nil, false
}

// Of skips unknown IDs.
func Of(ids []string) []*Provider {
	var out []*Provider
	for _, p := range All() {
		if slices.Contains(ids, p.ID) {
			out = append(out, p)
		}
	}
	return out
}

func Load(fsys fs.FS) ([]*Provider, error) {
	files, err := fs.Glob(fsys, "*/"+FileName)
	if err != nil {
		return nil, err
	}
	var out []*Provider
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		id := path.Dir(f)
		p, err := parse(id, data)
		if err != nil {
			return nil, err
		}
		d, ok := drivers[id]
		if !ok {
			return nil, fmt.Errorf("providers/%s: no driver for it in internal/provider", id)
		}
		p.Driver = d
		out = append(out, p)
	}
	return out, nil
}

var knownEvents = []string{event.PreToolUse, event.PostToolUse, event.SessionStart}

func parse(id string, data []byte) (*Provider, error) {
	name := "providers/" + id + "/" + FileName
	var p Provider
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	p.ID = id
	if errs := p.problems(); len(errs) > 0 {
		return nil, fmt.Errorf("%s: %s", name, strings.Join(errs, "; "))
	}
	return &p, nil
}

// problems lists what is wrong with p, in the order of its keys.
func (p *Provider) problems() []string {
	var errs []string
	errs = append(errs, p.basicProblems()...)
	errs = append(errs, p.eventProblems()...)
	errs = append(errs, p.pathProblems()...)
	return append(errs, p.reviewerProblems()...)
}

func (p *Provider) basicProblems() []string {
	var errs []string
	if p.ID == "" || p.ID == "none" || strings.ContainsAny(p.ID, " ,") {
		errs = append(errs, fmt.Sprintf("the folder name %q can't be a provider ID", p.ID))
	}
	if p.Name == "" {
		errs = append(errs, "name is missing")
	}
	if p.Order <= 0 {
		errs = append(errs, "order must be a positive number")
	}
	if p.Launch == "" {
		errs = append(errs, "launch is missing")
	}
	if p.EnterWorktree != "" && !strings.Contains(p.EnterWorktree, "{path}") {
		errs = append(errs, "enter_worktree must name {path}")
	}
	if p.LongTimeout < 0 {
		errs = append(errs, "long_timeout can't be negative")
	}
	return errs
}

func (p *Provider) eventProblems() []string {
	var errs []string
	for _, e := range p.Events {
		if !slices.Contains(knownEvents, e) {
			errs = append(errs, fmt.Sprintf("events: %q is not one of %s", e, strings.Join(knownEvents, ", ")))
		}
	}
	if p.BlocksBefore && !slices.Contains(p.Events, event.PreToolUse) {
		errs = append(errs, fmt.Sprintf("blocks_before needs %s in events", event.PreToolUse))
	}
	return errs
}

func (p *Provider) pathProblems() []string {
	var errs []string
	for _, n := range p.AgentProcess {
		if n == "" || strings.ContainsAny(n, "/ \t") {
			errs = append(errs, fmt.Sprintf("agent_process: %q must be a program's name, without a folder", n))
		}
	}
	for _, f := range p.LocalFiles {
		if f == "" || path.IsAbs(f) || path.Clean(f) != f || strings.HasPrefix(f, "../") {
			errs = append(errs, fmt.Sprintf("local_files: %q must be a clean path inside the repo", f))
		}
	}
	return errs
}

func (p *Provider) reviewerProblems() []string {
	var errs []string
	for _, r := range p.Reviewers {
		if r.ID == "" || strings.TrimSpace(r.Run) == "" {
			errs = append(errs, "every reviewer needs an id and a run line")
		}
	}
	return errs
}

// Reviewer IDs are unique across providers, since a repo with several gets all their reviewers.
func validateAll(ps []*Provider) error {
	ids, orders, reviewers := map[string]bool{}, map[int]string{}, map[string]string{}
	bare := ""
	for _, p := range ps {
		if p.BareHook {
			if bare != "" {
				return fmt.Errorf("providers %s and %s both set bare_hook", bare, p.ID)
			}
			bare = p.ID
		}
		if ids[p.ID] {
			return fmt.Errorf("provider %s is defined twice", p.ID)
		}
		ids[p.ID] = true
		if o, ok := orders[p.Order]; ok {
			return fmt.Errorf("providers %s and %s have the same order %d", o, p.ID, p.Order)
		}
		orders[p.Order] = p.ID
		for _, r := range p.Reviewers {
			if o, ok := reviewers[r.ID]; ok {
				return fmt.Errorf("providers %s and %s both have a reviewer %s", o, p.ID, r.ID)
			}
			reviewers[r.ID] = p.ID
		}
	}
	return nil
}
