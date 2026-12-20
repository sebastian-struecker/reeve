package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// Each usage error exits 2 with its message on stderr, before reeve touches a
// repo: they run in an empty folder.
const startUse = "usage: reeve start <slug> --type feature|fix|chore\n       reeve start --here --type feature|fix|chore\n"

func TestUsageErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"status", "--bogus"}, "flag provided but not defined: -bogus\nUsage of reeve status:\n"},
		{[]string{"status", "x"}, "reeve status: usage: reeve status\n"},
		{[]string{"clean", "x"}, "reeve clean: usage: reeve clean\n"},
		{[]string{"remove", "x"}, "reeve remove: usage: reeve remove\n"},
		{[]string{"init", "--level", "strict"}, "flag provided but not defined: -level"},
		{[]string{"init", "--provider", "emacs"}, `reeve init: provider "emacs" is not one of claude`},
		{[]string{"init", "--git-hooks", "--no-git-hooks"}, "reeve init: usage: reeve init [--provider"},
		{[]string{"init", "extra"}, "reeve init: usage: reeve init"},
		{[]string{"init", "--upgrade"}, "flag provided but not defined: -upgrade"},
		{[]string{"init", "--plugins", "--git-hooks"}, "[--git-hooks|--no-git-hooks] | reeve init --plugins\n"},
		{[]string{"init", "--plugins", "extra"}, "[--git-hooks|--no-git-hooks] | reeve init --plugins\n"},
		{[]string{"init", "--plugins", "--provider", "claude"}, "[--git-hooks|--no-git-hooks] | reeve init --plugins\n"},
		{[]string{"start", "x"}, "reeve start: " + startUse},
		{[]string{"start", "--type", "fix"}, "reeve start: " + startUse},
		{[]string{"start", "x", "--here", "--type", "fix"}, "reeve start: " + startUse},
		{[]string{"start", "--here"}, "reeve start: " + startUse},
		{[]string{"start", "x", "--type", "bug"}, "reeve start: --type must be one of feature|fix|chore\n" + startUse},
		{[]string{"start", "a/b", "--type", "fix"}, `reeve start: slug "a/b" must be one path segment, not starting with . or -` + "\n"},
		{[]string{"check", "x"}, "reeve check: usage: reeve check [--quiet]\n"},
		{[]string{"done", "x"}, "reeve done: takes no arguments; usage: reeve done [--draft]"},
		{[]string{"answer"}, `reeve answer: usage: reeve answer <finding-id> fixed|"reason for not fixing"` + "\n"},
		{[]string{"answer", "-x", "fixed"}, "reeve answer: usage: reeve answer"},
		{[]string{"report", "a", "b"}, "reeve report: usage: reeve report [branch]\n"},
		{[]string{"commands", "x"}, "reeve commands: usage: reeve commands [--write]"},
		{[]string{"commands", "--timeout", "soon"}, "invalid value \"soon\" for flag -timeout"},
		{[]string{"rules", "--provider", "nope"}, `reeve rules: provider "nope" is not one of claude`},
		{[]string{"pending", "a", "b"}, "reeve pending: usage: reeve pending [--json] [branch]\n"},
		{[]string{"approval"}, "reeve approval: usage: reeve approval sign --key <file>"},
		{[]string{"approval", "sign"}, "reeve approval: usage: reeve approval sign --key <file>"},
		{[]string{"approval", "sign", "--key", "k", "--expires", "0s"}, "reeve approval: usage: reeve approval sign"},
		{[]string{"approval", "key"}, "reeve approval: usage: reeve approval sign"},
		{[]string{"approve", "a", "b"}, "reeve approve: usage: reeve approve [--test-delete <path>]... [branch]\n       reeve approve --signed"},
		{[]string{"approve", "--signed", "-"}, "reeve approve: usage: reeve approve [--test-delete <path>]... [branch]\n       reeve approve --signed <file|-> <branch>"},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := run(human, tt.args, &out, &errb); code != exitUsage {
				t.Errorf("exit %d", code)
			}
			if !strings.Contains(errb.String(), tt.want) {
				t.Errorf("stderr %q\nwant   %q", errb.String(), tt.want)
			}
			if out.Len() > 0 {
				t.Errorf("stdout %q", out.String())
			}
		})
	}
}

func TestUsageGolden(t *testing.T) {
	t.Parallel()
	want, err := os.ReadFile("testdata/help.golden")
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	usage(&b)
	if b.String() != string(want) {
		t.Errorf("got\n%s\nwant\n%s", b.String(), want)
	}
}

// --help prints to stdout and exits 0, with what each flag takes.
func TestHelpText(t *testing.T) {
	t.Chdir(t.TempDir())
	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"init", "--help"}, []string{"\n  -provider string\n", "\n  -plugins\n"}},
		{[]string{"start", "--help"}, []string{"\n  -type string\n", "feature, fix or chore"}},
		{[]string{"answer", "--help"}, []string{`usage: reeve answer <finding-id> fixed|"reason for not fixing"` + "\n"}},
		{[]string{"test", "--help"}, []string{"Usage of reeve test:\n"}},
		{[]string{"pending", "--help"}, []string{"\n  -json\n"}},
		{[]string{"approval", "sign", "--help"}, []string{"\n  -key string\n", "\n  -expires duration\n"}},
		{[]string{"approve", "--help"}, []string{"\n  -signed string\n"}},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := run(human, tt.args, &out, &errb); code != exitOK {
				t.Errorf("exit %d, stderr %q", code, errb.String())
			}
			for _, w := range tt.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("missing %q in %q", w, out.String())
				}
			}
		})
	}
}
