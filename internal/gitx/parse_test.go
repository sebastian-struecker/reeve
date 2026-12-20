package gitx

import (
	"reflect"
	"slices"
	"testing"
)

func TestStatusArgs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		o     StatusOpts
		paths []string
		want  []string
	}{
		{"plain", StatusOpts{}, nil, []string{"status", "--porcelain"}},
		{"ignored files", StatusOpts{Ignored: true}, nil, []string{"status", "--porcelain", "--ignored"}},
		{"ignored folders as one entry", StatusOpts{Ignored: true, IgnoredFolders: true}, nil, []string{"status", "--porcelain", "--ignored=matching"}},
		{"files in untracked folders", StatusOpts{AllUntracked: true}, nil, []string{"status", "--porcelain", "--untracked-files=all"}},
		{"limited to paths", StatusOpts{}, []string{".reeve", "a b"}, []string{"status", "--porcelain", "--", ".reeve", "a b"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := statusArgs(c.o, c.paths); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestParseStatus(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, out string
		want      []Change
	}{
		{"codes and paths", " M a\n?? new/\n!! x.log\n", []Change{{" M", "a"}, {"??", "new/"}, {"!!", "x.log"}}},
		{"a rename keeps git's arrow", "R  old -> new\n", []Change{{"R ", "old -> new"}}},
		{"a quoted path stays quoted", "?? \"a\\tb\"\n", []Change{{"??", "\"a\\tb\""}}},
		{"a line with no path is dropped", "?? \n\n", nil},
		{"no output", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := parseStatus([]byte(c.out)); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestChangeString(t *testing.T) {
	t.Parallel()
	if got := (Change{"??", "new.txt"}).String(); got != "?? new.txt" {
		t.Errorf("got %q", got)
	}
}

func TestTextDiffArgs(t *testing.T) {
	t.Parallel()
	base := []string{"--literal-pathspecs", "diff", "--text", "--no-textconv", "--no-ext-diff", "--no-color",
		"--no-renames", "--src-prefix=a/", "--dst-prefix=b/"}
	for _, c := range []struct {
		name    string
		context int
		paths   []string
		want    []string
	}{
		{"git's default context", -1, nil, append(slices.Clone(base), "a", "b", "--")},
		{"no context", 0, []string{"x"}, append(slices.Clone(base), "-U0", "a", "b", "--", "x")},
		{"wide context", 10, nil, append(slices.Clone(base), "-U10", "a", "b", "--")},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := textDiffArgs([]string{"a", "b"}, c.context, c.paths); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestParseConfigNull(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, out string
		want      map[string]string
	}{
		{"names and values", "reeve.a\n1\x00reeve.b\ntwo words\x00", map[string]string{"reeve.a": "1", "reeve.b": "two words"}},
		{"the last value wins", "reeve.a\n1\x00reeve.a\n3\x00", map[string]string{"reeve.a": "3"}},
		{"a value may hold newlines", "reeve.a\nx\ny\x00", map[string]string{"reeve.a": "x\ny"}},
		{"a key without a value", "reeve.flag\x00", map[string]string{"reeve.flag": ""}},
		{"no output", "", map[string]string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := parseConfigNull([]byte(c.out)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestSectionHasKeys(t *testing.T) {
	t.Parallel()
	names := "core.bare\nbranch.feature/xy.remote\nBranch.Other.reeve-type\n"
	for _, c := range []struct {
		name, section string
		want          bool
	}{
		{"a key in the section", "core", true},
		{"case is ignored", "branch.other", true},
		{"a longer section name is another section", "branch.feature/x", false},
		{"no keys", "reeve", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := sectionHasKeys([]byte(names), c.section); got != c.want {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestParseScope(t *testing.T) {
	t.Parallel()
	for out, want := range map[string]string{"local\t/x\n": "local", "global\tv": "global", "": ""} {
		if got := parseScope([]byte(out)); got != want {
			t.Errorf("parseScope(%q) = %q, want %q", out, got, want)
		}
	}
}

func TestParseWorktrees(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, out string
		want      []Worktree
	}{
		{"main, detached and bare",
			"worktree /repo\nHEAD abc\nbranch refs/heads/main\n\nworktree /wt\nHEAD def\ndetached\n\nworktree /bare\nbare\n\n",
			[]Worktree{{"/repo", "abc", "main"}, {"/wt", "def", ""}, {"/bare", "", ""}}},
		{"a path with spaces", "worktree /a b/c\nHEAD abc\nbranch refs/heads/fix/x y\n",
			[]Worktree{{"/a b/c", "abc", "fix/x y"}}},
		{"lines before any worktree are ignored", "HEAD abc\nbranch refs/heads/x\n", nil},
		{"no output", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := parseWorktrees([]byte(c.out)); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestNonEmptyLines(t *testing.T) {
	t.Parallel()
	if got := nonEmptyLines([]byte("commit: a\n\nmerge main: Fast-forward\n")); !slices.Equal(got, []string{"commit: a", "merge main: Fast-forward"}) {
		t.Errorf("got %q", got)
	}
	if got := nonEmptyLines(nil); got != nil {
		t.Errorf("no output: %q", got)
	}
}

func TestFirstField(t *testing.T) {
	t.Parallel()
	for out, want := range map[string]string{"abc\trefs/heads/x\n": "abc", "": "", "\n": ""} {
		if got := firstField([]byte(out)); got != want {
			t.Errorf("firstField(%q) = %q", out, got)
		}
	}
}

func TestPushArgs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, lease string
		want        []string
	}{
		{"no lease", "", []string{"push", "--quiet", "-u", "origin", "refs/heads/fix/x:refs/heads/fix/x"}},
		{"a lease", "abc", []string{"push", "--quiet", "--force-with-lease=refs/heads/fix/x:abc", "-u", "origin", "refs/heads/fix/x:refs/heads/fix/x"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := pushArgs("origin", "fix/x", c.lease); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestCleanEnv(t *testing.T) {
	t.Parallel()
	in := []string{"PATH=/bin", "GIT_DIR=/x", "GIT_WORK_TREE=/y", "GIT_AUTHOR_NAME=t", "GIT_PREFIX=z", "GIT_INDEX_FILE=i",
		"GIT_REPLACE_REF_BASE=refs/heads/", "GIT_NO_REPLACE_OBJECTS=0"}
	got := cleanEnv(in)
	if !slices.Equal(got, []string{"PATH=/bin", "GIT_AUTHOR_NAME=t", "LC_MESSAGES=C", "GIT_NO_REPLACE_OBJECTS=1"}) {
		t.Errorf("got %q", got)
	}
	if in[1] != "GIT_DIR=/x" {
		t.Errorf("the input changed: %q", in)
	}
}

func TestEnglishMessages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"no locale", []string{"PATH=/bin"}, []string{"PATH=/bin", "LC_MESSAGES=C"}},
		{"LANG", []string{"LANG=de_DE.UTF-8"}, []string{"LANG=de_DE.UTF-8", "LC_MESSAGES=C"}},
		{"LC_MESSAGES and LANGUAGE", []string{"LANG=de_DE.UTF-8", "LC_MESSAGES=de_DE.UTF-8", "LANGUAGE=de"},
			[]string{"LANG=de_DE.UTF-8", "LC_MESSAGES=C"}},
		{"LC_ALL moves to LANG", []string{"LANG=en_US.UTF-8", "LC_CTYPE=C", "LC_ALL=de_DE.UTF-8", "PATH=/bin"},
			[]string{"PATH=/bin", "LANG=de_DE.UTF-8", "LC_MESSAGES=C"}},
		{"an empty LC_ALL", []string{"LC_ALL=", "LC_CTYPE=de_DE.UTF-8"}, []string{"LC_CTYPE=de_DE.UTF-8", "LC_MESSAGES=C"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := englishMessages(tt.in); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBranchRef(t *testing.T) {
	t.Parallel()
	if got := BranchRef("fix/x"); got != "refs/heads/fix/x" {
		t.Errorf("got %q", got)
	}
}

func TestRelTo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ base, p, want string }{
		{"/a/b", "../c", "/a/c"},
		{"/a", "/abs/./x", "/abs/x"},
		{"/a/b", "c/", "/a/b/c"},
	} {
		if got := relTo(c.base, c.p); got != c.want {
			t.Errorf("relTo(%q, %q) = %q, want %q", c.base, c.p, got, c.want)
		}
	}
}
