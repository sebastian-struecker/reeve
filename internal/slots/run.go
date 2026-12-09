// Package slots runs a repo's own commands (reeve test, lint, audit).
package slots

import (
	"fmt"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

type Streams = runx.Streams

type ErrNotSet struct{ Key string }

func (e ErrNotSet) Error() string {
	return fmt.Sprintf("commands.%s is not set in %s on main", e.Key, config.ConfigPath)
}

type Env struct {
	Root     string
	Settings *config.Loaded
}

func Open(dir string) (*Env, error) {
	root, err := gitx.RepoRoot(dir)
	if err != nil {
		return nil, err
	}
	l, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	return &Env{Root: root, Settings: l}, nil
}
