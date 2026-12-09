package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func pluginVersion(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../providers/claude/plugin/.claude-plugin/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ Version string }
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m.Version
}

func makeRelease(t *testing.T, version, dist, formula string) (string, error) {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go not found")
	}
	cmd := exec.Command("make", "-s", "-C", root, "release", "VERSION="+version, "DIST="+dist,
		"FORMULA="+formula, "PLATFORMS="+runtime.GOOS+"/"+runtime.GOARCH, "GO="+goBin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// A release for this host, installed by install.sh from the local archives.
func TestReleaseAndInstall(t *testing.T) {
	testenv.Integration(t)
	for _, tool := range []string{"make", "curl", "tar"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not found")
		}
	}
	tmp := t.TempDir()
	// Under Formula/, brew style applies the formula rules.
	dist, formula := filepath.Join(tmp, "dist"), filepath.Join(tmp, "Formula", "reeve.rb")
	version := "v" + pluginVersion(t)

	if out, err := makeRelease(t, "v9.9.9-other", dist, formula); err == nil || !strings.Contains(out, "plugin.json has version") {
		t.Fatalf("a version other than the plugin's was released: %v\n%s", err, out)
	}
	if out, err := makeRelease(t, version, dist, formula); err != nil {
		t.Fatalf("make release: %v\n%s", err, out)
	}
	asset := "reeve_" + runtime.GOOS + "_" + runtime.GOARCH + ".tar.gz"
	sums, err := os.ReadFile(filepath.Join(dist, "checksums.txt"))
	if err != nil || !strings.Contains(string(sums), "  "+asset) {
		t.Fatalf("checksums.txt: %v %q", err, sums)
	}
	// The release PR carries the checksums, so a rebuild must match them.
	dist2 := filepath.Join(tmp, "dist2")
	if out, err := makeRelease(t, version, dist2, filepath.Join(tmp, "reeve2.rb")); err != nil {
		t.Fatalf("make release again: %v\n%s", err, out)
	}
	if sums2, err := os.ReadFile(filepath.Join(dist2, "checksums.txt")); err != nil || string(sums2) != string(sums) {
		t.Fatalf("a rebuild of the same tree changed the archives: %v\n%s\n%s", err, sums, sums2)
	}
	rb, err := os.ReadFile(formula)
	if err != nil || !strings.Contains(string(rb), "/releases/download/"+version+"/"+asset) {
		t.Fatalf("formula: %v\n%s", err, rb)
	}

	prefix := filepath.Join(tmp, "prefix")
	cmd := exec.Command("sh", "../../install.sh")
	cmd.Env = append(os.Environ(), "REEVE_BASE_URL=file://"+dist, "REEVE_PREFIX="+prefix, "HOME="+tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	if v, err := exec.Command(filepath.Join(prefix, "bin", "reeve"), "--version").Output(); err != nil || strings.TrimSpace(string(v)) != "reeve "+version {
		t.Fatalf("reeve --version: %v %q", err, v)
	}
	// The plugin folder came with it, and nothing is left of the swap.
	for _, f := range []string{"share/reeve/.claude-plugin/marketplace.json", "share/reeve/providers/claude/plugin/.claude-plugin/plugin.json"} {
		if _, err := os.Stat(filepath.Join(prefix, f)); err != nil {
			t.Fatalf("install.sh: %v", err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(prefix, "share", ".reeve-*")); len(left) > 0 {
		t.Fatalf("install.sh left %v", left)
	}
	if !strings.Contains(string(rb), `share.install "share/reeve"`) {
		t.Fatalf("formula installs no plugin folder:\n%s", rb)
	}

	// A tampered archive is refused.
	if err := os.WriteFile(filepath.Join(dist, "checksums.txt"), []byte(strings.Repeat("0", 64)+"  "+asset+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("sh", "../../install.sh")
	cmd.Env = append(os.Environ(), "REEVE_BASE_URL=file://"+dist, "REEVE_PREFIX="+prefix, "HOME="+tmp)
	if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "checksum mismatch") {
		t.Fatalf("bad checksum accepted: %v\n%s", err, out)
	}

	if brew, err := exec.LookPath("brew"); err == nil {
		if out, err := exec.Command(brew, "style", formula).CombinedOutput(); err != nil {
			t.Errorf("brew style: %v\n%s", err, out)
		}
	}
}

func TestWorkflowsLint(t *testing.T) {
	al, err := exec.LookPath("actionlint")
	if err != nil {
		t.Skip("actionlint not found")
	}
	cmd := exec.Command(al)
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("actionlint: %v\n%s", err, out)
	}
}
