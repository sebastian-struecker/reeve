// Package testbuild builds reeve for tests the way it ships.
package testbuild

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Dist runs `make build` into a fresh temp folder: bin/reeve, the layout
// reeve ships in.
func Dist(t testing.TB) string {
	t.Helper()
	makeBin, err := exec.LookPath("make")
	if err != nil {
		t.Skip("make not found")
	}
	dist := filepath.Join(t.TempDir(), "dist")
	cmd := exec.Command(makeBin, "-s", "-C", checkoutRoot(t), "build", "DIST="+dist)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make build: %v\n%s", err, out)
	}
	return dist
}

func checkoutRoot(t testing.TB) string {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "Makefile")); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no checkout root above the test directory")
		}
		dir = parent
	}
}
