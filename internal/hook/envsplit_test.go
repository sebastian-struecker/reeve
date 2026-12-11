package hook

import (
	"slices"
	"testing"
)

func TestEnvSplit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in   string
		want []string
		ok   bool
	}{
		{"git push", []string{"git", "push"}, true},
		{"  git \t push  ", []string{"git", "push"}, true},
		{"git\rpush\vx\fy", []string{"git", "push", "x", "y"}, true},
		{`git\_push`, []string{"git", "push"}, true},
		{`"a\_b"`, []string{"a b"}, true},
		{`'a\_b'`, []string{`a\_b`}, true},
		{`'a\'b' c`, []string{"a'b", "c"}, true},
		{`'a\\b'`, []string{`a\b`}, true},
		{`"a\"b'c"`, []string{`a"b'c`}, true},
		{`a\tb\nc`, []string{"a\tb\nc"}, true},
		{`git push\c`, []string{"git", "push"}, true},
		{`git push\c more`, []string{"git", "push"}, true},
		{"a #b c", []string{"a"}, true},
		{"a#b c", []string{"a#b", "c"}, true},
		{`a\#b`, []string{"a#b"}, true},
		{"git -c a.b=x> push", []string{"git", "-c", "a.b=x>", "push"}, true},
		{"git -c a.b=` push", []string{"git", "-c", "a.b=`", "push"}, true},
		{"git -c a.b=<( push", []string{"git", "-c", "a.b=<(", "push"}, true},
		{"a;b|c&d", []string{"a;b|c&d"}, true},
		{"''", []string{""}, true},
		{"a''b", []string{"ab"}, true},
		{`a\$b`, []string{"a$b"}, true},
		{"'a$b'", []string{"a$b"}, true},
		{"", nil, true},
		// env refuses these, or their words depend on a variable.
		{`a\qb`, nil, false},
		{`a\`, nil, false},
		{"a 'b", nil, false},
		{`a "b`, nil, false},
		{`"a\cb"`, nil, false},
		{"$HOME", nil, false},
		{"${HOME}/x", nil, false},
		{`"${X}" b`, nil, false},
		{"$", nil, false},
	} {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			got, ok := envSplit(tc.in)
			if ok != tc.ok || !slices.Equal(got, tc.want) {
				t.Errorf("envSplit(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
			}
		})
	}
}
