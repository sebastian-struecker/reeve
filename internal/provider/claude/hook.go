package claude

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/sebastian-struecker/reeve/internal/event"
)

type input struct {
	SessionID      string `json:"session_id"`
	Cwd            string `json:"cwd"`
	HookEventName  string `json:"hook_event_name"`
	PermissionMode string `json:"permission_mode"`

	// PreToolUse, PostToolUse
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
}

type toolInput struct {
	Command      string `json:"command"`       // Bash
	Description  string `json:"description"`   // Bash: shown under the command when Claude Code asks
	FilePath     string `json:"file_path"`     // Edit, Write, Read, MultiEdit
	NotebookPath string `json:"notebook_path"` // NotebookEdit (unverified, doc.go)
	SearchPath   string `json:"path"`          // Grep, Glob
}

// askingModes are the permission modes in which a PreToolUse "ask" reaches
// the person: tested in the app for auto; the docs say auto sends a hook's
// ask to the prompt, not its classifier. bypassPermissions may skip it and
// dontAsk denies it; plan and any mode reeve doesn't know count as no one.
var askingModes = []string{"default", "manual", "acceptEdits", "auto"}

var kinds = map[string]event.Kind{
	"Read":         event.Read,
	"Edit":         event.Write,
	"Write":        event.Write,
	"MultiEdit":    event.Write,
	"NotebookEdit": event.Write,
	"Grep":         event.Search,
	"Glob":         event.Search,
	"Bash":         event.Shell,
}

// parseHook needs hook_event_name.
func parseHook(data []byte) (*event.Call, error) {
	var in input
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, fmt.Errorf("hook input: %w", err)
	}
	if in.HookEventName == "" {
		return nil, errors.New("hook input: hook_event_name is missing")
	}
	var t toolInput
	if len(in.ToolInput) > 0 {
		_ = json.Unmarshal(in.ToolInput, &t) // an odd one gives the zero value
	}
	c := &event.Call{
		Event:   in.HookEventName,
		Session: in.SessionID,
		Cwd:     in.Cwd,
		Kind:    kinds[in.ToolName],
	}
	if c.Kind == event.Shell {
		c.Command = t.Command
		c.Shown = []string{t.Description}
		c.HumanAsked = in.HookEventName == event.PreToolUse && slices.Contains(askingModes, in.PermissionMode)
	} else {
		c.Path = cmp.Or(t.FilePath, t.NotebookPath, t.SearchPath)
	}
	return c, nil
}

type output struct {
	HookSpecificOutput *specific `json:"hookSpecificOutput,omitempty"`
	SystemMessage      string    `json:"systemMessage,omitempty"` // shown to the user
	// PostToolUse "block" adds Reason next to the result of a tool that already ran.
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

type specific struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision,omitempty"`
	PermissionDecisionReason string `json:"permissionDecisionReason,omitempty"`
	AdditionalContext        string `json:"additionalContext,omitempty"`
}

func encodeHook(eventName string, r *event.Result) ([]byte, error) {
	var o output
	switch {
	case r.Deny != "":
		o.HookSpecificOutput = &specific{HookEventName: eventName, PermissionDecision: "deny", PermissionDecisionReason: r.Deny}
	case r.Ask != "":
		o.HookSpecificOutput = &specific{HookEventName: eventName, PermissionDecision: "ask", PermissionDecisionReason: r.Ask}
	case r.Context != "":
		o.HookSpecificOutput = &specific{HookEventName: eventName, AdditionalContext: r.Context}
	}
	if r.Block != "" {
		o.Decision, o.Reason = "block", r.Block
	}
	o.SystemMessage = r.Message
	b, err := json.Marshal(o)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
