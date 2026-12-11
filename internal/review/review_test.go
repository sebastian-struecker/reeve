package review

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestParseReadsAJSONArray(t *testing.T) {
	t.Parallel()
	out := `[{"severity":"High","kind":"Missing Error Check","file":"a.go","line":12,"title":"err ignored","detail":"check it"},
	{"severity":"low","kind":"naming","file":"b.go","line":"7","title":"bad name","detail":""}]`
	got := Parse("opus", out)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	want := Finding{ID: NewID("opus", "a.go", "err ignored"), Reviewer: "opus", Severity: "high", Kind: "error-handling", File: "a.go", Line: 12, Title: "err ignored", Detail: "check it"}
	if got[0] != want || len(got[0].ID) != 8 {
		t.Fatalf("first %+v", got[0])
	}
	if got[1].Line != 7 {
		t.Fatalf("a line given as a string: %+v", got[1])
	}
}

func TestParseFindsTheArray(t *testing.T) {
	t.Parallel()
	for name, out := range map[string]string{
		"code fence":      "```json\n[{\"title\":\"x\",\"file\":\"a.go\"}]\n```",
		"prose around":    "Here are my findings:\n[{\"title\":\"x\",\"file\":\"a.go\"}]\nThat's all.",
		"whitespace only": " [{\"title\":\"x\",\"file\":\"a.go\"}] \n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := Parse("opus", out)
			if len(got) != 1 || got[0].Title != "x" || got[0].File != "a.go" {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestParseEmptyArrayIsNoFindings(t *testing.T) {
	t.Parallel()
	if got := Parse("opus", " [] \n"); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestParseGarbageBecomesOneFinding(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ out, detail string }{
		"prose":     {"I could not review this, sorry.", "I could not review this, sorry."},
		"no output": {"  \n", "(no output)"},
		"bad json":  {"[not json]", "[not json]"},
		"long cut":  {strings.Repeat("x", maxRaw+10), strings.Repeat("x", maxRaw) + "…"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := Parse("opus", tc.out)
			if len(got) != 1 {
				t.Fatalf("got %+v", got)
			}
			f := got[0]
			if f.Kind != UnreadableKind || f.Reviewer != "opus" || f.Severity != "medium" || f.Detail != tc.detail || !Unusable(f) {
				t.Errorf("got %+v", f)
			}
		})
	}
}

func TestFromRaw(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		raw  rawFinding
		want Finding
	}{
		"severity lowered and trimmed":           {rawFinding{Severity: " HIGH ", Title: "t"}, Finding{Severity: "high", Kind: OtherKind, Title: "t"}},
		"no severity is medium":                  {rawFinding{Title: "t"}, Finding{Severity: "medium", Kind: OtherKind, Title: "t"}},
		"no title takes the detail's first line": {rawFinding{Detail: "first\nsecond"}, Finding{Severity: "medium", Kind: OtherKind, Title: "first", Detail: "first\nsecond"}},
		"line as a number":                       {rawFinding{Title: "t", Line: float64(3)}, Finding{Severity: "medium", Kind: OtherKind, Title: "t", Line: 3}},
		"line as text":                           {rawFinding{Title: "t", Line: " 9 "}, Finding{Severity: "medium", Kind: OtherKind, Title: "t", Line: 9}},
		"line unreadable is none":                {rawFinding{Title: "t", Line: "nine"}, Finding{Severity: "medium", Kind: OtherKind, Title: "t"}},
		"file and title trimmed":                 {rawFinding{File: " a.go ", Title: " t "}, Finding{Severity: "medium", Kind: OtherKind, File: "a.go", Title: "t"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			want := tc.want
			want.Reviewer = "opus"
			want.ID = NewID("opus", want.File, want.Title)
			if got := fromRaw("opus", tc.raw); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestParseReadsAgain(t *testing.T) {
	t.Parallel()
	got := Parse("opus", `[{"title":"a","again":" aaaa1111 "},{"title":"b"}]`)
	if len(got) != 2 || got[0].Again != "aaaa1111" || got[1].Again != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestParseKeepsSameTitledFindingsApart(t *testing.T) {
	t.Parallel()
	got := Parse("opus", `[{"file":"a.go","line":1,"title":"err ignored"},{"file":"a.go","line":9,"title":"err ignored"},{"file":"a.go","line":12,"title":"err ignored"}]`)
	id := NewID("opus", "a.go", "err ignored")
	if len(got) != 3 || got[0].ID != id || got[1].ID != id+"-2" || got[2].ID != id+"-3" {
		t.Fatalf("got %+v", got)
	}
	if m := Merge(got); len(m) != 3 {
		t.Fatalf("merged %+v", m)
	}
}

func TestIDsAreStable(t *testing.T) {
	t.Parallel()
	a := NewID("opus", "a.go", "title")
	if a != NewID("opus", "a.go", "title") || a == NewID("breaker", "a.go", "title") || a == NewID("opus", "b.go", "title") || a == NewID("opus", "a.go", "other") {
		t.Fatal("ids not stable or not distinct")
	}
}

func TestMergeKeepsTheFirstOfEachID(t *testing.T) {
	t.Parallel()
	a := []Finding{{ID: "1", Severity: "low", Title: "first"}}
	b := []Finding{{ID: "1", Severity: "high", Title: "second"}, {ID: "2", Severity: "low", Title: "third"}}
	got := Merge(a, b)
	if len(got) != 2 || got[0].Title != "first" || got[1].ID != "2" {
		t.Fatalf("got %+v", got)
	}
}

func TestMergeRanks(t *testing.T) {
	t.Parallel()
	cases := map[string]struct{ first, second Finding }{
		"severity first":        {Finding{Severity: "high", Reviewer: "z"}, Finding{Severity: "medium", Reviewer: "a"}},
		"unknown severity last": {Finding{Severity: "low"}, Finding{Severity: "urgent"}},
		"then reviewer":         {Finding{Severity: "low", Reviewer: "codex", File: "z"}, Finding{Severity: "low", Reviewer: "opus", File: "a"}},
		"then file":             {Finding{File: "a.go", Line: 9}, Finding{File: "b.go", Line: 1}},
		"then line":             {Finding{File: "a.go", Line: 2, Title: "z"}, Finding{File: "a.go", Line: 10, Title: "a"}},
		"then title":            {Finding{File: "a.go", Title: "a"}, Finding{File: "a.go", Title: "b"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first, second := tc.first, tc.second
			first.ID, second.ID = "1", "2"
			fs := Merge([]Finding{second, first})
			if fs[0] != first {
				t.Errorf("got %+v", fs)
			}
		})
	}
}

func TestOutcome(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	cases := map[string]struct {
		x       exit
		stdout  string
		stderr  string
		kind    string
		wantErr string
	}{
		"exit 0 parses stdout":         {x: exit{}, stdout: `[{"title":"t","file":"f"}]`, kind: OtherKind},
		"timeout is a finding":         {x: exit{err: runx.ErrTimeout}, kind: TimeoutKind},
		"other error passes through":   {x: exit{err: boom}, wantErr: "boom"},
		"signal is interrupted":        {x: exit{signaled: true}, wantErr: "reviewer fake was interrupted"},
		"non-zero exit carries stderr": {x: exit{code: 4}, stderr: " boom \n", wantErr: "reviewer fake failed (exit 4): boom"},
		"long stderr keeps its end":    {x: exit{code: 1}, stderr: "head" + strings.Repeat("x", 2000), wantErr: "(exit 1): …" + strings.Repeat("x", 2000)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := outcome("fake", tc.x, time.Minute, tc.stdout, tc.stderr)
			if tc.wantErr != "" {
				if err == nil || !strings.HasSuffix(err.Error(), tc.wantErr) || got != nil {
					t.Fatalf("got %+v, err %v", got, err)
				}
				return
			}
			if err != nil || len(got) != 1 || got[0].Kind != tc.kind || got[0].Reviewer != "fake" {
				t.Fatalf("got %+v, err %v", got, err)
			}
		})
	}
}

func TestTimeoutFindingIsUnusable(t *testing.T) {
	t.Parallel()
	got, _ := outcome("slow", exit{err: runx.ErrTimeout}, 3*time.Second, "", "")
	f := got[0]
	if f.Title != "reviewer timed out after 3s" || f.ID != NewID("slow", "", f.Title) || !Unusable(f) {
		t.Fatalf("got %+v", f)
	}
}

func TestSlug(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"Missing Error Check": "missing-error-check",
		"  --odd__chars!! ":   "odd-chars",
		"   ":                 "",
	}
	for in, want := range cases {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKindOf(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"timing-hack":         "timing-hack",
		"other":               OtherKind,
		"missing-error-check": "error-handling",
		"stale-docs":          "stale-doc",
		"weakened-test":       "weak-test",
		"naming":              OtherKind,
		UnreadableKind:        OtherKind, // a reviewer can't fake a review that didn't happen
		TimeoutKind:           OtherKind,
		"":                    OtherKind,
	}
	for in, want := range cases {
		if got := kindOf(in); got != want {
			t.Errorf("kindOf(%q) = %q, want %q", in, got, want)
		}
	}
}

// Every alias leads to a listed kind, and no kind is listed twice.
func TestKindsAreClosed(t *testing.T) {
	t.Parallel()
	listed := map[string]bool{}
	for _, k := range Kinds {
		if listed[k.Slug] || slug(k.Slug) != k.Slug {
			t.Errorf("kind %q listed twice or not a slug", k.Slug)
		}
		listed[k.Slug] = true
	}
	for from, to := range kindAliases {
		if !listed[to] || listed[from] {
			t.Errorf("alias %s -> %s", from, to)
		}
	}
}

func TestFindingString(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		f    Finding
		want string
	}{
		"file and line": {Finding{ID: "id", Severity: "high", Kind: "k", File: "a.go", Line: 3, Title: "t", Reviewer: "opus"}, "id high k a.go:3 t (opus)"},
		"file only":     {Finding{ID: "id", Severity: "low", Kind: "k", File: "a.go", Title: "t", Reviewer: "opus"}, "id low k a.go t (opus)"},
		"no place":      {Finding{ID: "id", Severity: "low", Kind: "k", Title: "t", Reviewer: "reeve"}, "id low k t (reeve)"},
	}
	for name, tc := range cases {
		if got := tc.f.String(); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

// The shell boundary: the brief on stdin, REEVE_REVIEWER set, dir as the cwd.
func TestRunGivesTheBriefOnStdinWithReeveReviewerSet(t *testing.T) {
	testenv.Integration(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	rv := config.Reviewer{ID: "fake", Run: `cat > brief.txt; printf '%s' "$REEVE_REVIEWER" > env.txt; pwd > pwd.txt; echo '[{"title":"t","file":"f"}]'`}
	got, err := Run(dir, rv, "THE BRIEF")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Reviewer != "fake" {
		t.Fatalf("got %+v", got)
	}
	for file, want := range map[string]string{"brief.txt": "THE BRIEF", "env.txt": "1", "pwd.txt": dir + "\n"} {
		b, _ := os.ReadFile(filepath.Join(dir, file))
		if string(b) != want {
			t.Errorf("%s = %q, want %q", file, b, want)
		}
	}
}

func TestRetry(t *testing.T) {
	t.Parallel()
	unreadable := Parse("opus", "not json")[0]
	timedOut := Finding{Kind: TimeoutKind}
	found := Finding{Kind: "bug"}
	const limit = 10 * time.Minute
	for name, tc := range map[string]struct {
		fs   []Finding
		took time.Duration
		want time.Duration // 0: no retry
	}{
		"unreadable answer gets what is left": {[]Finding{unreadable}, 3 * time.Minute, 7 * time.Minute},
		"unreadable after half the limit":     {[]Finding{unreadable}, 6 * time.Minute, 0},
		"no findings":                         {nil, time.Minute, 0},
		"findings":                            {[]Finding{found}, time.Minute, 0},
		"timed out":                           {[]Finding{timedOut}, time.Minute, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok := retry(tc.fs, tc.took, limit)
			if got != tc.want || ok != (tc.want != 0) {
				t.Errorf("retry = %v, %v; want %v", got, ok, tc.want)
			}
		})
	}
}

// The process boundary: an unreadable answer runs the reviewer once more,
// and only once.
func TestRunAsksAgainAfterAnUnreadableAnswer(t *testing.T) {
	testenv.Integration(t)
	slip := config.Reviewer{ID: "slip", Run: `echo run >> runs.txt; if [ -e tried ]; then echo '[{"title":"t","file":"f"}]'; else touch tried; echo 'not json'; fi`}
	dir := t.TempDir()
	got, err := Run(dir, slip, "")
	if err != nil || len(got) != 1 || got[0].Title != "t" {
		t.Fatalf("got %+v err %v", got, err)
	}
	garbled := config.Reviewer{ID: "garbled", Run: `echo run >> runs.txt; echo 'not json'`}
	dir = t.TempDir()
	got, err = Run(dir, garbled, "")
	if err != nil || len(got) != 1 || got[0].Kind != UnreadableKind {
		t.Fatalf("got %+v err %v", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "runs.txt")); string(b) != "run\nrun\n" {
		t.Fatalf("runs: %q", b)
	}
}

// The process boundary: a retry stopped at what was left of the time still
// names the whole timeout, so the finding keeps its id.
func TestRetryTimeoutKeepsItsID(t *testing.T) {
	testenv.Integration(t)
	rv := config.Reviewer{ID: "slip", Run: `if [ -e tried ]; then sleep 5; else touch tried; echo 'not json'; fi`}
	got, err := run(t.TempDir(), rv, "", time.Second)
	if err != nil || len(got) != 1 || got[0].Kind != TimeoutKind || got[0].Title != "reviewer timed out after 1s" {
		t.Fatalf("got %+v err %v", got, err)
	}
}

// The process boundary: a reviewer past its timeout is killed.
func TestRunTimesOutAsAFinding(t *testing.T) {
	testenv.Integration(t)
	got, err := run(t.TempDir(), config.Reviewer{ID: "slow", Run: "sleep 5"}, "", 200*time.Millisecond)
	if err != nil || len(got) != 1 || got[0].Kind != TimeoutKind {
		t.Fatalf("got %+v err %v", got, err)
	}
}
