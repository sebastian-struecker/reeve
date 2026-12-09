package flow

import (
	"errors"
	"fmt"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
)

func TestRemovableRefusal(t *testing.T) {
	t.Parallel()
	notInit := fmt.Errorf("%w: main has no .reeve/config.yaml", config.ErrNotInitialized)
	tests := []struct {
		name    string
		branch  string
		initErr error
		reeve   []gitx.Change
		want    string
	}{
		{"a clean reeve repo on main", "main", nil, nil, ""},
		{"off main", "fix/x", nil, nil, "reeve remove changes files you then commit on main; switch to main first"},
		{"no reeve on main", "main", notInit, nil, notInit.Error()},
		{"uncommitted and untracked files in .reeve/ are listed", "main", nil,
			[]gitx.Change{{Code: " M", Path: ".reeve/notes.md"}, {Code: "??", Path: ".reeve/notes.txt"}},
			".reeve/ has uncommitted or untracked files that remove would lose; commit or move them first:\n M .reeve/notes.md\n?? .reeve/notes.txt"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := removableRefusal(tt.branch, tt.initErr, tt.reeve)
			if got := fmt.Sprint(err); tt.want == "" && err != nil || tt.want != "" && got != tt.want {
				t.Errorf("got %v\nwant %q", err, tt.want)
			}
		})
	}
}

func TestRemoveGate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, answer string
		tty          bool
		say, err     string
	}{
		{"yes on a terminal goes ahead", "y", true, "", ""},
		{"no keeps everything", "n", true, "\nNothing removed.", "aborted"},
		{"no answer is no", "", true, "\nNothing removed.", "aborted"},
		{"no terminal refuses", "y", false, "", "aborted: reeve remove asks y/N and needs a terminal; run it in your terminal. Nothing removed."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			say, err := removeGate(tt.tty, tt.answer, "Nothing removed.")
			if say != tt.say || fmt.Sprint(err) != tt.err && !(tt.err == "" && err == nil) {
				t.Errorf("got %q, %v; want %q, %q", say, err, tt.say, tt.err)
			}
			if tt.err != "" && !errors.Is(err, ErrAborted) {
				t.Errorf("%v isn't ErrAborted", err)
			}
		})
	}
}
