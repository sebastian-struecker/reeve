package hook

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestFindDeletes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"a", "b", "-name", "*.tmp", "-delete"}, []string{"a", "b"}},
		{[]string{"a", "!", "-name", "x", "-delete"}, []string{"a"}},
		{[]string{"(", "-name", "x", ")", "-delete"}, []string{}},
		{[]string{"a", "-name", "x"}, nil}, // no -delete
	} {
		got := findDeletes(tc.args)
		if len(got) != len(tc.want) || (len(got) > 0 && !reflect.DeepEqual(got, tc.want)) {
			t.Errorf("findDeletes(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestCopyTargets(t *testing.T) {
	t.Parallel()
	dir := root
	isDir := func(p string) bool { return p == root+"/into" }
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"cp", []string{"a", "b"}, []string{"b"}},
		{"cp", []string{"a", "b", "into"}, []string{"into/a", "into/b"}},
		{"cp", []string{"a", "b", "new/"}, []string{"new/a", "new/b"}},
		{"cp", []string{"a", "b", "new"}, []string{"new/a", "new/b"}}, // several sources go into a folder
		{"mv", []string{"-S", ".bak", "a", "b"}, []string{"b", "a"}},
		{"mv", []string{"a", "b"}, []string{"b", "a"}},
		{"cp", []string{"-t", "d", "x/a", "b"}, []string{"d/a", "d/b"}},
		{"mv", []string{"--target-directory", "d", "a"}, []string{"d/a", "a"}},
		{"ln", []string{"-s", "a"}, nil}, // one operand: nothing written here
		{"install", []string{"-m", "755", "a", "b"}, []string{"b"}},
	} {
		if got := copyTargets(dir, tc.name, tc.args, isDir); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("copyTargets(%s %q) = %q, want %q", tc.name, tc.args, got, tc.want)
		}
	}
}

func TestCommandWrites(t *testing.T) {
	t.Parallel()
	dir := root
	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"rm", []string{"-rf", "a", "b"}, []string{"a", "b"}},
		{"tee", []string{"-a", "log"}, []string{"log"}},
		{"truncate", []string{"-s", "0", "f"}, []string{"f"}},
		{"find", []string{"d", "-delete"}, []string{"d"}},
		{"cp", []string{"a", "b"}, []string{"b"}},
		{"sed", []string{"s/a/b/", "f"}, nil},
		{"cat", []string{"f"}, nil},
	} {
		if got := commandWrites(dir, tc.name, tc.args, func(string) bool { return false }); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("commandWrites(%s %q) = %q, want %q", tc.name, tc.args, got, tc.want)
		}
	}
}

func TestGitWrites(t *testing.T) {
	t.Parallel()
	got := gitWrites("/r", []string{"-C", "sub", "rm", "a.txt"})
	want := []written{{"/r/sub", "a.txt"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("git -C sub rm: %v, want %v", got, want)
	}
	if got := gitWrites("/r", []string{"rm", "--cached", "a"}); got != nil {
		t.Errorf("git rm --cached writes nothing, got %v", got)
	}
	// Without a known folder, -C can't be followed.
	if got := gitWrites("", []string{"-C", "sub", "rm", "a"}); !reflect.DeepEqual(got, []written{{"", "a"}}) {
		t.Errorf("git -C from an unknown folder: %v", got)
	}
}

func TestCmdWrites(t *testing.T) {
	t.Parallel()
	f := newFacts(t, goodConfig)
	c := Cmd{Words: []string{"/bin/rm", "x"}, Redirects: []Redirect{{Op: ">", Target: "out"}, {Op: "<", Target: "in"}}}
	want := []written{{"/d", "out"}, {"/d", "x"}}
	if got := cmdWrites(f, "/d", c); !reflect.DeepEqual(got, want) {
		t.Errorf("cmdWrites = %v, want %v", got, want)
	}
	if got := cmdWrites(f, "/d", Cmd{Redirects: []Redirect{{Op: ">>", Target: "log"}}}); !reflect.DeepEqual(got, []written{{"/d", "log"}}) {
		t.Errorf("a bare redirect: %v", got)
	}
	if got := cmdWrites(f, "/d", Cmd{Words: []string{"git", "-C", "s", "rm", "a"}}); !reflect.DeepEqual(got, []written{{"/d/s", "a"}}) {
		t.Errorf("git: %v", got)
	}
}

func TestTarget(t *testing.T) {
	t.Parallel()
	repo := root
	f := newFacts(t, goodConfig)
	for _, tc := range []struct {
		dir, word, want string
		ok              bool
	}{
		{repo, "a.txt", "a.txt", true},
		{filepath.Join(repo, "sub"), "../b.txt", "b.txt", true},
		{repo, filepath.Join(repo, "c/d.txt"), "c/d.txt", true},
		{repo, "src/*.go", "src/*.go", true},
		{repo, "a[1].txt", "a[1].txt", true},                       // [1] is a glob: it stays one
		{filepath.Join(repo, "x[1]"), "*.go", `x\[1\]/*.go`, true}, // the fixed part is escaped
		{repo, "$HOME/x", "", false},
		{repo, "~/x", "", false},
		{repo, "", "", false},
		{"", "a.txt", "", false},
		{repo, "/etc/passwd", "", false},
	} {
		got, ok := target(f, tc.dir, tc.word)
		if got != tc.want || ok != tc.ok {
			t.Errorf("target(%q, %q) = %q, %v; want %q, %v", tc.dir, tc.word, got, ok, tc.want, tc.ok)
		}
	}
}

func TestWritesFile(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		rd   Redirect
		want bool
	}{
		{Redirect{Op: ">", Target: "out"}, true},
		{Redirect{Op: ">>", Target: "out"}, true},
		{Redirect{Op: ">|", Target: "out"}, true},
		{Redirect{Op: "&>", Target: "out"}, true},
		{Redirect{Op: "<>", Target: "out"}, true},
		{Redirect{Op: ">&", Target: "out"}, true},
		{Redirect{Op: ">", Target: "/dev/null"}, false},
		{Redirect{Op: ">&", Target: "2"}, false},
		{Redirect{Op: ">&", Target: "-"}, false},
		{Redirect{Op: ">&", Target: "/dev/null"}, false},
		{Redirect{Op: "<", Target: "in"}, false},
		{Redirect{Op: "<<", Target: "EOF"}, false},
	} {
		if got := writesFile(c.rd); got != c.want {
			t.Errorf("%s %s: got %v, want %v", c.rd.Op, c.rd.Target, got, c.want)
		}
	}
}

func TestTransfers(t *testing.T) {
	t.Parallel()
	isDir := func(p string) bool { return p == root+"/into" }
	for _, tc := range []struct {
		args []string
		want []gone
	}{
		{[]string{"a", "b"}, []gone{{from: "a", to: "b"}}},
		{[]string{"a", "into"}, []gone{{from: "a", to: "into", into: true}}},
		{[]string{"a", "b/"}, []gone{{from: "a", to: "b/", into: true}}},
		{[]string{"a", "b", "new"}, []gone{{from: "a", to: "new", into: true}, {from: "b", to: "new", into: true}}},
		{[]string{"-t", "d", "a"}, []gone{{from: "a", to: "d", into: true}}},
		{[]string{"--suffix", ".bak", "a", "b"}, []gone{{from: "a", to: "b"}}},
		{[]string{"--suffix=.bak", "a", "b"}, []gone{{from: "a", to: "b"}}},
		{[]string{"-ft", "/tmp", "x_test.go"}, []gone{{from: "x_test.go", to: "/tmp", into: true}}}, // -t grouped with other flags
		{[]string{"-vtd", "a"}, []gone{{from: "a", to: "d", into: true}}},
		{[]string{"--target-directory=d", "a"}, []gone{{from: "a", to: "d", into: true}}},
		{[]string{"-fS", ".bak", "a", "b"}, []gone{{from: "a", to: "b"}}},
		{[]string{"-St", "a", "b"}, []gone{{from: "a", to: "b"}}}, // t is -S's value
		{[]string{"--", "-t", "b"}, []gone{{from: "-t", to: "b"}}},
		{[]string{"a"}, nil},
	} {
		if got := transfers(root, tc.args, isDir); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("transfers(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
}
