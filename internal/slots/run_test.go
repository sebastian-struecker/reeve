package slots

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestOpenFindsTheRoot(t *testing.T) {
	testenv.Integration(t) // Open finds the worktree's root from a subfolder
	t.Parallel()
	root := testenv.Repo(t, map[string]string{".reeve/config.yaml": config.VersionLine() + "providers: [claude]\n"})
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	env, err := Open(sub)
	if err != nil || env.Root != root {
		t.Fatalf("Open = %+v, %v; want root %s", env, err, root)
	}
}
