package done

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestProtectedAsks(t *testing.T) {
	t.Parallel()
	c := &config.Config{Protected: []string{"DECISIONS.md", "docs/adr"}}
	main := reader(map[string]string{"DECISIONS.md": "a\n", "docs/adr/1.md": "one\n", "main.go": "x\n"})
	for _, tc := range []struct {
		name  string
		files []gitx.FileStatus
		head  map[string]string
		want  []string
	}{
		{"another file asks nothing", []gitx.FileStatus{{Status: 'M', Path: "main.go"}}, map[string]string{"main.go": "y\n"}, nil},
		{"a new mode alone asks nothing", []gitx.FileStatus{{Status: 'M', Path: "DECISIONS.md"}}, map[string]string{"DECISIONS.md": "a\n"}, nil},
		{"an edit asks", []gitx.FileStatus{{Status: 'M', Path: "DECISIONS.md"}}, map[string]string{"DECISIONS.md": "b\n"},
			[]string{"DECISIONS.md changed on this branch, and main protects it"}},
		{"a rename away asks", []gitx.FileStatus{{Status: 'D', Path: "DECISIONS.md"}, {Status: 'A', Path: "OLD.md"}}, map[string]string{"OLD.md": "a\n"},
			[]string{"DECISIONS.md deleted on this branch, and main protects it"}},
		{"a new file in a protected folder asks", []gitx.FileStatus{{Status: 'A', Path: "docs/adr/2.md"}}, map[string]string{"docs/adr/2.md": "two\n"},
			[]string{"docs/adr/2.md added on this branch, and main protects it"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, a := range protectedAsks(tc.files, c.IsProtected, main, reader(tc.head)) {
				got = append(got, a.Detail)
				if !a.Terminal || !a.Signable || a.Run == nil {
					t.Errorf("%s: only the terminal or a signature approves a text: %+v", a.Detail, a)
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestProtectedAsk(t *testing.T) {
	t.Parallel()
	main := []string{"DECISIONS.md", "docs/adr"}
	if a, ok := protectedAsk(main, []string{"docs/adr", "RULES.md", "DECISIONS.md"}); ok {
		t.Errorf("an added entry, another order: %+v", a)
	}
	a, ok := protectedAsk(main, []string{"docs/adr"})
	if !ok || !strings.HasPrefix(a.Detail, "protected: `DECISIONS.md` dropped on this branch") {
		t.Errorf("a dropped entry: %v %+v", ok, a)
	}
}

// Boundary: reeve done and reeve approve on a real repo, main's copy of a
// protected file against the branch's.
func TestProtectedFile(t *testing.T) {
	testenv.Integration(t)
	brief := filepath.Join(t.TempDir(), "brief")
	dir := session(t, config.VersionLine()+`providers: [claude]
protected: [DECISIONS.md]
commands: {test: "true", lint: "true"}
reviewers:
  - {id: a, run: 'cat > "`+brief+`"; echo "[]"'}
`)
	commit := func(file, content string) {
		t.Helper()
		testenv.Write(t, filepath.Join(dir, file), content)
		testenv.Git(t, dir, "add", ".")
		testenv.Git(t, dir, "commit", "-q", "-m", "edit "+file)
	}
	done := func(want int) string {
		t.Helper()
		os.Remove(brief)
		code, out, errs := runDone(t, dir)
		if code != want {
			t.Fatalf("exit %d, want %d\n%s\n%s", code, want, out, errs)
		}
		return out
	}
	approve := func(answer string) string {
		t.Helper()
		var out bytes.Buffer
		if _, err := Approve(ApproveOptions{Dir: dir, TTY: true, Stdin: strings.NewReader(answer), Stdout: &out, Now: newFakeClock().now}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	done(ExitOK) // the branch leaves it alone
	if b, _ := os.ReadFile(brief); !strings.Contains(string(b), "## Protected files") {
		t.Errorf("the brief doesn't name them:\n%s", b)
	}

	// main moves: only a new decision has the whole branch reviewed again.
	onMain := func(file, content string) {
		t.Helper()
		testenv.Git(t, dir, "checkout", "-q", "main")
		commit(file, content)
		testenv.Git(t, dir, "checkout", "-q", "feature/x")
	}
	onMain("other.txt", "x\n")
	done(ExitOK)
	if _, err := os.Stat(brief); err == nil {
		t.Error("main moved elsewhere: reviewed again")
	}
	onMain("DECISIONS.md", "- one user, so SQLite\n")
	done(ExitOK)
	if b, _ := os.ReadFile(brief); !strings.Contains(string(b), "## Diff against main") || !strings.Contains(string(b), "+work") {
		t.Errorf("a new decision on main, brief:\n%s", b)
	}

	// The branch edits it: only the human's yes to this text goes on.
	commit("DECISIONS.md", "- two users, so Postgres\n")
	if out := done(ExitNeedsYou); !strings.Contains(out, "the change to DECISIONS.md") {
		t.Errorf("the edit isn't named:\n%s", out)
	}
	if out := approve("n\n"); !strings.Contains(out, "\n-- one user, so SQLite\n+- two users, so Postgres\n") {
		t.Errorf("reeve approve doesn't show the text:\n%s", out)
	}
	done(ExitNeedsYou)

	// main moved after that reeve done: the diff would show another text
	// than the yes holds for.
	was := testenv.Git(t, dir, "rev-parse", "main")
	testenv.Git(t, dir, "update-ref", "refs/heads/main", "feature/x")
	var out bytes.Buffer
	if _, err := Approve(ApproveOptions{Dir: dir, TTY: true, Stdin: strings.NewReader("y\n"), Stdout: &out, Now: newFakeClock().now}); err == nil || !strings.Contains(err.Error(), "run reeve done there again") {
		t.Errorf("main moved: %v\n%s", err, out.String())
	}
	testenv.Git(t, dir, "update-ref", "refs/heads/main", strings.TrimSpace(was))

	approve("y\n")
	done(ExitOK)
	commit("DECISIONS.md", "- two users, so MySQL\n")
	done(ExitNeedsYou) // the yes was for the other text

	commit("DECISIONS.md", strings.Repeat("x", maxRunPart+1)+"\n")
	done(ExitNeedsYou)
	if out := approve("n\n"); !strings.Contains(out, "is over 64 KiB, so it isn't shown here; see: git diff main ") {
		t.Errorf("a large file, no way to see it:\n%s", out)
	}
}
