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
	return fmt.Sprintf("commands.%s is not set in %s", e.Key, config.ConfigPath)
}

type Env struct {
	Root     string
	Settings *config.Loaded
	Branch   *config.Config // the branch's config, nil for none
	// BranchErr: the branch's config doesn't load, so it adds no lines.
	BranchErr error
	main      MainDirs
}

// gone: the branch removed dir, the folder a line of main's runs in.
func (e *Env) gone(dir string) bool { return e.main.Gone(e.Root, ListMain, dir) }

func Open(dir string) (*Env, error) {
	root, err := gitx.RepoRoot(dir)
	if err != nil {
		return nil, err
	}
	l, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	b, bErr := config.ReadBranch(root)
	return &Env{Root: root, Settings: l, Branch: b, BranchErr: bErr}, nil
}
