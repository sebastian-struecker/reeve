package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestFromMainCachesByCommitAndKey(t *testing.T) {
	testenv.Integration(t) // the file system
	t.Parallel()
	w := &WorkDir{Dir: filepath.Join(t.TempDir(), "reeve")}
	calls := 0
	load := func(v string) func() (string, bool, error) {
		return func() (string, bool, error) { calls++; return v, true, nil }
	}
	get := func(sha, key, v string) string {
		t.Helper()
		got, err := FromMain(Main{Work: w, SHA: sha}, "c.json", key, load(v))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := get("aaa", "k", "one"); got != "one" || calls != 1 {
		t.Fatalf("first read: %q, %d loads", got, calls)
	}
	if got := get("aaa", "k", "two"); got != "one" || calls != 1 {
		t.Fatalf("same commit and key must come from the cache: %q, %d loads", got, calls)
	}
	if got := get("bbb", "k", "three"); got != "three" || calls != 2 {
		t.Fatalf("main moved: %q, %d loads", got, calls)
	}
	if got := get("bbb", "k2", "four"); got != "four" || calls != 3 {
		t.Fatalf("new key: %q, %d loads", got, calls)
	}
}

func TestFromMainWithoutCommitOrKeepCachesNothing(t *testing.T) {
	testenv.Integration(t) // the file system
	t.Parallel()
	w := &WorkDir{Dir: filepath.Join(t.TempDir(), "reeve")}
	if _, err := FromMain(Main{Work: w}, "c.json", "k", func() (int, bool, error) { return 1, true, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := FromMain(Main{Work: w, SHA: "aaa"}, "c.json", "k", func() (int, bool, error) { return 1, false, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("nothing may be written (no .git/reeve/ outside reeve repos): %v", err)
	}
	boom := errors.New("boom")
	if _, err := FromMain(Main{Work: w, SHA: "aaa"}, "c.json", "k", func() (int, bool, error) { return 0, true, boom }); err != boom {
		t.Fatalf("error %v", err)
	}
}

func TestWriteFileAtomicReplacesWhole(t *testing.T) {
	testenv.Integration(t) // the file system
	t.Parallel()
	p := filepath.Join(t.TempDir(), "f")
	if err := writeFileAtomic(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(p, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	entries, _ := os.ReadDir(filepath.Dir(p))
	if string(b) != "new" || len(entries) != 1 {
		t.Fatalf("content %q, %d files", b, len(entries))
	}
	if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode: %v, %v; want 0600", fi.Mode().Perm(), err)
	}
}
