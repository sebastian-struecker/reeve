package claude

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sebastian-struecker/reeve/internal/event"
)

type input struct {
	SessionID     string `json:"session_id"`
	Cwd           string `json:"cwd"`
	HookEventName string `json:"hook_event_name"`

	// PreToolUse, PostToolUse
	ToolName  string          `json:"tool_name"`
	ToolInput json.RawMessage `json:"tool_input"`
}

type toolInput struct {
	Command      string `json:"command"`       // Bash
	FilePath     string `json:"file_path"`     // Edit, Write, Read, MultiEdit
	NotebookPath string `json:"notebook_path"` // NotebookEdit (unverified, doc.go)
	SearchPath   string `json:"path"`          // Grep, Glob
}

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

// ParseHook needs hook_event_name.
func ParseHook(data []byte) (*event.Call, error) {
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
	} else {
		c.Path = t.FilePath
		if c.Path == "" {
			c.Path = t.NotebookPath
		}
		if c.Path == "" {
			c.Path = t.SearchPath
		}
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

func EncodeHook(eventName string, r *event.Result) ([]byte, error) {
	var o output
	switch {
	case r.Deny != "":
		o.HookSpecificOutput = &specific{HookEventName: eventName, PermissionDecision: "deny", PermissionDecisionReason: r.Deny}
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
