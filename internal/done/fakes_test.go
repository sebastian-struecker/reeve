package done

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)}
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// fakeRun is a run on feature/x (a chore) with settings from yaml, an empty
// root that is no repo, for the stages that read files but not git. Its
// stdout and stderr are the returned buffer.
func fakeRun(t *testing.T, yaml string) (*run, *bytes.Buffer) {
	t.Helper()
	s, err := config.Merge(config.ConfigPath, []byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	o := Options{Stdout: &out, Stderr: &out}
	at := opened{root: t.TempDir(), branch: "feature/x", typ: "chore", settings: &config.Loaded{Settings: s}, work: &state.WorkDir{Dir: t.TempDir()}}
	return &run{o: o, d: deps{readBranch: branchFile}.withDefaults(), opened: at}, &out
}

// branchFile reads the config in root as config.ReadBranch does on a
// session branch, without asking git for the branch.
func branchFile(root string) (*config.Config, error) {
	data, err := os.ReadFile(filepath.Join(root, config.ConfigPath))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return config.ParseConfig(config.ConfigPath, data)
}

// onPath is a lookPath that finds only tools.
func onPath(tools ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		if slices.Contains(tools, name) {
			return "/bin/" + name, nil
		}
		return "", errors.New(name + ": not found")
	}
}
