package hook

import (
	"slices"
	"testing"
)

func TestHumanOnlyFlag(t *testing.T) {
	t.Parallel()
	flags := []string{"--skip-review", "--force"}
	for _, tc := range []struct {
		args []string
		want string
		ok   bool
	}{
		{[]string{"done", "--skip-review"}, "--skip-review", true},
		{[]string{"done", "--force=true"}, "--force", true},
		{[]string{"done", "--draft"}, "", false},
		{[]string{"done"}, "", false},
	} {
		got, ok := humanOnlyFlag(tc.args, flags)
		if got != tc.want || ok != tc.ok {
			t.Errorf("humanOnlyFlag(%q) = %q, %v; want %q, %v", tc.args, got, ok, tc.want, tc.ok)
		}
	}
	if _, ok := humanOnlyFlag([]string{"done", "--force"}, nil); ok {
		t.Error("no human-only flags: nothing found")
	}
}

func TestHasNoVerify(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		words []string
		want  bool
	}{
		{"the flag", []string{"git", "commit", "--no-verify"}, true},
		{"on push too", []string{"git", "push", "--no-verify"}, true},
		{"an abbreviation git accepts", []string{"git", "commit", "--no-verif"}, true},
		{"the shortest abbreviation", []string{"git", "commit", "--no-v"}, true},
		{"too short to be it", []string{"git", "commit", "--no"}, false},
		{"with a value", []string{"git", "commit", "--no-verify=true"}, true},
		{"after --", []string{"git", "commit", "--", "--no-verify"}, false},
		{"commit's -n", []string{"git", "commit", "-n"}, true},
		{"-n in a cluster", []string{"git", "commit", "-an"}, true},
		{"n as -m's value", []string{"git", "commit", "-mn"}, false},
		{"commit -n after a global option", []string{"git", "-C", "dir", "commit", "-n"}, true},
		{"push's -n is a dry run", []string{"git", "push", "-n"}, false},
		{"another program", []string{"echo", "--no-verify"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := hasNoVerify(tc.words[0], tc.words); got != tc.want {
				t.Errorf("hasNoVerify(%q) = %v, want %v", tc.words, got, tc.want)
			}
		})
	}
}

func TestShellScript(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		cmd    Cmd
		want   string
		wantOK bool
	}{
		{"-c", Cmd{Words: []string{"sh", "-c", "rm x"}}, "rm x", true},
		{"c in a cluster", Cmd{Words: []string{"bash", "-ec", "rm x"}}, "rm x", true},
		{"-c without its script", Cmd{Words: []string{"sh", "-c"}}, "", false},
		{"a script file", Cmd{Words: []string{"bash", "run.sh"}, Redirects: []Redirect{{Op: "<<<", Target: "x"}}}, "", false},
		{"a heredoc", Cmd{Words: []string{"bash"}, Redirects: []Redirect{{Op: "<<", Body: "rm x\n"}}}, "rm x\n", true},
		{"a tab-stripped heredoc", Cmd{Words: []string{"bash"}, Redirects: []Redirect{{Op: "<<-", Body: "rm x\n"}}}, "rm x\n", true},
		{"a here-string", Cmd{Words: []string{"bash", "-x"}, Redirects: []Redirect{{Op: "<<<", Target: "rm x"}}}, "rm x", true},
		{"nothing to read", Cmd{Words: []string{"bash", "-x"}}, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := shellScript(tc.cmd)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("shellScript(%q) = %q, %v; want %q, %v", tc.cmd.Words, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestStripWrappers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		words []string
		want  []string
	}{
		{"no wrapper", []string{"git", "status"}, []string{"git", "status"}},
		{"an assignment", []string{"FOO=1", "git", "push"}, []string{"git", "push"}},
		{"a reserved word", []string{"!", "git", "push"}, []string{"git", "push"}},
		{"env with an option that takes a value", []string{"env", "-u", "X", "git", "push"}, []string{"git", "push"}},
		{"a wrapper by path", []string{"/usr/bin/env", "git"}, []string{"git"}},
		{"sudo -u", []string{"sudo", "-u", "root", "rm", "x"}, []string{"rm", "x"}},
		{"timeout and its duration", []string{"timeout", "-s", "KILL", "5", "git", "push"}, []string{"git", "push"}},
		{"-- ends the options", []string{"nohup", "--", "git"}, []string{"git"}},
		{"wrappers inside wrappers", []string{"A=1", "nice", "-n", "5", "env", "git"}, []string{"git"}},
		{"a wrapper alone", []string{"env"}, nil},
		{"an option's value missing", []string{"env", "-u"}, nil},
		{"a value option ending a bundle", []string{"env", "-iu", "X", "git", "push"}, []string{"git", "push"}},
		{"sudo -Eu", []string{"sudo", "-Eu", "root", "git", "push"}, []string{"git", "push"}},
		{"sudo -iu", []string{"sudo", "-iu", "root", "rm", "x"}, []string{"rm", "x"}},
		{"a value inside the bundle", []string{"xargs", "-0n1", "git", "push"}, []string{"git", "push"}},
		{"a value after =", []string{"env", "--unset=X", "git", "push"}, []string{"git", "push"}},
		{"a bundle without a value option", []string{"sudo", "-iE", "git", "push"}, []string{"git", "push"}},
		{"an option's value missing after a wrapper", []string{"nohup", "env", "-C"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := stripWrappers(tc.words); !slices.Equal(got, tc.want) {
				t.Errorf("stripWrappers(%q) = %q, want %q", tc.words, got, tc.want)
			}
		})
	}
}
