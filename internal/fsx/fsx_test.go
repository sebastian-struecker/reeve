package fsx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChecks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	broken := filepath.Join(dir, "broken")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "none"), broken); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		p                              string
		isFile, isDir, exists, present bool
	}{
		{file, true, false, true, true},
		{link, true, false, true, true},
		{dir, false, true, true, true},
		{broken, false, false, false, true},
		{filepath.Join(dir, "none"), false, false, false, false},
	} {
		if IsFile(tc.p) != tc.isFile || IsDir(tc.p) != tc.isDir || Exists(tc.p) != tc.exists || Present(tc.p) != tc.present {
			t.Errorf("%s: IsFile %v IsDir %v Exists %v Present %v", tc.p, IsFile(tc.p), IsDir(tc.p), Exists(tc.p), Present(tc.p))
		}
	}
	real := Real(dir) // t.TempDir may itself sit behind a symlink
	if got := Real(link); got != filepath.Join(real, "f") {
		t.Errorf("Real(link) = %s", got)
	}
	if got := Real(broken); got != broken {
		t.Errorf("Real(broken) = %s, want it unchanged", got)
	}
}

func TestRemove(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time it is already gone
		if err := Remove(file); err != nil {
			t.Fatal(err)
		}
	}
	if Present(file) {
		t.Error("file still there")
	}
}

func TestRealPrefix(t *testing.T) {
	t.Parallel()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(base, "real")
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dst, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		filepath.Join(base, "link"):              dst,
		filepath.Join(base, "link", "gone", "a"): filepath.Join(dst, "gone", "a"),
		filepath.Join(base, "real", "b"):         filepath.Join(dst, "b"),
	} {
		if got := RealPrefix(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}
