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

// sideOf has files with a text, and entries, by id, without one.
func sideOf(files, entries map[string]string) side {
	return side{reader(files), func(f string) string {
		if text, ok := files[f]; ok {
			return "blob " + text
		}
		return entries[f]
	}}
}

func TestProtectedPaths(t *testing.T) {
	t.Parallel()
	c := &config.Config{Protected: []string{"DECISIONS.md", "docs/adr"}}
	got := protectedPaths([]gitx.FileStatus{{Status: 'M', Path: "main.go"}, {Status: 'D', Path: "DECISIONS.md"}, {Status: 'A', Path: "docs/adr/2.md"}}, c.IsProtected)
	if !slices.Equal(got, []string{"DECISIONS.md", "docs/adr/2.md"}) {
		t.Errorf("got %q", got)
	}
}

func TestProtectedFileAsk(t *testing.T) {
	t.Parallel()
	type m = map[string]string
	for _, tc := range []struct {
		name, file         string
		main, head         m
		mainEntry, headEnt m
		want               string
		text               bool // it can be shown, and so signed
	}{
		{name: "a new mode alone asks nothing", file: "D.md", main: m{"D.md": "a"}, head: m{"D.md": "a"}},
		{name: "an edit", file: "D.md", main: m{"D.md": "a"}, head: m{"D.md": "b"}, want: "D.md changed", text: true},
		{name: "a deletion", file: "D.md", main: m{"D.md": "a"}, want: "D.md deleted", text: true},
		{name: "a new file", file: "D.md", head: m{"D.md": "a"}, want: "D.md added", text: true},
		{name: "a new submodule", file: "adr", headEnt: m{"adr": "1"}, want: "adr added"},
		{name: "a submodule's new commit", file: "adr", mainEntry: m{"adr": "1"}, headEnt: m{"adr": "2"}, want: "adr changed"},
		{name: "a submodule for a file", file: "adr", main: m{"adr": "a"}, headEnt: m{"adr": "2"}, want: "adr changed"},
		{name: "a line break in the name", file: "a\nb.md", headEnt: m{"a\nb.md": "1"}, want: `a\x0ab.md added`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, ok := protectedFileAsk(tc.file, sideOf(tc.main, tc.mainEntry), sideOf(tc.head, tc.headEnt), "main protects it")
			if ok != (tc.want != "") {
				t.Fatalf("asks: %v %+v", ok, a)
			}
			if !ok {
				return
			}
			if a.Detail != tc.want+" on this branch, and main protects it" {
				t.Errorf("detail %q", a.Detail)
			}
			if !a.Terminal || a.Signable != tc.text || (a.Run != nil) != tc.text || (a.Unsignable == "") != tc.text {
				t.Errorf("who may approve it: %+v", a)
			}
		})
	}
}

// An approval of one submodule commit must not hold for another.
func TestEntryAskHoldsForItsID(t *testing.T) {
	t.Parallel()
	one, _ := entryAsk("adr", "", "1", "main protects it")
	two, _ := entryAsk("adr", "", "2", "main protects it")
	if one.Key == two.Key {
		t.Errorf("one key for two commits: %q", one.Key)
	}
}

// A file main both runs and protects asks once, for its whole text.
func TestWithProtected(t *testing.T) {
	t.Parallel()
	files := func(v string) map[string]string {
		return map[string]string{"package.json": `{"version": "` + v + `", "scripts": {"test": "` + v + `"}}`, "Makefile": v}
	}
	main, head := sideOf(files("1"), nil), sideOf(files("2"), nil)
	run := lineAsks([]check{{"", "make test", "test"}}, main.read, head.read)
	var got []string
	for _, a := range withProtected(run, []string{"package.json"}, main, head) {
		got = append(got, a.Detail)
		if a.File == "package.json" && a.Run.Branch != files("2")["package.json"] {
			t.Errorf("not the whole file: %q", a.Run.Branch)
		}
	}
	want := []string{"Makefile changed on this branch, and main's test run it",
		"package.json changed on this branch, and main protects it and its checks run it"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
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

	// Taking the edit back: what was reviewed against it is reviewed again.
	commit("DECISIONS.md", "- one user, so SQLite\n")
	done(ExitOK)
	if b, _ := os.ReadFile(brief); !strings.Contains(string(b), "## Diff against main") || !strings.Contains(string(b), "+work") {
		t.Errorf("the edit taken back, brief:\n%s", b)
	}

	commit("DECISIONS.md", strings.Repeat("x", maxRunPart+1)+"\n")
	done(ExitNeedsYou)
	if out := approve("n\n"); !strings.Contains(out, "is over 64 KiB, so it isn't shown here; see: git diff main ") {
		t.Errorf("a large file, no way to see it:\n%s", out)
	}
}

// Boundary: git's ids for what cat-file can't give as a text.
func TestProtectedEntriesInGit(t *testing.T) {
	testenv.Integration(t)
	dir := session(t, config.VersionLine()+"protected: [docs/adr]\n")
	sha := strings.TrimSpace(testenv.Git(t, dir, "rev-parse", "HEAD"))
	blob := strings.TrimSpace(testenv.Git(t, dir, "rev-parse", "HEAD:work.txt"))
	testenv.Git(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+sha+",docs/adr/sub")
	testenv.Git(t, dir, "update-index", "--add", "--cacheinfo", "100644,"+blob+",docs/adr/a\nb.md")
	testenv.Git(t, dir, "commit", "-q", "-m", "entries")
	main, head := refSide(dir, "main"), refSide(dir, "HEAD")
	for _, f := range []string{"docs/adr/sub", "docs/adr/a\nb.md"} {
		if a, ok := protectedFileAsk(f, main, head, "main protects it"); !ok || a.Unsignable == "" {
			t.Errorf("%q: %v %+v", f, ok, a)
		}
	}
}
