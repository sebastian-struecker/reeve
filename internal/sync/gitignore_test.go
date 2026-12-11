package sync

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/providertest"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

var settingsLine = []string{".claude/settings.local.json"}

func gitignoreNotes(root string, lines []string) ([]string, error) {
	p, err := planGitignore(root, lines)
	return p.notes, err
}

// ensureBlock uses the explicit settingsLine, not the live GitignoreLines,
// so these tests keep their own expectations.
func ensureBlock(root string) (Block, error) {
	p, err := planGitignore(root, settingsLine)
	if err != nil {
		return Block{}, err
	}
	return p.write(root)
}

func TestGitignoreLines(t *testing.T) {
	t.Parallel()
	if got := GitignoreLines([]string{"claude", providertest.ID}); !slices.Equal(got, append(settingsLine, providertest.SettingsFile)) {
		t.Fatalf("GitignoreLines(claude, fake) = %q", got)
	}
	if got := GitignoreLines([]string{"claude"}); !slices.Equal(got, settingsLine) {
		t.Fatalf("GitignoreLines(claude) = %q, want %q", got, settingsLine)
	}
	if got := GitignoreLines(nil); len(got) != 0 {
		t.Fatalf("GitignoreLines(none) = %q, want none", got)
	}
}

const wantBlock = "# >>> reeve: managed by `reeve init`, removed by `reeve remove` >>>\n" +
	".claude/settings.local.json\n" +
	"# <<< reeve <<<\n"

// Boundary: the .gitignore file: created, kept, deleted once empty.
func TestBlockInNewGitignore(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	b, err := ensureBlock(repo)
	created := b.Created
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != wantBlock {
		t.Fatalf("got %q", got)
	}
	b, err = ensureBlock(repo)
	created = b.Created
	if err != nil || created {
		t.Fatalf("second: created=%v err=%v", created, err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != wantBlock {
		t.Fatalf("second: got %q", got)
	}
	if err := RemoveGitignoreBlock(repo, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf(".gitignore still there: %v", err)
	}
}

// Boundary: git's ignore rules.
func TestNoBlockWhenAlreadyIgnored(t *testing.T) {
	testenv.Integration(t)
	for name, orig := range map[string]string{
		"dir":      ".claude/\n",
		"glob":     "*.local.json\n",
		"explicit": "/.claude/settings.local.json",
	} {
		t.Run(name, func(t *testing.T) {
			repo := testenv.Repo(t, nil)
			path := filepath.Join(repo, ".gitignore")
			testenv.Write(t, path, orig)
			if _, err := ensureBlock(repo); err != nil {
				t.Fatal(err)
			}
			if got := readFile(t, path); got != orig {
				t.Fatalf("changed: %q", got)
			}
		})
	}
}

// Boundary: git's ignore rules; only the repo's own .gitignore files count.
func TestBlockWrittenWhenOnlyInfoExcludeIgnores(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	testenv.Write(t, filepath.Join(repo, ".git", "info", "exclude"), ".claude/\n")
	b, err := ensureBlock(repo)
	created := b.Created
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != wantBlock {
		t.Fatalf("got %q", got)
	}
}

// Boundary: git's ignore rules and its global config.
func TestBlockWrittenWhenOnlyGlobalExcludesFileIgnores(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	home := t.TempDir()
	excludes := filepath.Join(home, ".gitignore") // a common name for the global file
	testenv.Write(t, excludes, ".claude/settings.local.json\n")
	cfg := filepath.Join(home, "gitconfig")
	testenv.Write(t, cfg, "[core]\n\texcludesFile = "+excludes+"\n")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	if ignored, _, err := gitx.CheckIgnore(repo, ".claude/settings.local.json"); err != nil || !ignored {
		t.Fatalf("setup: the global excludes file doesn't apply (%v)", err)
	}
	if _, err := ensureBlock(repo); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != wantBlock {
		t.Fatalf("got %q", got)
	}
}

// Boundary: git's ignore rules. A parent dir excluded outside the repo
// must not hide the repo's verdict.
func TestParentExcludedElsewhereDoesNotHideRepoNegation(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	testenv.Write(t, filepath.Join(repo, ".git", "info", "exclude"), ".claude/\n")
	orig := "!.claude/settings.local.json\n"
	testenv.Write(t, filepath.Join(repo, ".gitignore"), orig)
	notes, err := gitignoreNotes(repo, settingsLine)
	if err != nil || len(notes) != 1 {
		t.Fatalf("notes = %q, err %v", notes, err)
	}
	if _, err := ensureBlock(repo); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != orig {
		t.Fatalf("the user's negation was overridden: %q", got)
	}
}

// Boundary: git's ignore rules and its global config.
func TestParentExcludedElsewhereDoesNotHideRepoIgnore(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	home := t.TempDir()
	excludes := filepath.Join(home, "ignore")
	testenv.Write(t, excludes, ".claude/\n")
	cfg := filepath.Join(home, "gitconfig")
	testenv.Write(t, cfg, "[core]\n\texcludesFile = "+excludes+"\n")
	t.Setenv("GIT_CONFIG_GLOBAL", cfg)
	testenv.Write(t, filepath.Join(repo, ".git", "info", "exclude"), ".claude/\n")
	orig := ".claude/settings.local.json\n"
	testenv.Write(t, filepath.Join(repo, ".gitignore"), orig)
	if _, err := ensureBlock(repo); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != orig {
		t.Fatalf("duplicate line added: %q", got)
	}
}

// Boundary: git's ignore rules.
func TestNestedRepoGitignoreCounts(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	testenv.Write(t, filepath.Join(repo, ".claude", ".gitignore"), "settings.local.json\n")
	if _, err := ensureBlock(repo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".gitignore")); !os.IsNotExist(err) {
		t.Fatalf(".gitignore created: %v", err)
	}
}

// Boundary: git's ignore rules.
func TestNegationOutsideRepoIsNotTheUsers(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	testenv.Write(t, filepath.Join(repo, ".git", "info", "exclude"), "!.claude/settings.local.json\n")
	if notes, err := gitignoreNotes(repo, settingsLine); err != nil || len(notes) != 0 {
		t.Fatalf("notes = %q, err %v", notes, err)
	}
	if _, err := ensureBlock(repo); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(repo, ".gitignore")); got != wantBlock {
		t.Fatalf("got %q", got)
	}
}

// Boundary: git's ignore rules.
func TestNegatedPatternIsRespected(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	path := filepath.Join(repo, ".gitignore")
	orig := ".claude/*\n!.claude/settings.local.json\n"
	testenv.Write(t, path, orig)
	notes, err := gitignoreNotes(repo, settingsLine)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ensureBlock(repo); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != orig {
		t.Fatalf("the user's !pattern was overridden: %q", got)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "!.claude/settings.local.json") {
		t.Fatalf("notes = %q", notes)
	}
}

// Boundary: the .gitignore file.
func TestRemoveWithoutBlockIsNoop(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	if err := RemoveGitignoreBlock(repo, true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(repo, ".gitignore")
	testenv.Write(t, path, "x")
	if err := RemoveGitignoreBlock(repo, true); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != "x" {
		t.Fatalf("got %q", got)
	}
}

// Boundary: the .gitignore file.
func TestHasGitignoreBlock(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	if ok, _ := HasGitignoreBlock(repo); ok {
		t.Fatal("block reported in a repo without .gitignore")
	}
	if _, err := ensureBlock(repo); err != nil {
		t.Fatal(err)
	}
	if ok, err := HasGitignoreBlock(repo); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

// The block goes after the file's own lines and comes out leaving them byte
// for byte; adding it again changes nothing.
func TestBlockRoundTripPreservesBytes(t *testing.T) {
	t.Parallel()
	for name, orig := range map[string]string{
		"trailing newline":    "node_modules/\n*.log\n",
		"no trailing newline": "node_modules/\n*.log",
		"blank lines":         "a\n\n\nb\n\n",
		"crlf":                "a\r\nb\r\n",
		"empty file":          "",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p, err := splitGitignore(orig)
			if err != nil || p.found {
				t.Fatalf("split: found %v, %v", p.found, err)
			}
			with := p.render(settingsLine)
			if !strings.HasPrefix(with, orig) || !strings.HasSuffix(with, wantBlock) {
				t.Fatalf("with the block: %q", with)
			}
			again, err := splitGitignore(with)
			if err != nil || !again.found {
				t.Fatalf("split again: found %v, %v", again.found, err)
			}
			if got := again.render(settingsLine); got != with {
				t.Fatalf("not idempotent: %q", got)
			}
			if got := again.render(nil); got != orig {
				t.Fatalf("after removal %q, want %q", got, orig)
			}
		})
	}
}

func TestRemovalKeepsLinesAddedAfterBlock(t *testing.T) {
	t.Parallel()
	p, err := splitGitignore("a\n" + wantBlock + "later\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.render(nil); got != "a\nlater\n" {
		t.Fatalf("got %q", got)
	}
}

func TestSplitGitignoreMarkerLines(t *testing.T) {
	t.Parallel()
	p, err := splitGitignore("a\n" + wantBlock)
	if err != nil || p.startLine != 2 || p.endLine != 4 || !slices.Equal(p.lines, settingsLine) {
		t.Fatalf("%+v, %v", p, err)
	}
	if _, err := splitGitignore("# >>> reeve: managed by `reeve init`, removed by `reeve remove` >>>\nx\n"); err == nil || !strings.Contains(err.Error(), "(line 1) has no end marker") {
		t.Fatalf("no end marker: %v", err)
	}
}

func TestDecideGitignore(t *testing.T) {
	t.Parallel()
	line := settingsLine[0]
	inBlock := &gitx.IgnoreMatch{Source: ".gitignore", Line: 2, Pattern: line}
	users := &gitx.IgnoreMatch{Source: ".gitignore", Line: 1, Pattern: ".claude/"}
	negation := &gitx.IgnoreMatch{Source: ".gitignore", Line: 2, Pattern: "!" + line}
	for _, tc := range []struct {
		name    string
		content string
		fact    ignoreFact
		need    bool
		notes   int
	}{
		{"not ignored: in the block", "", ignoreFact{line, false, nil}, true, 0},
		{"the repo ignores it: no block", ".claude/\n", ignoreFact{line, true, users}, false, 0},
		{"only the block ignores it: kept", wantBlock, ignoreFact{line, true, inBlock}, true, 0},
		{"the user un-ignores it: respected, with a note", ".claude/*\n!" + line + "\n", ignoreFact{line, false, negation}, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, err := splitGitignore(tc.content)
			if err != nil {
				t.Fatal(err)
			}
			plan := decideGitignore(tc.content, tc.content != "", p, []ignoreFact{tc.fact})
			if got := len(plan.need) == 1; got != tc.need || len(plan.notes) != tc.notes {
				t.Fatalf("need %q, notes %q", plan.need, plan.notes)
			}
			if tc.need != strings.Contains(plan.want, wantBlock) {
				t.Fatalf("want %q", plan.want)
			}
		})
	}
}

// A block as reeve writes it is in step without a final newline or with
// CRLF line endings: no edit by hand could clear it otherwise.
func TestBlockInStepWithOtherLineEndings(t *testing.T) {
	t.Parallel()
	inBlock := &gitx.IgnoreMatch{Source: ".gitignore", Line: 2, Pattern: settingsLine[0]}
	for name, content := range map[string]string{
		"no final newline": strings.TrimSuffix(wantBlock, "\n"),
		"CRLF":             strings.ReplaceAll(wantBlock, "\n", "\r\n"),
	} {
		p, err := splitGitignore(content)
		if err != nil {
			t.Fatal(err)
		}
		if plan := decideGitignore(content, true, p, []ignoreFact{{settingsLine[0], true, inBlock}}); plan.stale() {
			t.Errorf("%s: stale, want %q", name, plan.want)
		}
	}
}

// Without a provider no line is needed, so a block left from one is out of
// date and no file is none.
func TestDecideGitignoreWithoutLines(t *testing.T) {
	t.Parallel()
	p, _ := splitGitignore(wantBlock)
	if plan := decideGitignore(wantBlock, true, p, nil); !plan.stale() || plan.want != "" || !plan.hasBlock {
		t.Fatalf("a block left: %+v", plan)
	}
	if plan := decideGitignore("", false, gitignoreParts{}, nil); plan.stale() {
		t.Fatalf("no file: %+v", plan)
	}
}
