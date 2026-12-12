package claude

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/event"
)

func loadFixture(t *testing.T, name string) *event.Call {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	c, err := parseHook(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return c
}

func TestFixturesDecode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		file, event   string
		kind          event.Kind
		path, command string
	}{
		{"pretooluse-bash.json", event.PreToolUse, event.Shell, "", "git status --short"},
		{"pretooluse-edit.json", event.PreToolUse, event.Write, "/tmp/reeve-scratch/repo1/README", ""},
		{"pretooluse-write.json", event.PreToolUse, event.Write, "/tmp/reeve-scratch/repo1/notes.txt", ""},
		{"pretooluse-read.json", event.PreToolUse, event.Read, "/tmp/reeve-scratch/repo1/README", ""},
		{"posttooluse-bash.json", event.PostToolUse, event.Shell, "", "git status --short"},
		{"posttooluse-edit.json", event.PostToolUse, event.Write, "/tmp/reeve-scratch/repo1/README", ""},
		{"posttooluse-write.json", event.PostToolUse, event.Write, "/tmp/reeve-scratch/repo1/notes.txt", ""},
		{"posttooluse-read.json", event.PostToolUse, event.Read, "/tmp/reeve-scratch/repo1/README", ""},
		{"sessionstart.json", event.SessionStart, event.Other, "", ""},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			t.Parallel()
			in := loadFixture(t, c.file)
			if in.Event != c.event || in.Kind != c.kind {
				t.Fatalf("event %q kind %v", in.Event, in.Kind)
			}
			if in.Session == "" || in.Cwd != "/tmp/reeve-scratch/repo1" {
				t.Fatalf("common fields: %+v", in)
			}
			if in.Path != c.path || in.Command != c.command {
				t.Fatalf("path %q command %q", in.Path, in.Command)
			}
		})
	}
}

func TestParseHookRejectsGarbage(t *testing.T) {
	t.Parallel()
	for _, s := range []string{"", "not json", "[]", `{"cwd": "/x"}`} {
		if _, err := parseHook([]byte(s)); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}

// NotebookEdit and Grep name their path in their own key.
func TestPathKeys(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		payload string
		kind    event.Kind
		path    string
	}{
		{`{"hook_event_name":"PreToolUse","tool_name":"NotebookEdit","tool_input":{"notebook_path":"/r/a.ipynb"}}`, event.Write, "/r/a.ipynb"},
		{`{"hook_event_name":"PreToolUse","tool_name":"Grep","tool_input":{"pattern":"x","path":"/r/src"}}`, event.Search, "/r/src"},
	} {
		in, err := parseHook([]byte(tc.payload))
		if err != nil {
			t.Fatal(err)
		}
		if in.Kind != tc.kind || in.Path != tc.path {
			t.Errorf("%s: kind %v path %q", tc.payload, in.Kind, in.Path)
		}
	}
}

// HumanAsked only in the permission modes where Claude Code puts a hook's
// ask to the person; the description is what the prompt shows under the
// command.
func TestDecodeHumanAsked(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		event, mode, tool string
		want              bool
	}{
		{"PreToolUse", "default", "Bash", true},
		{"PreToolUse", "manual", "Bash", true},
		{"PreToolUse", "acceptEdits", "Bash", true},
		{"PreToolUse", "auto", "Bash", true},
		{"PreToolUse", "bypassPermissions", "Bash", false},
		{"PreToolUse", "dontAsk", "Bash", false},
		{"PreToolUse", "plan", "Bash", false},
		{"PreToolUse", "", "Bash", false},
		{"PreToolUse", "someNewMode", "Bash", false},
		{"PostToolUse", "default", "Bash", false},
		{"PreToolUse", "default", "Write", false},
	} {
		payload := `{"hook_event_name":"` + tc.event + `","permission_mode":"` + tc.mode + `","tool_name":"` + tc.tool +
			`","tool_input":{"command":"reeve approve","description":"approve on b: x","file_path":"/r/a"}}`
		in, err := parseHook([]byte(payload))
		if err != nil {
			t.Fatal(err)
		}
		if in.HumanAsked != tc.want {
			t.Errorf("%s %s %s: HumanAsked %v", tc.event, tc.mode, tc.tool, in.HumanAsked)
		}
		if tc.tool == "Bash" && (len(in.Shown) != 1 || in.Shown[0] != "approve on b: x") {
			t.Errorf("%s %s: Shown %q", tc.event, tc.mode, in.Shown)
		}
	}
}

func TestEncodeHook(t *testing.T) {
	t.Parallel()
	cases := []struct {
		event string
		r     event.Result
		want  string
	}{
		{event.PreToolUse, event.Result{Deny: "no"}, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"no"}}`},
		{event.PreToolUse, event.Result{Ask: "may I"}, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"may I"}}`},
		{event.SessionStart, event.Result{Context: "hi"}, `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"hi"}}`},
		{event.PostToolUse, event.Result{Block: "fix it"}, `{"decision":"block","reason":"fix it"}`},
		{event.PreToolUse, event.Result{Deny: "no", Message: "warn"}, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"no"},"systemMessage":"warn"}`},
		{event.PreToolUse, event.Result{Message: "warn"}, `{"systemMessage":"warn"}`},
	}
	for _, c := range cases {
		b, err := encodeHook(c.event, &c.r)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want+"\n" {
			t.Errorf("%+v: got %s", c.r, b)
		}
	}
}
