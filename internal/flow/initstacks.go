package flow

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/sebastian-struecker/reeve/internal/stacks"
)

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

// stacksText is "go (go.mod), node@web (web/package.json)".
func stacksText(recs []stacks.Recognition) string {
	var parts []string
	for _, r := range recs {
		parts = append(parts, fmt.Sprintf("%s (%s)", r.Key, r.File))
	}
	return strings.Join(parts, ", ")
}
