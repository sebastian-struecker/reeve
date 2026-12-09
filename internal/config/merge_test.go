package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestDefaults(t *testing.T) {
	t.Parallel()
	d, err := Defaults()
	if err != nil {
		t.Fatal(err)
	}
	if d.Level != Standard {
		t.Errorf("level %q", d.Level)
	}
	// Reviewers come from the providers; the defaults name none.
	if len(d.Reviewers) != 0 || d.Breaker.Run != "" {
		t.Errorf("reviewers %+v, breaker %+v", d.Reviewers, d.Breaker)
	}
	wantFlags := []string{"--skip-review", "--skip-checks", "--skip-tests", "--force", "--no-git-hooks"}
	if !reflect.DeepEqual(d.Guards.HumanOnly.Flags, wantFlags) {
		t.Errorf("human-only flags %v", d.Guards.HumanOnly.Flags)
	}
	if !reflect.DeepEqual(d.Guards.HumanOnly.Commands, []string{"reeve remove"}) {
		t.Errorf("human-only commands %v", d.Guards.HumanOnly.Commands)
	}
}

// A repo that sets reviewers, even to none, keeps its own.
func TestReviewersComeFromProviders(t *testing.T) {
	t.Parallel()
	s, err := Merge(".reeve/config.yaml", []byte(VersionLine()+"providers: [claude]\n"))
	if err != nil {
		t.Fatal(err)
	}
	wantRev := []Reviewer{{ID: "opus", Run: "claude -p --model opus --tools Read,Grep,Glob --strict-mcp-config --setting-sources user --no-session-persistence", Lens: "general"}}
	if !reflect.DeepEqual(s.Reviewers, wantRev) || s.ReviewersSet {
		t.Errorf("reviewers %+v (set %v)", s.Reviewers, s.ReviewersSet)
	}
	// A branch's own Claude settings (hooks, plugins) can't weaken its reviewer.
	for _, run := range []string{s.Reviewers[0].Run, s.Breaker.Run} {
		for _, flag := range []string{"--tools Read,Grep,Glob", "--setting-sources user", "--strict-mcp-config"} {
			if !strings.Contains(run, flag) {
				t.Errorf("reviewer run line %q lacks %s", run, flag)
			}
		}
	}
	if s.Breaker.Lens != "breaker" || s.Breaker.ID == "" {
		t.Errorf("breaker %+v", s.Breaker)
	}

	none, err := Merge(".reeve/config.yaml", []byte(VersionLine()+"providers: []\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(none.Reviewers) != 0 || none.ReviewersSet || none.Breaker.Run != "" {
		t.Errorf("no provider: %+v", none)
	}
	own, err := Merge(".reeve/config.yaml", []byte(VersionLine()+"providers: [claude]\nreviewers: []\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(own.Reviewers) != 0 || !own.ReviewersSet {
		t.Errorf("reviewers: [] gives %+v (set %v)", own.Reviewers, own.ReviewersSet)
	}
}

func TestMergeMissingKeysComeFromDefaults(t *testing.T) {
	t.Parallel()
	s, err := Merge(".reeve/config.yaml", []byte(VersionLine()+"providers: [claude]\ncommands:\n  test: go test ./...\n"))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := Defaults()
	if s.Version != Version || !reflect.DeepEqual(s.Commands.Test, Lines{{Run: "go test ./..."}}) {
		t.Errorf("repo values lost: %+v", s)
	}
	if s.Level != Standard {
		t.Errorf("level %q, want default standard", s.Level)
	}
	// Its provider's reviewers.
	if !reflect.DeepEqual(s.Reviewers, ProviderReviewers([]string{"claude"})) {
		t.Errorf("reviewers %+v, want claude's", s.Reviewers)
	}
	if !reflect.DeepEqual(s.Guards, d.Guards) {
		t.Errorf("guards not from defaults: %+v", s)
	}
}

func TestMergeRepoReviewersReplaceDefaultList(t *testing.T) {
	t.Parallel()
	repo := VersionLine() + "providers: [claude]\nreviewers:\n  - id: sonnet\n    run: claude -p --model sonnet\n"
	s, err := Merge(".reeve/config.yaml", []byte(repo))
	if err != nil {
		t.Fatal(err)
	}
	want := []Reviewer{{ID: "sonnet", Run: "claude -p --model sonnet"}}
	if !reflect.DeepEqual(s.Reviewers, want) {
		t.Fatalf("reviewers %+v, want %+v", s.Reviewers, want)
	}
}

func TestMergeRepoScalarOverridesDefault(t *testing.T) {
	t.Parallel()
	s, err := Merge(".reeve/config.yaml", []byte(VersionLine()+"providers: [claude]\nlevel: strict\n"))
	if err != nil || s.Level != Strict {
		t.Fatalf("got %+v, %v", s, err)
	}
}

func TestMergeRepoErrorsPropagate(t *testing.T) {
	t.Parallel()
	_, err := Merge(".reeve/config.yaml", []byte(VersionLine()+"providers: [claude]\nbreaker: {id: x, run: y}\n"))
	if err == nil || !strings.Contains(err.Error(), `"breaker"`) {
		t.Fatalf("repo may not set plugin-only keys; got %v", err)
	}
}

func TestMergeMapsRules(t *testing.T) {
	t.Parallel()
	base := map[string]any{
		"a":    1,
		"list": []any{"x", "y"},
		"m":    map[string]any{"k1": "base", "k2": "base", "inner": []any{1, 2}},
	}
	over := map[string]any{
		"list": []any{"z"},
		"m":    map[string]any{"k2": "over", "inner": []any{3}},
		"b":    2,
	}
	got := mergeMaps(base, over)
	want := map[string]any{
		"a":    1,
		"b":    2,
		"list": []any{"z"},
		"m":    map[string]any{"k1": "base", "k2": "over", "inner": []any{3}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
	if base["list"].([]any)[0] != "x" {
		t.Fatal("mergeMaps must not modify base")
	}
}

func TestMergeNullMeansAbsent(t *testing.T) {
	t.Parallel()
	s, err := Merge(".reeve/config.yaml", []byte(VersionLine()+"providers: [claude]\nlevel:\nreviewers:\ncommands:\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Level != Standard {
		t.Errorf("level %q, want default standard", s.Level)
	}
	if !reflect.DeepEqual(s.Reviewers, ProviderReviewers([]string{"claude"})) || s.ReviewersSet {
		t.Errorf("reviewers %+v, want claude's", s.Reviewers)
	}
}

func TestMergeExplicitEmptyListReplaces(t *testing.T) {
	t.Parallel()
	s, err := Merge(".reeve/config.yaml", []byte(VersionLine()+"providers: [claude]\nreviewers: []\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Reviewers) != 0 {
		t.Fatalf("reviewers %+v, want none", s.Reviewers)
	}
}

func TestMergeEmptyLevelIsAnError(t *testing.T) {
	t.Parallel()
	for _, y := range []string{VersionLine() + "providers: [claude]\nlevel: \"\"\n", VersionLine() + "providers: [claude]\nlevel: ''\n"} {
		if _, err := Merge(".reeve/config.yaml", []byte(y)); err == nil || !strings.Contains(err.Error(), "level") {
			t.Errorf("%q: got %v", y, err)
		}
	}
}

func TestMergeResolvesAliasesAndMergeKeys(t *testing.T) {
	t.Parallel()
	repo := VersionLine() + `providers: [claude]
reviewers:
  - &opus {id: opus, run: claude -p --model opus, lens: general}
  - <<: *opus
    id: opus2
`
	s, err := Merge(".reeve/config.yaml", []byte(repo))
	if err != nil {
		t.Fatal(err)
	}
	want := []Reviewer{
		{ID: "opus", Run: "claude -p --model opus", Lens: "general"},
		{ID: "opus2", Run: "claude -p --model opus", Lens: "general"},
	}
	if !reflect.DeepEqual(s.Reviewers, want) {
		t.Fatalf("reviewers %+v", s.Reviewers)
	}
}
