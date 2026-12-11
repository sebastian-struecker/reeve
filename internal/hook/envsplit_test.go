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
		// ${VAR} reads as empty.
		{"${HOME}/x", []string{"/x"}, true},
		{"a${X}b c", []string{"ab", "c"}, true},
		{"${X} b", []string{"b"}, true},
		{`"${X}" b`, []string{"", "b"}, true},
		{"${_a1}x", []string{"x"}, true},
		{`git push ${U}#\q`, []string{"git", "push"}, true},
		{`${U}#a b\q`, nil, true},
		{"${X}x#y z", []string{"x#y", "z"}, true},
		{"", nil, true},
		// env refuses these and runs nothing.
		{`a\qb`, nil, false},
		{`a\`, nil, false},
		{"a 'b", nil, false},
		{`a "b`, nil, false},
		{`"a\cb"`, nil, false},
		{"$HOME", nil, false},
		{"${1}", nil, false},
		{"${X", nil, false},
		{"${X-y}", nil, false},
		{"$", nil, false},
		{"${}", nil, false},
		{"a$}", nil, false},
		{"}${X", nil, false},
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
