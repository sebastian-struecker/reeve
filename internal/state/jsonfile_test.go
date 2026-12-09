package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestReadWriteJSON(t *testing.T) {
	testenv.Integration(t) // the file system
	t.Parallel()
	p := filepath.Join(t.TempDir(), "reeve", "x.json")
	var v map[string]int
	if found, err := ReadJSON(p, &v); found || err != nil {
		t.Fatalf("missing file: found=%v err=%v", found, err)
	}
	if err := WriteJSON(p, map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if found, err := ReadJSON(p, &v); !found || err != nil || v["a"] != 1 {
		t.Fatalf("found=%v err=%v v=%v", found, err, v)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o644 {
		t.Errorf("mode %v, want 0644", st.Mode().Perm())
	}
	os.WriteFile(p, []byte("{oops"), 0o644)
	if found, err := ReadJSON(p, &v); !found || err == nil || !strings.Contains(err.Error(), p) {
		t.Fatalf("malformed: found=%v err=%v, want an error naming the file", found, err)
	}
}
