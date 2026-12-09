package main

import (
	"io"
	"slices"
	"testing"
)

func TestStepArgs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		rest []string
		help bool
	}{
		{"no arguments: every line", nil, nil, false},
		{"arguments pass on", []string{"-run", "X"}, []string{"-run", "X"}, false},
		{"a leading -- is reeve's separator", []string{"--", "-run", "X"}, []string{"-run", "X"}, false},
		{"--help alone is reeve's", []string{"--help"}, nil, true},
		{"-- --help passes on", []string{"--", "--help"}, []string{"--help"}, false},
		{"--help after an argument passes on", []string{"x", "--help"}, []string{"x", "--help"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if rest, help := stepArgs(tt.args); help != tt.help || !slices.Equal(rest, tt.rest) {
				t.Errorf("got %q %v, want %q %v", rest, help, tt.rest, tt.help)
			}
		})
	}
}

func TestParseInterspersed(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		typ  string
		pos  []string
	}{
		{"flags first", []string{"--type", "fix", "x"}, "fix", []string{"x"}},
		{"flags after", []string{"x", "--type=fix"}, "fix", []string{"x"}},
		{"-- ends the flags", []string{"x", "--", "--type"}, "", []string{"x", "--type"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fs := newFlags("test", io.Discard)
			typ := fs.String("type", "", "")
			pos, err := parseInterspersed(fs, tt.args)
			if err != nil || *typ != tt.typ || !slices.Equal(pos, tt.pos) {
				t.Errorf("got %q %q %v, want %q %q", *typ, pos, err, tt.typ, tt.pos)
			}
		})
	}
}
