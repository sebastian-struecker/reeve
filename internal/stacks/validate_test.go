package stacks

import (
	"slices"
	"strings"
	"testing"
)

func TestOptionPlaceholders(t *testing.T) {
	t.Parallel()
	v := "{pm} run"
	cases := []struct {
		name string
		o    Option
		want []string
	}{
		{"none", Option{Cmd: "go test"}, nil},
		{"in cmd", Option{Cmd: "{runner} {pm}"}, []string{"runner", "pm"}},
		{"in a value", Option{Value: &v}, []string{"pm"}},
		{"conditions aren't read", Option{Cmd: "x", Contains: "{a}"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := c.o.placeholders(); !slices.Equal(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestValidateOption(t *testing.T) {
	t.Parallel()
	v := "x"
	for _, tc := range []struct {
		name  string
		s     Stack
		o     Option
		gives []string
		names []string
		want  []string // substrings, one per error; none for valid
	}{
		{"valid cmd", Stack{}, Option{Cmd: "go test {pkg}"}, []string{"cmd"}, []string{"pkg"}, nil},
		{"valid value", Stack{}, Option{Value: &v}, []string{"value"}, nil, nil},
		{"none given", Stack{}, Option{}, []string{"cmd"}, nil, []string{"w: needs cmd"}},
		{"wrong key", Stack{}, Option{Value: &v}, []string{"cmd"}, nil, []string{"value doesn't belong here", "needs cmd"}},
		{"script", Stack{Reads: "makefile"}, Option{Cmd: "a", Script: "t"}, []string{"cmd"}, nil, []string{"script needs reads: package-json"}},
		{"target", Stack{Reads: "package-json"}, Option{Cmd: "a", Target: list{"t"}}, []string{"cmd"}, nil, []string{"target needs reads: makefile"}},
		{"conditions only", Stack{}, Option{File: list{"pnpm-workspace.yaml"}}, nil, nil, nil},
		{"conditions only, with a cmd", Stack{}, Option{Cmd: "x"}, nil, nil, []string{"cmd doesn't belong here"}},
		{"placeholder", Stack{}, Option{Cmd: "{nope}"}, []string{"cmd"}, nil, []string{"w: unknown placeholder {nope}"}},
	} {
		errs := tc.s.validateOption("w", tc.o, tc.gives, tc.names...)
		if len(errs) != len(tc.want) {
			t.Errorf("%s: %v, want %d errors", tc.name, errs, len(tc.want))
			continue
		}
		for _, w := range tc.want {
			found := false
			for _, e := range errs {
				found = found || strings.Contains(e.Error(), w)
			}
			if !found {
				t.Errorf("%s: %v, want one with %q", tc.name, errs, w)
			}
		}
	}
}
