package provider

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestShippedProviders(t *testing.T) {
	t.Parallel()
	ps := All()
	if len(ps) == 0 || ps[0].ID != "claude" {
		t.Fatalf("providers = %v, want claude first", IDs())
	}
	c, _ := Get("claude")
	if c.Name != "Claude Code" || c.Launch != "claude" || !c.BlocksBefore {
		t.Errorf("claude = %+v", c)
	}
	if len(c.Reviewers) != 1 || c.Reviewers[0].ID != "opus" || c.Breaker == nil {
		t.Errorf("claude reviewers = %+v, breaker %+v", c.Reviewers, c.Breaker)
	}
	if b, ok := Bare(); !ok || b != c {
		t.Errorf("Bare = %v, want claude", b)
	}
	if got := Of([]string{"nope", "claude"}); len(got) != 1 || got[0] != c {
		t.Errorf("Of = %v", got)
	}
}

const good = `name: Tool
order: 5
launch: tool
events: [PreToolUse]
blocks_before: true
install_hint: [tool plugin add reeve]
`

func TestParseRejects(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, id, yaml, want string }{
		{"unknown key", "t", good + "colour: red\n", "field colour not found"},
		{"no name", "t", strings.Replace(good, "name: Tool\n", "", 1), "name is missing"},
		{"order zero", "t", strings.Replace(good, "order: 5", "order: 0", 1), "order must be"},
		{"no launch", "t", strings.Replace(good, "launch: tool\n", "", 1), "launch is missing"},
		{"enter_worktree without the path", "t", good + "enter_worktree: move in\n", "must name {path}"},
		{"unknown event", "t", strings.Replace(good, "[PreToolUse]", "[Boot]", 1), `"Boot" is not one of`},
		{"blocks without PreToolUse", "t", strings.Replace(good, "[PreToolUse]", "[SessionStart]", 1), "blocks_before needs PreToolUse"},
		{"agent process with a folder", "t", good + "agent_process: [bin/tool]\n", "must be a program's name"},
		{"local file outside the repo", "t", good + "local_files: [../x]\n", "clean path inside the repo"},
		{"no install hint", "t", strings.Replace(good, "install_hint: [tool plugin add reeve]\n", "", 1), "install_hint is missing"},
		{"reviewer without run", "t", good + "reviewers: [{id: r}]\n", "needs an id and a run line"},
		{"breaker without id", "t", good + "breaker: {run: x}\n", "needs an id and a run line"},
		{"id none", "none", good, "can't be a provider ID"},
		{"id with a comma", "a,b", good, "can't be a provider ID"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := parse(tc.id, []byte(tc.yaml)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestParseAccepts(t *testing.T) {
	t.Parallel()
	p, err := parse("t", []byte(good+"agent_process: [tool]\nlocal_files: [.tool/x.json]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "t" || p.Name != "Tool" {
		t.Errorf("p = %+v", p)
	}
}

func TestParseListsEveryProblem(t *testing.T) {
	t.Parallel()
	_, err := parse("t", []byte("order: 1\nlaunch: x\n"))
	if err == nil || !strings.Contains(err.Error(), "providers/t/provider.yaml: name is missing; install_hint is missing") {
		t.Errorf("err = %v", err)
	}
}

func TestLoadNeedsADriver(t *testing.T) {
	t.Parallel()
	fsys := fstest.MapFS{"tool/provider.yaml": {Data: []byte(good)}}
	if _, err := Load(fsys); err == nil || !strings.Contains(err.Error(), "no driver") {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateAll(t *testing.T) {
	t.Parallel()
	a, _ := parse("a", []byte(good+"reviewers: [{id: r, run: x}]\n"))
	b, _ := parse("b", []byte(strings.Replace(good, "order: 5", "order: 6", 1)+"reviewers: [{id: r, run: y}]\n"))
	c, _ := parse("c", []byte(good))
	if err := validateAll([]*Provider{a, b}); err == nil || !strings.Contains(err.Error(), "both have a reviewer r") {
		t.Errorf("same reviewer: %v", err)
	}
	if err := validateAll([]*Provider{a, c}); err == nil || !strings.Contains(err.Error(), "same order") {
		t.Errorf("same order: %v", err)
	}
	if err := validateAll([]*Provider{a, a}); err == nil || !strings.Contains(err.Error(), "defined twice") {
		t.Errorf("twice: %v", err)
	}
	x, _ := parse("x", []byte(good+"bare_hook: true\n"))
	y, _ := parse("y", []byte(strings.Replace(good, "order: 5", "order: 7", 1)+"bare_hook: true\n"))
	if err := validateAll([]*Provider{x, y}); err == nil || !strings.Contains(err.Error(), "both set bare_hook") {
		t.Errorf("two bare_hook: %v", err)
	}
}
