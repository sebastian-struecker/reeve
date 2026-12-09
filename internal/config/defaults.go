package config

import (
	_ "embed"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/sebastian-struecker/reeve/internal/provider"
)

//go:embed defaults.yaml
var defaultsYAML []byte

// Settings is the repo's config over the plugin defaults, plus the keys only
// the defaults may set. Version is the repo's; the defaults carry none.
type Settings struct {
	Config  `yaml:",inline"`
	Breaker Reviewer `yaml:"breaker,omitempty"`
	Guards  Guards   `yaml:"guards,omitempty"`
	// True when config.yaml sets reviewers, even to none; else the providers' defaults apply.
	ReviewersSet bool `yaml:"-"`
}

// Guards lists what the hooks block inside agent sessions.
type Guards struct {
	HumanOnly HumanOnly `yaml:"human_only,omitempty"`
}

// HumanOnly are flags and commands only a human may use.
type HumanOnly struct {
	Flags    []string `yaml:"flags,omitempty"`
	Commands []string `yaml:"commands,omitempty"`
}

func Defaults() (*Settings, error) {
	raw, err := defaultsMap()
	if err != nil {
		return nil, err
	}
	return decodeSettings(raw)
}

// defaultsMap parses the embedded defaults once; callers must not modify it.
var defaultsMap = sync.OnceValues(func() (map[string]any, error) {
	doc, err := parseDoc("defaults.yaml", defaultsYAML)
	if err != nil {
		return nil, err
	}
	if unknown := unknownKeys(doc, reflect.TypeOf(Settings{})); len(unknown) > 0 {
		return nil, fmt.Errorf("defaults.yaml: %s", strings.Join(unknown, "; "))
	}
	raw := map[string]any{}
	if err := doc.Decode(&raw); err != nil {
		return nil, fmt.Errorf("defaults.yaml: %w", err)
	}
	return raw, nil
})

// Merge merges a repo config.yaml over the plugin defaults, as mergeMaps does.
func Merge(name string, repoYAML []byte) (*Settings, error) {
	p, err := parseConfig(name, repoYAML)
	if err != nil {
		return nil, err
	}
	base, err := defaultsMap()
	if err != nil {
		return nil, err
	}
	s, err := decodeSettings(mergeMaps(base, p.raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	s.ReviewersSet = p.raw["reviewers"] != nil
	if !s.ReviewersSet {
		s.Reviewers = ProviderReviewers(s.Providers)
	}
	if s.Breaker.Run == "" {
		s.Breaker = providerBreaker(s.Providers)
	}
	return s, nil
}

// ProviderReviewers keeps the providers' order.
func ProviderReviewers(ids []string) []Reviewer {
	var out []Reviewer
	for _, p := range provider.Of(ids) {
		out = append(out, p.Reviewers...)
	}
	return out
}

// providerBreaker is the first listed provider's breaker, if any.
func providerBreaker(ids []string) Reviewer {
	for _, p := range provider.Of(ids) {
		if p.Breaker != nil {
			return *p.Breaker
		}
	}
	return Reviewer{}
}

func decodeSettings(raw map[string]any) (*Settings, error) {
	b, err := yaml.Marshal(raw)
	if err != nil {
		return nil, err
	}
	var s Settings
	if err := yaml.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	if !s.Level.Valid() {
		return nil, fmt.Errorf("level %q is not one of standard, strict", s.Level)
	}
	if !s.Commits.Valid() {
		return nil, fmt.Errorf("commits %q is not one of conventional, plain", s.Commits)
	}
	return &s, nil
}

// mergeMaps modifies neither map. Maps merge recursively, a nil in over is
// absent, and anything else in over (scalars, lists) replaces base's whole.
func mergeMaps(base, over map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		if v == nil {
			continue
		}
		bm, bok := out[k].(map[string]any)
		om, ook := v.(map[string]any)
		if bok && ook {
			out[k] = mergeMaps(bm, om)
		} else {
			out[k] = v
		}
	}
	return out
}
