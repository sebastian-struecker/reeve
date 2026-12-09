package flow

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestPathClashMsg(t *testing.T) {
	t.Parallel()
	if got := pathClashMsg("/opt/reeve/bin/reeve", "/usr/local/bin/reeve", true); got != "" {
		t.Errorf("the same reeve: %q", got)
	}
	want := "warning: another reeve comes first on your PATH: /usr/local/bin/reeve (PATH entry /usr/local/bin).\n" +
		"  Your terminal and the reeve plugin's hooks run that one, not this reeve (/opt/reeve/bin/reeve).\n" +
		"  Put this reeve's folder before it on PATH; reeve leaves the other tool alone.\n"
	if got := pathClashMsg("/opt/reeve/bin/reeve", "/usr/local/bin/reeve", false); got != want {
		t.Errorf("another reeve:\ngot  %q\nwant %q", got, want)
	}
}

func TestPathClashSkips(t *testing.T) {
	t.Parallel()
	notFound := func(string) (string, error) { return "", errors.New("not found") }
	if got := pathClash("", notFound); got != "" {
		t.Errorf("reeve's own path unknown: %q", got)
	}
	if got := pathClash("/opt/reeve", notFound); got != "" {
		t.Errorf("no reeve on PATH: %q", got)
	}
}

// Boundary: the file system's symbolic and hard links.
func TestSameFile(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir := t.TempDir()
	reeve, other := filepath.Join(dir, "reeve"), filepath.Join(dir, "other")
	testenv.Write(t, reeve, "reeve")
	testenv.Write(t, other, "reeve")
	sym, hard := filepath.Join(dir, "sym"), filepath.Join(dir, "hard")
	if err := os.Symlink(reeve, sym); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(reeve, hard); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		b    string
		want bool
	}{{reeve, true}, {sym, true}, {hard, true}, {other, false}, {filepath.Join(dir, "missing"), false}} {
		if got := sameFile(reeve, c.b); got != c.want {
			t.Errorf("sameFile(reeve, %s) = %v", filepath.Base(c.b), got)
		}
	}
}
