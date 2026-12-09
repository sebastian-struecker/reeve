package main

import (
	"errors"
	"flag"
	"io"
	"testing"
)

func TestShareOf(t *testing.T) {
	t.Parallel()
	for bin, want := range map[string]string{
		"/opt/homebrew/bin/reeve":         "/opt/homebrew/share/reeve",
		"/home/u/.local/bin/reeve":        "/home/u/.local/share/reeve",
		"/home/u/.local/bin/../bin/reeve": "/home/u/.local/share/reeve",
		"bin/reeve":                       "",
	} {
		if got := shareOf(bin); got != want {
			t.Errorf("shareOf(%q) = %q, want %q", bin, got, want)
		}
	}
}

func TestShareDir(t *testing.T) {
	t.Parallel()
	const marketplace = "/opt/homebrew/share/reeve/.claude-plugin/marketplace.json"
	found := func(string) (string, error) { return "/opt/homebrew/bin/reeve", nil }
	for _, tc := range []struct {
		name     string
		lookPath func(string) (string, error)
		present  func(string) bool
		want     string
	}{
		{"a marketplace beside the binary", found, func(p string) bool { return p == marketplace }, "/opt/homebrew/share/reeve"},
		{"no marketplace there (empty, or another package's folder)", found, func(string) bool { return false }, ""},
		{"no reeve on PATH", func(string) (string, error) { return "", errors.New("not found") }, func(string) bool { return true }, ""},
	} {
		if got := shareDir(tc.lookPath, tc.present); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestInitFlagsClash(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, false},
		{[]string{"--provider", "claude", "--git-hooks"}, false},
		{[]string{"--upgrade"}, false},
		{[]string{"--plugins"}, false},
		{[]string{"--upgrade", "--level", "strict"}, true},
		{[]string{"--plugins", "--provider", "claude"}, true},
		{[]string{"--plugins", "--upgrade"}, true},
		{[]string{"--git-hooks", "--no-git-hooks"}, true},
	} {
		fs := flag.NewFlagSet("init", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.String("provider", "", "")
		fs.String("level", "", "")
		upgrade, plugins := fs.Bool("upgrade", false, ""), fs.Bool("plugins", false, "")
		gitHooks, noGitHooks := fs.Bool("git-hooks", false, ""), fs.Bool("no-git-hooks", false, "")
		if err := fs.Parse(tc.args); err != nil {
			t.Fatal(err)
		}
		if got := initFlagsClash(fs, *upgrade, *plugins, *gitHooks, *noGitHooks); got != tc.want {
			t.Errorf("%v: clash = %v, want %v", tc.args, got, tc.want)
		}
	}
}
