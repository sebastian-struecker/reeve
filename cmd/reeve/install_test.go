package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// makeInstall installs into prefix, never the real ~/.local.
func makeInstall(t *testing.T, prefix, path string) (string, error) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	makeBin, err := exec.LookPath("make")
	if err != nil {
		t.Skip("make not found")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not found")
	}
	cmd := exec.Command(makeBin, "-s", "-C", root, "install", "PREFIX="+prefix, "DIST="+filepath.Join(t.TempDir(), "dist"), "GO="+goBin)
	cmd.Env = append(os.Environ(), "PATH="+path)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Boundary: make build and make install into a temp prefix.
func TestMakeInstall(t *testing.T) {
	testenv.Integration(t)
	prefix := filepath.Join(t.TempDir(), "local")
	bin := filepath.Join(prefix, "bin")
	sysPath := "/usr/bin:/bin"

	out, err := makeInstall(t, prefix, bin+":"+sysPath)
	if err != nil {
		t.Fatalf("make install: %v\n%s", err, out)
	}
	if strings.Contains(out, "warning") || strings.Contains(out, "note") {
		t.Fatalf("unexpected message:\n%s", out)
	}
	if v, err := exec.Command(filepath.Join(bin, "reeve"), "version").Output(); err != nil || !strings.HasPrefix(string(v), "reeve ") {
		t.Fatalf("reeve version: %v %q", err, v)
	}
	if _, err := os.Stat(filepath.Join(prefix, "share", "reeve", ".claude-plugin", "marketplace.json")); err != nil {
		t.Fatalf("no plugin folder: %v", err)
	}

	// Another reeve first on PATH: say so, change nothing of it.
	other := filepath.Join(t.TempDir(), "brew", "bin")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(other, "reeve"), []byte("#!/bin/sh\n"), 0o755)
	out, err = makeInstall(t, prefix, other+":"+bin+":"+sysPath)
	if err != nil {
		t.Fatalf("clash: %v\n%s", err, out)
	}
	if !strings.Contains(out, "another reeve comes first on your PATH: "+filepath.Join(other, "reeve")) {
		t.Fatalf("no clash message:\n%s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(other, "reeve")); string(b) != "#!/bin/sh\n" {
		t.Fatal("the other reeve was touched")
	}

	// The prefix's bin not on PATH at all.
	out, _ = makeInstall(t, prefix, sysPath)
	if !strings.Contains(out, bin+" is not on your PATH") {
		t.Fatalf("no PATH note:\n%s", out)
	}
}
