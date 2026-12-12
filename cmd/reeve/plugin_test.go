package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var pluginDir = filepath.Join("..", "..", "providers", "claude", "plugin")

// hookCommands returns, per event in hooks.json, the command hook's argv.
func hookCommands(t *testing.T) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(pluginDir, "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Type    string   `json:"type"`
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for ev, groups := range f.Hooks {
		if len(groups) != 1 || len(groups[0].Hooks) != 1 || groups[0].Matcher != "" {
			t.Fatalf("%s: %+v", ev, groups)
		}
		h := groups[0].Hooks[0]
		if h.Type != "command" {
			t.Fatalf("%s: %+v", ev, h)
		}
		out[ev] = append([]string{h.Command}, h.Args...)
	}
	return out
}

var hookEvents = []string{"PreToolUse", "PostToolUse", "SessionStart"}

// The three hooks run `reeve hook --provider claude <event>` from PATH through a short sh guard.
func TestHooksJSON(t *testing.T) {
	cmds := hookCommands(t)
	if len(cmds) != len(hookEvents) {
		t.Fatalf("events %v", cmds)
	}
	for _, ev := range hookEvents {
		c := cmds[ev]
		if len(c) != 3 || c[0] != "sh" || c[1] != "-c" || !strings.HasSuffix(c[2], "; exec reeve hook --provider claude "+ev) {
			t.Errorf("%s: %q", ev, c)
		}
	}
}

// runHookCommand runs the hook as Claude Code would (exec form), with only
// dir on PATH.
func runHookCommand(t *testing.T, ev, dir string) (stdout, stderr string, code int) {
	t.Helper()
	c := hookCommands(t)[ev]
	sh, err := exec.LookPath(c[0])
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, c[1:]...)
	cmd.Env = []string{"PATH=" + dir}
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		code = exit.ExitCode()
	default:
		t.Fatal(err)
	}
	return out.String(), errb.String(), code
}

// Without reeve on PATH, PreToolUse blocks the tool call (exit 2) and the
// other events fail without blocking (exit 1), all with the message.
func TestHooksWithoutReeve(t *testing.T) {
	empty := t.TempDir()
	for _, ev := range hookEvents {
		want := 1
		if ev == "PreToolUse" {
			want = 2
		}
		_, stderr, code := runHookCommand(t, ev, empty)
		if code != want || strings.TrimSpace(stderr) != "reeve not on PATH; install reeve or disable the reeve plugin" {
			t.Errorf("%s: exit %d, stderr %q; want exit %d and the message", ev, code, stderr, want)
		}
	}
}

func TestHooksRunReeve(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\necho \"reeve $*\"\n"
	if err := os.WriteFile(filepath.Join(dir, "reeve"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, ev := range hookEvents {
		stdout, stderr, code := runHookCommand(t, ev, dir)
		if code != 0 || stdout != "reeve hook --provider claude "+ev+"\n" || stderr != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", ev, code, stdout, stderr)
		}
	}
}

// Each slash command only runs `reeve <its name>`, with no prompts of its own.
func TestCommandsOnlyRunReeve(t *testing.T) {
	reeveCall := regexp.MustCompile("`reeve ([a-z]+)[^`]*`")
	for _, name := range []string{"done", "status", "check"} {
		data, err := os.ReadFile(filepath.Join(pluginDir, "commands", name+".md"))
		if err != nil {
			t.Fatal(err)
		}
		parts := strings.SplitN(string(data), "---\n", 3)
		if len(parts) != 3 || parts[0] != "" {
			t.Fatalf("%s.md: no frontmatter", name)
		}
		if !strings.Contains(parts[1], "allowed-tools: Bash(reeve "+name+":*)") || !strings.Contains(parts[1], "disable-model-invocation: true") {
			t.Errorf("%s.md frontmatter:\n%s", name, parts[1])
		}
		calls := reeveCall.FindAllStringSubmatch(parts[2], -1)
		if len(calls) == 0 {
			t.Errorf("%s.md runs no reeve command", name)
		}
		for _, c := range calls {
			if c[1] != name && c[1] != "answer" {
				t.Errorf("%s.md runs `reeve %s`", name, c[1])
			}
		}
		if strings.Contains(parts[2], "git ") {
			t.Errorf("%s.md mentions git", name)
		}
	}
}

// The commands skill drafts through reeve commands alone: it never writes the
// config itself or commits.
func TestCommandsSkill(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(pluginDir, "skills", "commands", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(string(data), "---\n", 3)
	if len(parts) != 3 || !strings.Contains(parts[1], "name: commands\n") || !strings.Contains(parts[1], "allowed-tools: Bash(reeve commands:*), Read, Grep, Glob\n") {
		t.Fatalf("frontmatter:\n%s", parts[0]+parts[1])
	}
	for _, c := range regexp.MustCompile("`reeve ([a-z]+)[^`]*`").FindAllStringSubmatch(parts[2], -1) {
		if c[1] != "commands" {
			t.Errorf("runs `%s`", c[0])
		}
	}
	for _, w := range []string{"reeve commands --write", "never commit"} {
		if !strings.Contains(parts[2], w) {
			t.Errorf("missing %q", w)
		}
	}
}
