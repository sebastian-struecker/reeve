// Package providertest is a made-up second provider for tests, unlike Claude
// Code in format, events and blocking.
package providertest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/provider"
)

const ID = "fake"

const SettingsFile = ".faketool/settings.json"

const YAML = `name: Fake Tool
order: 90
launch: faketool
agent_env: [FAKETOOL_AGENT]
events: [PreToolUse, PostToolUse]
blocks_before: false
long_command: "with faketool's run_long command"
enter_worktree: "Run faketool's chdir {path}, and work only there."
local_files: [.faketool/settings.json]
install_hint: [faketool plugin add reeve]
reviewers:
  - {id: fake-reviewer, run: faketool review, lens: general}
breaker: {id: fake-breaker, run: faketool review, lens: breaker}
`

var once sync.Once

// Register can be called more than once.
func Register() { once.Do(func() { provider.Register(ID, []byte(YAML), Driver{}) }) }

type Payload struct {
	Event   string `json:"event"`
	Session string `json:"session"`
	Cwd     string `json:"cwd"`
	Kind    string `json:"kind"` // read, write, search, shell or other
	Path    string `json:"path"`
	Command string `json:"command"`
}

type Answer struct {
	Event   string `json:"event"`
	Deny    string `json:"deny,omitempty"`
	Block   string `json:"block,omitempty"`
	Context string `json:"context,omitempty"`
	Message string `json:"message,omitempty"`
}

var kinds = map[string]event.Kind{"read": event.Read, "write": event.Write, "search": event.Search, "shell": event.Shell, "other": event.Other}

// Driver logs installs to $FAKETOOL_LOG; FAKETOOL_FAIL=install makes it fail.
type Driver struct{}

func (Driver) Decode(data []byte) (*event.Call, error) {
	var p Payload
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	k, ok := kinds[p.Kind]
	if !ok {
		return nil, fmt.Errorf("fake payload: unknown kind %q", p.Kind)
	}
	return &event.Call{Event: p.Event, Session: p.Session, Cwd: p.Cwd, Kind: k, Path: p.Path, Command: p.Command}, nil
}

func (Driver) Encode(name string, r *event.Result) ([]byte, error) {
	return json.Marshal(Answer{Event: name, Deny: r.Deny, Block: r.Block, Context: r.Context, Message: r.Message})
}

func (Driver) CheckInstall(root string) error { return nil }

func (Driver) Install(root string) (string, error) {
	logLine("install " + root)
	if os.Getenv("FAKETOOL_FAIL") == "install" {
		return "", errors.New("faketool plugin add reeve: failed")
	}
	return "", write(root, `{"reeve": true}`)
}

func (d Driver) Uninstall(root string) error {
	if !d.Enabled(root) {
		return nil
	}
	logLine("uninstall " + root)
	return write(root, `{}`)
}

func (Driver) Enabled(root string) bool {
	b, err := os.ReadFile(filepath.Join(root, SettingsFile))
	var s struct{ Reeve bool }
	return err == nil && json.Unmarshal(b, &s) == nil && s.Reeve
}

func write(root, content string) error {
	path := filepath.Join(root, SettingsFile)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content+"\n"), 0o644)
}

func logLine(s string) {
	if f := os.Getenv("FAKETOOL_LOG"); f != "" {
		if fh, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			fmt.Fprintln(fh, s)
			fh.Close()
		}
	}
}
