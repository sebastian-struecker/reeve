package config

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestWalkMerge(t *testing.T) {
	t.Parallel()
	type inner struct {
		A string `yaml:"a"`
	}
	var doc yaml.Node
	src := "x: &x {a: 1, bad: 2}\ny: &y {a: 3}\none: *x\nlist: [*x, *y]\n"
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatal(err)
	}
	m := doc.Content[0]
	val := func(key string) *yaml.Node {
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == key {
				return m.Content[i+1]
			}
		}
		t.Fatalf("no %s", key)
		return nil
	}
	typ := reflect.TypeOf(inner{})

	var unknown []string
	walkMerge(val("one"), typ, "p", &unknown)
	if len(unknown) != 1 || !strings.Contains(unknown[0], `"p.bad"`) {
		t.Errorf("one alias: unknown %q", unknown)
	}

	unknown = nil
	walkMerge(val("list"), typ, "p", &unknown)
	if len(unknown) != 1 || !strings.Contains(unknown[0], `"p.bad"`) {
		t.Errorf("list: unknown %q", unknown)
	}
}
