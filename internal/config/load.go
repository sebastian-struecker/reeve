package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

const (
	ConfigPath = ".reeve/config.yaml"
)

// ErrNotInitialized is returned when main has no .reeve/config.yaml.
var ErrNotInitialized = errors.New("reeve is not set up in this repo: main has no " + ConfigPath)

// errNotOnMain is ErrNotInitialized after `reeve init`, before .reeve/ is
// committed: the fix is a commit, not another init.
type errNotOnMain struct{}

func (errNotOnMain) Error() string {
	return ".reeve/ isn't on " + gitx.DefaultBranch + " yet; commit it on " + gitx.DefaultBranch +
		`: git add .reeve && git commit -m "chore: set up reeve"`
}

func (errNotOnMain) Is(target error) bool { return target == ErrNotInitialized }

// ErrNotOnMain is ErrNotInitialized when the working tree has .reeve/config.yaml.
var ErrNotOnMain error = errNotOnMain{}

// notInitialized says which of the two it is, by whether the working tree
// has the file main lacks.
func notInitialized(inTree bool) error {
	if inTree {
		return ErrNotOnMain
	}
	return ErrNotInitialized
}

// Initialized returns nil when main of the repo at dir has .reeve/config.yaml,
// ErrNotInitialized when it hasn't, and an error wrapping gitx.ErrNoRef
// when there is no main.
func Initialized(dir string) error {
	_, err := gitx.ShowFile(dir, gitx.BranchRef(gitx.DefaultBranch), ConfigPath)
	switch {
	case errors.Is(err, gitx.ErrNotExist):
		return ErrNotInitialized
	case errors.Is(err, gitx.ErrNoRef):
		return fmt.Errorf("this repo has no %s branch; reeve reads its settings from there: %w", gitx.DefaultBranch, err)
	}
	return err
}

// Loaded is a repo's effective settings, read from main.
type Loaded struct {
	*Settings
}

// Load reads from refs/heads/main, never a tag, the working tree or the
// current branch.
func Load(dir string) (*Loaded, error) {
	return LoadAt(dir, gitx.BranchRef(gitx.DefaultBranch))
}

// LoadAt is Load at ref, a commit main was at.
func LoadAt(dir, ref string) (*Loaded, error) {
	f, err := ReadMain(dir, ref)
	if err != nil {
		return nil, err
	}
	if f.Config.Type == "" {
		if err := Initialized(dir); err != nil && !errors.Is(err, ErrNotInitialized) {
			return nil, err
		}
		_, statErr := os.Stat(filepath.Join(dir, ConfigPath))
		return nil, notInitialized(statErr == nil)
	}
	l, err := f.Parse()
	if err != nil {
		return nil, err
	}
	return l, nil
}

// MainFiles hold git objects; Type is "" when a file is missing.
type MainFiles struct {
	Config gitx.Object `json:"config"`
}

// ReadMain reads config.yaml at ref.
func ReadMain(dir, ref string) (MainFiles, error) {
	objs, err := gitx.Objects(dir, ref+":"+ConfigPath)
	if err != nil {
		return MainFiles{}, err
	}
	return MainFiles{Config: objs[0]}, nil
}

// Parse merges config.yaml over the plugin defaults. What can't be read is
// in the error, and the defaults are still returned. It returns nil only
// when the defaults themselves fail.
func (f MainFiles) Parse() (*Loaded, error) {
	s, cfgErr := mainSettings(f.Config)
	if s == nil {
		d, err := Defaults()
		if err != nil {
			return nil, err
		}
		s = d
	}
	return &Loaded{Settings: s}, cfgErr
}

func mainSettings(obj gitx.Object) (*Settings, error) {
	name := gitx.DefaultBranch + ":" + ConfigPath
	switch obj.Type {
	case "":
		return nil, ErrNotInitialized
	case "blob":
		return Merge(name, obj.Data)
	}
	return nil, fmt.Errorf("%s is not a file", name)
}

// ReadBranch reads the worktree's own config.yaml on a branch other than main;
// on main, a detached HEAD or without the file it returns nil and no error.
// reeve done compares it with main's, for what the merge would change.
func ReadBranch(root string) (*Config, error) {
	b, err := gitx.CurrentBranch(root)
	if err != nil || b == gitx.DefaultBranch {
		return nil, nil
	}
	data, err := os.ReadFile(filepath.Join(root, ConfigPath))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil // reeve isn't set up on this branch's tree
	case err != nil:
		return nil, fmt.Errorf("reading %s: %w", ConfigPath, errors.Unwrap(err))
	}
	return ParseConfig(ConfigPath, data)
}
