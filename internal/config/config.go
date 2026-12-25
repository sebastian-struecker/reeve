// Package config reads a repo's .reeve/config.yaml (from main) and merges it
// with the plugin defaults.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/sebastian-struecker/reeve/internal/provider"
)

// CommitStyle is how reeve words the commits it makes.
type CommitStyle string

const (
	Conventional CommitStyle = "conventional"
	Plain        CommitStyle = "plain"
)

func (c CommitStyle) Valid() bool { return c == Conventional || c == Plain }

// Approvals says whether reeve done asks the human about what a branch may
// change; off turns each question into a note in the report, and session
// also lets the agent ask the human in its own session.
type Approvals string

const (
	ApprovalsAsk     Approvals = "ask"
	ApprovalsSession Approvals = "session"
	ApprovalsOff     Approvals = "off"
)

func (a Approvals) Valid() bool {
	return a == ApprovalsAsk || a == ApprovalsSession || a == ApprovalsOff
}

// Asks: blank is the default, ask.
func (a Approvals) Asks() bool { return a != ApprovalsOff }

// InSession: the agent may ask the human for an approval in its session.
func (a Approvals) InSession() bool { return a == ApprovalsSession }

// Looser: a lets through what b would ask about; blank is ask.
func (a Approvals) Looser(b Approvals) bool { return a.rank() < b.rank() }

func (a Approvals) rank() int {
	switch a {
	case ApprovalsOff:
		return 0
	case ApprovalsSession:
		return 1
	}
	return 2
}

// Config is config.yaml.
type Config struct {
	Version int `yaml:"version"`
	// Drift warns when a listed provider isn't enabled in a clone.
	Providers []string `yaml:"providers,omitempty"`
	// Level is read and ignored: every reeve init before its removal wrote
	// it, and the drift check says to delete it.
	Level     string      `yaml:"level,omitempty"`
	Commits   CommitStyle `yaml:"commits,omitempty"`
	Approvals Approvals   `yaml:"approvals,omitempty"`
	Commands  Commands    `yaml:"commands,omitempty"`
	// Tests are the globs, from the repo root, of the files the guards
	// treat as tests.
	Tests []string `yaml:"tests,omitempty"`
	// Protected are the files, as paths, folders or globs from the repo
	// root, whose edits on a branch the human approves.
	Protected []string          `yaml:"protected,omitempty"`
	Bare      map[string]string `yaml:"bare,omitempty"` // blocked command → redirect
	Reviewers []Reviewer        `yaml:"reviewers,omitempty"`
	// Approvers are the keys whose signature approves what waits (reeve
	// approve --signed); only main's count.
	Approvers []Approver `yaml:"approvers,omitempty"`
}

type Reviewer = provider.Reviewer

// Version is the config.yaml format this reeve reads, the only one.
const Version = 1

// VersionLine is the version key a config.yaml starts with.
func VersionLine() string { return fmt.Sprintf("version: %d\n", Version) }

// ParseConfig fails on an unknown key or a version other than Version.
func ParseConfig(name string, data []byte) (*Config, error) {
	p, err := parseConfig(name, data)
	if err != nil {
		return nil, err
	}
	return p.config, nil
}

type parsed struct {
	config *Config
	// raw tells a null from a blank, for merging over the defaults.
	raw map[string]any
}

func parseConfig(name string, data []byte) (*parsed, error) {
	doc, err := parseDoc(name, data)
	if err != nil {
		return nil, err
	}
	if err := checkVersion(name, doc); err != nil {
		return nil, err
	}
	if unknown := unknownKeys(doc, reflect.TypeOf(Config{})); len(unknown) > 0 {
		return nil, fmt.Errorf("%s: %s", name, strings.Join(unknown, "; "))
	}
	c, raw, err := decodeConfig(name, doc)
	if err != nil {
		return nil, err
	}
	if err := checkConfig(name, c, raw); err != nil {
		return nil, err
	}
	return &parsed{config: c, raw: raw}, nil
}

// checkVersion: every config.yaml must have the version key, at Version.
func checkVersion(name string, doc *yaml.Node) error {
	var v struct {
		Version *int `yaml:"version"`
	}
	if doc.Kind != 0 {
		if err := doc.Decode(&v); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	switch {
	case v.Version == nil:
		return fmt.Errorf("%s: version is missing", name)
	case *v.Version != Version:
		return fmt.Errorf("%s: version %d is not one this reeve reads (it reads version %d)", name, *v.Version, Version)
	}
	return nil
}

// decodeConfig also returns the raw map, which tells a null from a blank.
func decodeConfig(name string, doc *yaml.Node) (*Config, map[string]any, error) {
	c, raw := &Config{}, map[string]any{}
	if err := doc.Decode(c); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", name, err)
	}
	if err := doc.Decode(&raw); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", name, err)
	}
	return c, raw, nil
}

func checkConfig(name string, c *Config, raw map[string]any) error {
	for _, pr := range c.Providers {
		if _, ok := provider.Get(pr); !ok {
			return fmt.Errorf("%s: provider %q is not one of %s", name, pr, strings.Join(provider.IDs(), ", "))
		}
	}
	if v, ok := raw["commits"]; ok && v != nil && !c.Commits.Valid() {
		return fmt.Errorf("%s: commits %q is not one of conventional, plain", name, c.Commits)
	}
	if v, ok := raw["approvals"]; ok && v != nil && !c.Approvals.Valid() {
		return fmt.Errorf("%s: approvals %q is not one of ask, session, off", name, c.Approvals)
	}
	for _, p := range c.Tests {
		if err := ValidateTestPattern(p); err != nil {
			return fmt.Errorf("%s: tests: %w", name, err)
		}
	}
	for _, p := range c.Protected {
		if err := validateProtected(p); err != nil {
			return fmt.Errorf("%s: protected: %w", name, err)
		}
	}
	if err := checkApprovers(c.Approvers); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return c.Commands.check(name)
}

// parseDoc allows exactly one YAML document; an empty file gives a zero node.
func parseDoc(name string, data []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return &doc, nil
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		return nil, fmt.Errorf("%s: must hold one YAML document, found another after ---", name)
	}
	return &doc, nil
}

// yamlFields follows ",inline" fields.
func yamlFields(t reflect.Type, into map[string]reflect.Type) {
	for i := range t.NumField() {
		f := t.Field(i)
		tag, opts, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		switch {
		case opts == "inline" && f.Type.Kind() == reflect.Struct:
			yamlFields(f.Type, into)
		case tag != "" && tag != "-":
			into[tag] = f.Type
		}
	}
}

// unknownKeys lists the keys in n that t has no field for, as
// `unknown key "a.b" (line N)`. Aliases are resolved, so each use is checked
// for its own place.
func unknownKeys(n *yaml.Node, t reflect.Type) []string {
	var unknown []string
	walkKeys(n, t, "", &unknown)
	return unknown
}

func walkKeys(n *yaml.Node, t reflect.Type, path string, unknown *[]string) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if n.Kind == yaml.AliasNode && n.Alias != nil {
		walkKeys(n.Alias, t, path, unknown)
		return
	}
	switch {
	case n.Kind == yaml.DocumentNode:
		for _, x := range n.Content {
			walkKeys(x, t, path, unknown)
		}
	case t.Kind() == reflect.Struct && n.Kind == yaml.MappingNode:
		walkStruct(n, t, path, unknown)
	case t.Kind() == reflect.Map && n.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			walkKeys(n.Content[i+1], t.Elem(), joinKey(path, n.Content[i].Value), unknown)
		}
	case t.Kind() == reflect.Slice && n.Kind == yaml.SequenceNode:
		for i, x := range n.Content {
			walkKeys(x, t.Elem(), fmt.Sprintf("%s[%d]", path, i), unknown)
		}
	}
}

func walkStruct(n *yaml.Node, t reflect.Type, path string, unknown *[]string) {
	fields := map[string]reflect.Type{}
	yamlFields(t, fields)
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, val := n.Content[i], n.Content[i+1]
		if k.ShortTag() == "!!merge" { // <<: *anchor or <<: [*a, *b]
			walkMerge(val, t, path, unknown)
			continue
		}
		ft, ok := fields[k.Value]
		if !ok {
			*unknown = append(*unknown, fmt.Sprintf("unknown key %q (line %d)", joinKey(path, k.Value), k.Line))
			continue
		}
		walkKeys(val, ft, joinKey(path, k.Value), unknown)
	}
}

func joinKey(path, k string) string {
	if path == "" {
		return k
	}
	return path + "." + k
}

// walkMerge walks a merge key's value (one alias or a list) against t, the
// type of the mapping it merges into.
func walkMerge(val *yaml.Node, t reflect.Type, path string, unknown *[]string) {
	if val.Kind != yaml.SequenceNode {
		walkKeys(val, t, path, unknown)
		return
	}
	for _, x := range val.Content {
		walkKeys(x, t, path, unknown)
	}
}
