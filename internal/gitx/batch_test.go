package gitx

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: git cat-file --batch's answers, read back in order.
func TestObjects(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	testenv.Write(t, filepath.Join(repo, "with space.txt"), "a b\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "space")
	main := BranchRef(DefaultBranch)
	objs, err := Objects(wt,
		main+":.reeve/config.yaml",
		main+":nope.yaml",
		main+":with space.txt",
		"refs/heads/absent:.reeve/config.yaml",
		main+":.reeve",
		main+":bad\nname",
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []Object{
		{Type: "blob", Data: []byte("# reeve settings\n")}, // main's copy, not the worktree's
		{},
		{Type: "blob", Data: []byte("a b\n")},
		{},
		{Type: "tree"},
		{},
	}
	for i, w := range want {
		g := objs[i]
		if g.Type != w.Type || (w.Data != nil && string(g.Data) != string(w.Data)) {
			t.Errorf("%d: got %q %q, want %q %q", i, g.Type, g.Data, w.Type, w.Data)
		}
	}
	if _, err := Objects(t.TempDir(), "refs/heads/main:x"); err == nil {
		t.Fatal("no error outside a repo")
	}
}

// Boundary: ls-tree lists every file at a ref, in subfolders too.
func TestListFiles(t *testing.T) {
	testenv.Integration(t)
	repo, wt := scratchRepo(t)
	testenv.Write(t, filepath.Join(repo, "docs", "a.txt"), "a\n")
	testenv.Write(t, filepath.Join(repo, "docs", "sub", "b.txt"), "b\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "docs")
	all, err := ListFiles(wt, BranchRef(DefaultBranch))
	if err != nil || len(all) != 4 || !slices.Contains(all, "docs/sub/b.txt") {
		t.Fatalf("all: %q, %v", all, err)
	}
}

func TestBatchInput(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		specs []string
		ask   []int
		in    string
	}{
		{"one line per spec", []string{"a:x", "b:y z"}, []int{0, 1}, "a:x\nb:y z\n"},
		{"a spec with a line break is not asked", []string{"a", "b\nc", "d\r", "e"}, []int{0, 3}, "a\ne\n"},
		{"no specs", nil, nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ask, in := batchInput(c.specs)
			if !slices.Equal(ask, c.ask) || string(in) != c.in {
				t.Errorf("got %v %q, want %v %q", ask, in, c.ask, c.in)
			}
		})
	}
}

func TestParseBatch(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		out  string
		ask  []int
		n    int
		want []Object
		err  string
	}{
		{"an object", "abc blob 3\nfoo\n", []int{0}, 1, []Object{{"blob", []byte("foo")}}, ""},
		{"an empty object", "abc blob 0\n\n", []int{0}, 1, []Object{{"blob", []byte{}}}, ""},
		{"missing and ambiguous are empty", "a:x missing\nb ambiguous\n", []int{0, 1}, 2, []Object{{}, {}}, ""},
		{"a missing spec with spaces", "main:a b c missing\n", []int{0}, 1, []Object{{}}, ""},
		{"content may hold newlines", "abc blob 4\na\nb\n\ndef tree 0\n\n", []int{0, 1}, 2,
			[]Object{{"blob", []byte("a\nb\n")}, {"tree", []byte{}}}, ""},
		{"answers land at the asked indexes", "abc blob 1\nx\n", []int{2}, 3, []Object{{}, {}, {"blob", []byte("x")}}, ""},
		{"fewer answers than asked", "abc blob 1\nx\n", []int{0, 1}, 2, nil, "short output"},
		{"a bad size", "abc blob big\n", []int{0}, 1, nil, "bad header"},
		{"content cut short", "abc blob 10\nab", []int{0}, 1, nil, "short object"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseBatch([]byte(c.out), c.ask, c.n)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("got %v, want an error with %q", err, c.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

func TestParseBatchCheck(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		out  string
		ask  []int
		n    int
		want []ObjectSize
		err  string
	}{
		{"a blob", "abc blob 3\n", []int{0}, 1, []ObjectSize{{"blob", 3}}, ""},
		{"missing and ambiguous are empty", "a:x y missing\nb ambiguous\n", []int{0, 1}, 2, []ObjectSize{{}, {}}, ""},
		{"answers land at the asked indexes", "abc blob 9\n", []int{1}, 2, []ObjectSize{{}, {"blob", 9}}, ""},
		{"fewer answers than asked", "abc blob 1\n", []int{0, 1}, 2, nil, "1 answers for 2"},
		{"a bad size", "abc blob big\n", []int{0}, 1, nil, "bad line"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := make([]ObjectSize, c.n)
			err := parseBatchCheck([]byte(c.out), c.ask, got)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("got %v, want an error with %q", err, c.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v, %v, want %v", got, err, c.want)
			}
		})
	}
}

// Boundary: git cat-file --batch-check, and the text diff against the
// working tree, which leaves untracked files out.
func TestObjectSizesAndWorktreeTextDiff(t *testing.T) {
	testenv.Integration(t)
	_, wt := scratchRepo(t)
	main := BranchRef(DefaultBranch)
	sizes, err := ObjectSizes(wt, main+":.reeve/config.yaml", main+":nope", main+":bad\nname")
	if err != nil || !reflect.DeepEqual(sizes, []ObjectSize{{"blob", int64(len("# reeve settings\n"))}, {}, {}}) {
		t.Fatalf("sizes: %v %v", sizes, err)
	}
	testenv.Write(t, filepath.Join(wt, "README"), "changed\n")
	testenv.Write(t, filepath.Join(wt, "untracked.txt"), "u\n")
	diff, err := WorktreeTextDiff(wt, main, 0)
	if err != nil || !strings.Contains(string(diff), "+changed") || strings.Contains(string(diff), "untracked") {
		t.Fatalf("diff: %s %v", diff, err)
	}
}
