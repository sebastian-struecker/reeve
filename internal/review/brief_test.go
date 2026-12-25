package review

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/state"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestBriefHasTheParts(t *testing.T) {
	t.Parallel()
	b := Brief{
		Branch: "feature/x", Slug: "x", Type: "feature", Lens: "general",
		Commits: "add x\n\nbecause y", Diff: "diff --git a/a.go b/a.go\n+x\n",
	}
	text := b.Text()
	for _, want := range []string{
		`branch feature/x (task "x", type feature)`, "## Commit messages\n\nadd x\n\nbecause y\n\n", "## Diff against main\n\ndiff --git a/a.go b/a.go\n+x\n\n" + outputRules + "\n",
		"timing hacks", "deprecated", "justified only by a comment", "can't edit",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("brief lacks %q:\n%s", want, text)
		}
	}
	for _, absent := range []string{"Earlier findings", "reviewed before", `"again"`} {
		if strings.Contains(text, absent) {
			t.Errorf("a first review has %q", absent)
		}
	}
}

// Each type adds its checks to the general lens; the breaker gets only a
// fix's starting point.
func TestLensText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		lens, typ string
		has       []string
		lacks     []string
	}{
		{"general", "feature", []string{"untested-behaviour", "out-of-scope-change"}, []string{"missing-regression-test", "behaviour-change"}},
		{"general", "fix", []string{"missing-regression-test", "symptom-fix"}, []string{"untested-behaviour", breakerFix}},
		{"general", "chore", []string{"behaviour-change", "weak-test"}, []string{"untested-behaviour"}},
		{"general", "", []string{generalLens}, []string{"This is a"}},
		{"general", "spike", []string{generalLens}, []string{"This is a"}},
		{"breaker", "fix", []string{breakerLens, breakerFix}, []string{"missing-regression-test"}},
		{"breaker", "feature", []string{breakerLens}, []string{breakerFix, "untested-behaviour"}},
	} {
		got := Brief{Lens: tc.lens, Type: tc.typ}.lensText()
		for _, h := range tc.has {
			if !strings.Contains(got, h) {
				t.Errorf("%s %s: lacks %q", tc.lens, tc.typ, h)
			}
		}
		for _, l := range tc.lacks {
			if strings.Contains(got, l) {
				t.Errorf("%s %s: has %q", tc.lens, tc.typ, l)
			}
		}
	}
}

func TestBriefLens(t *testing.T) {
	t.Parallel()
	for lens, want := range map[string]string{"": generalLens, "general": generalLens, "breaker": breakerLens} {
		if text := (Brief{Lens: lens}).Text(); !strings.Contains(text, want) {
			t.Errorf("lens %q lacks its text", lens)
		}
	}
}

func TestBriefSkipsBlankCommits(t *testing.T) {
	t.Parallel()
	if text := (Brief{Commits: " \n"}).Text(); strings.Contains(text, "## Commit messages") {
		t.Error("blank commits still get a section")
	}
}

func TestBriefDiffGetsANewline(t *testing.T) {
	t.Parallel()
	if text := (Brief{Diff: "+x"}).Text(); !strings.Contains(text, "+x\n\n"+outputRules) {
		t.Errorf("diff not ended:\n%s", text)
	}
}

func TestBriefForADeltaListsEarlierFindingsAndAnswers(t *testing.T) {
	t.Parallel()
	b := Brief{
		Branch: "feature/x", Slug: "x", Type: "feature", Lens: "general", Delta: true, Diff: "+y\n",
		Earlier: []Answered{
			{Finding: Finding{ID: "aaaa1111", File: "a.go", Line: 3, Title: "err ignored"}, Answer: "fixed"},
			{Finding: Finding{ID: "bbbb2222", File: "b.go", Title: "slow"}, Answer: "it runs once"},
			{Finding: Finding{ID: "cccc3333", File: "c.go", Line: 1, Title: "open"}},
		},
	}
	text := b.Text()
	for _, want := range []string{
		"The diff below holds only what changed since the last review.",
		"## Earlier findings and the builder's answers\n\n- aaaa1111 a.go:3 err ignored: fixed\n- bbbb2222 b.go slow: not fixing: it runs once\n- cccc3333 c.go:1 open: not answered yet\n\nDon't repeat these.",
		`add "again": "<its id>" to that finding`,
		"## Diff since the last review\n\n+y\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("delta brief lacks %q:\n%s", want, text)
		}
	}
}

func TestAnswerText(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"": "not answered yet", "fixed": "fixed", "too slow": "not fixing: too slow"} {
		if got := (Answered{Answer: in}).answerText(); got != want {
			t.Errorf("Answered{Answer: %q}.answerText() = %q, want %q", in, got, want)
		}
	}
	agreed := Answered{Answer: "it scales", Agreed: true}
	if got := agreed.answerText(); got != "not fixing: it scales (the human agreed, so this one is settled)" {
		t.Errorf("agreed: %q", got)
	}
}

func TestBriefGolden(t *testing.T) {
	t.Parallel()
	b := Brief{
		Branch: "feature/cov", Slug: "cov", Type: "feature", Lens: "general",
		Commits: "Show disabled connectors\n\nUsers asked where they went, so they show greyed out.\n",
		Diff:    "diff --git a/src/cov.go b/src/cov.go\n-skip()\n+grey()\n",
	}
	got := b.Text()
	golden := filepath.Join("testdata", "brief.golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("brief differs from %s (rerun with -update to accept):\n%s", golden, got)
	}
}

// Every task type reeve start accepts has an ask.
func TestEveryTaskTypeHasAnAsk(t *testing.T) {
	t.Parallel()
	for _, typ := range state.TaskTypes {
		if typeAsks[typ] == "" {
			t.Errorf("type %s has no ask", typ)
		}
	}
}

// A kind the brief's texts name in parentheses is one the reviewers may give.
func TestBriefNamesListedKinds(t *testing.T) {
	t.Parallel()
	texts := []string{generalLens, breakerLens, breakerFix, Brief{Lens: "general", Dependencies: []string{"go.mod"}}.Text()}
	for _, ask := range typeAsks {
		texts = append(texts, ask)
	}
	named := regexp.MustCompile(`\(([a-z]+(?:-[a-z]+)+)\)`)
	for _, text := range texts {
		for _, m := range named.FindAllStringSubmatch(text, -1) {
			if kindOf(m[1]) != m[1] {
				t.Errorf("the brief names %q, which isn't a listed kind", m[1])
			}
		}
	}
}

// The general lens asks about new dependencies; the breaker proves bugs only.
func TestBriefAsksAboutDependencies(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		b    Brief
		want bool
	}{
		"dependency files, general lens": {Brief{Lens: "general", Dependencies: []string{"go.mod", "web/package.json"}}, true},
		"dependency files, breaker":      {Brief{Lens: "breaker", Dependencies: []string{"go.mod"}}, false},
		"none":                           {Brief{Lens: "general"}, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text := tc.b.Text()
			if got := strings.Contains(text, "## Dependency files"); got != tc.want {
				t.Errorf("asks %v, want %v:\n%s", got, tc.want, text)
			}
			if tc.want && !strings.Contains(text, "edits go.mod, web/package.json.") {
				t.Errorf("brief doesn't name the files:\n%s", text)
			}
		})
	}
}

// Only the general lens weighs a change against what the human decided; the
// breaker reports what it can prove with a test.
func TestDecisions(t *testing.T) {
	t.Parallel()
	b := Brief{Lens: "general", Decisions: []string{"DECISIONS.md", "docs/adr"}}
	if s := b.Text(); !strings.Contains(s, "## Decisions\n\n") || !strings.Contains(s, "`DECISIONS.md`, `docs/adr`") {
		t.Errorf("general:\n%s", s)
	}
	b.Lens = "breaker"
	if strings.Contains(b.Text(), "Decisions") {
		t.Error("the breaker gets them")
	}
	if strings.Contains(Brief{}.Text(), "Decisions") {
		t.Error("no decisions, still a section")
	}
}
