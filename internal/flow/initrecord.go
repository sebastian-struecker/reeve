package flow

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/sebastian-struecker/reeve/internal/state"
)

// initRecord is .git/reeve/init.json: what reeve init created, so reeve remove
// deletes only those.
type initRecord struct {
	Created []string `json:"created"`
}

func writeInitRecord(root string, rec initRecord) error {
	w, err := state.Open(root)
	if err != nil {
		return err
	}
	if err := w.Ensure(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(w.InitRecord(), append(data, '\n'), 0o644)
}

// readInitRecord returns nil when there is none (a clone, or a repo set up
// by someone else).
func readInitRecord(root string) (*initRecord, error) {
	w, err := state.Open(root)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(w.InitRecord())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rec initRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("%s: %w", w.InitRecord(), err)
	}
	return &rec, nil
}

func (r *initRecord) has(path string) bool {
	if r == nil {
		return false
	}
	for _, p := range r.Created {
		if p == path {
			return true
		}
	}
	return false
}
