package config

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var fullConfig = VersionLine() + `providers: [claude]
commits: plain
commands:
  test: go test ./...
  lint: [golangci-lint run, {dir: web, run: npm run lint}]
  audit: govulncheck ./...
tests: ["**/*_test.go"]
bare:
  go build: use reeve test
reviewers:
  - id: opus
    run: claude -p --model opus
    lens: general
`

func TestParseConfigValid(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(".reeve/config.yaml", []byte(fullConfig))
	if err != nil {
		t.Fatal(err)
	}
	want := &Config{
		Version:   Version,
		Providers: []string{"claude"},
		Commits:   Plain,
		Commands: Commands{
			Test:  Lines{{Run: "go test ./..."}},
			Lint:  Lines{{Run: "golangci-lint run"}, {Dir: "web", Run: "npm run lint"}},
			Audit: Lines{{Run: "govulncheck ./..."}},
		},
		Tests:     []string{"**/*_test.go"},
		Bare:      map[string]string{"go build": "use reeve test"},
		Reviewers: []Reviewer{{ID: "opus", Run: "claude -p --model opus", Lens: "general"}},
	}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("got  %+v\nwant %+v", c, want)
	}
}

// level does nothing any more, but configs from before still load.
func TestParseConfigIgnoresLevel(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(".reeve/config.yaml", []byte(VersionLine()+"level: strict\n"))
	if err != nil || c.Level != "strict" {
		t.Fatalf("got %+v, %v", c, err)
	}
}

func TestParseConfigMinimal(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig(".reeve/config.yaml", []byte(VersionLine()))
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != Version || c.Commits != "" {
		t.Fatalf("got %+v", c)
	}
}

func TestParseConfigErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		yaml    string
		wantAll []string // substrings the error must contain
	}{
		{"version missing", "commits: plain\n", []string{".reeve/config.yaml", "version"}},
		{"empty file", "", []string{".reeve/config.yaml", "version"}},
		{"version zero", "version: 0\n", []string{".reeve/config.yaml", "version 0", "reads version"}},
		{"another version", fmt.Sprintf("version: %d\n", Version+1), []string{".reeve/config.yaml", fmt.Sprintf("version %d is not one this reeve reads", Version+1)}},
		{"plugin-only key", VersionLine() + "guards:\n  human_only: {flags: []}\nbreaker: {id: b, run: x}\n", []string{`"guards"`, `"breaker"`}},
		{"unknown key through an alias", VersionLine() + "reviewers:\n  - &a {id: a, run: x, model: m}\n  - *a\n", []string{`"reviewers[0].model"`, `"reviewers[1].model"`}},
		{"unknown top-level key", VersionLine() + "levle: strict\n", []string{".reeve/config.yaml", `"levle"`, "line 2"}},
		{"unknown nested key", VersionLine() + "commands:\n  tset: x\n", []string{".reeve/config.yaml", `"commands.tset"`}},
		{"unknown reviewer key", VersionLine() + "reviewers:\n  - id: a\n    model: x\n", []string{`"reviewers[0].model"`}},
		{"bad commits", VersionLine() + "commits: angular\n", []string{".reeve/config.yaml", `"angular"`, "conventional", "plain"}},
		{"bad approvals", VersionLine() + "approvals: sometimes\n", []string{".reeve/config.yaml", `approvals "sometimes"`, "ask", "session", "off"}},
		{"blank approvals", VersionLine() + "approvals: \"\"\n", []string{`approvals ""`}},
		{"wrong type", VersionLine() + "reviewers: opus\n", []string{".reeve/config.yaml"}},
		{"not yaml", "version: [1\n", []string{".reeve/config.yaml"}},
		{"unknown line key", VersionLine() + "commands:\n  test: [{dir: web, cmd: x}]\n", []string{`"commands.test[0].cmd"`}},
		{"a dir outside the repo", VersionLine() + "commands:\n  test: [{dir: ../x, run: t}]\n", []string{"commands.test[0]", `"../x" is not a folder inside the repo`}},
		{"an absolute dir", VersionLine() + "commands:\n  lint: [a, {dir: /x, run: t}]\n", []string{"commands.lint[1]", "not a folder inside the repo"}},
		{"a setup dir outside the repo", VersionLine() + "commands:\n  setup: [{dir: ../x, run: npm ci}]\n", []string{"commands.setup[0]", "not a folder inside the repo"}},
		{"a dir that climbs out", VersionLine() + "commands:\n  test: [{dir: web/../../x, run: t}]\n", []string{"not a folder inside the repo"}},
		{"an unclean dir", VersionLine() + "commands:\n  test: [{dir: ./web/, run: t}]\n", []string{`write it as "web"`}},
		{"dir .", VersionLine() + "commands:\n  test: [{dir: ., run: t}]\n", []string{"leave dir out"}},
		{"a dir without run", VersionLine() + "commands:\n  test: [{dir: web}]\n", []string{"commands.test[0]", "dir web has no run"}},
		{"a bad test glob", VersionLine() + "tests: ['**']\n", []string{"tests:", "matches nearly every file"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseConfig(".reeve/config.yaml", []byte(tt.yaml))
			if err == nil {
				t.Fatal("want error")
			}
			for _, s := range tt.wantAll {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("error %q lacks %q", err, s)
				}
			}
		})
	}
}

// reeve's own commits are Conventional Commits unless the repo says plain.
func TestCommitStyle(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, yaml string
		want       CommitStyle
		err        string
	}{
		{"unset is conventional", "", Conventional, ""},
		{"plain", "commits: plain\n", Plain, ""},
		{"null means absent", "commits:\n", Conventional, ""},
		{"blank is an error", "commits: \"\"\n", "", `commits ""`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s, err := Merge("c", []byte(VersionLine()+tt.yaml))
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil || s.Commits != tt.want {
				t.Fatalf("commits %q, %v; want %q", s.Commits, err, tt.want)
			}
		})
	}
}

func TestApprovals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		yaml string
		want Approvals
		asks bool
	}{
		{"", "", true},
		{"approvals:\n", "", true},
		{"approvals: ask\n", ApprovalsAsk, true},
		{"approvals: session\n", ApprovalsSession, true},
		{"approvals: off\n", ApprovalsOff, false},
	} {
		t.Run(tt.yaml, func(t *testing.T) {
			t.Parallel()
			s, err := Merge("c", []byte(VersionLine()+tt.yaml))
			if err != nil || s.Approvals != tt.want || s.Approvals.Asks() != tt.asks {
				t.Fatalf("approvals %q, %v; want %q", s.Approvals, err, tt.want)
			}
		})
	}
}

func TestParseMergeKeyWithUnknownKeyIsStillAnError(t *testing.T) {
	t.Parallel()
	y := VersionLine() + "reviewers:\n  - &a {id: a, run: b, model: x}\n  - <<: *a\n    id: c\n"
	_, err := ParseConfig("c", []byte(y))
	if err == nil || !strings.Contains(err.Error(), "model") || strings.Contains(err.Error(), "<<") {
		t.Fatalf("got %v", err)
	}
}

func TestParseRejectsMultipleDocuments(t *testing.T) {
	t.Parallel()
	_, err := ParseConfig(".reeve/config.yaml", []byte(VersionLine()+"---\ncommits: plain\n"))
	if err == nil || !strings.Contains(err.Error(), "one YAML document") {
		t.Fatalf("config: got %v", err)
	}
}

func TestCommandsOf(t *testing.T) {
	t.Parallel()
	l1, l2, web := Line{Run: "l1"}, Line{Run: "l2"}, Line{Dir: "web", Run: "l1"}
	c := Commands{Test: Lines{{Run: "t"}}, Lint: Lines{l1, {Run: "  "}, l2, l1, web}, Audit: Lines{{Run: "a"}}, Setup: Lines{web, web}}
	for slot, want := range map[string][]Line{"test": {{Run: "t"}}, "lint": {l1, l2, web}, "audit": {{Run: "a"}}, "setup": {web}, "format_check": nil} {
		if got := c.Of(slot); !reflect.DeepEqual(got, want) {
			t.Errorf("Of(%q) = %q, want %q", slot, got, want)
		}
	}
	if got := (Commands{Audit: Lines{{Run: ""}, {Run: "\t"}}}).Of("audit"); got != nil {
		t.Errorf("blank lines count: %q", got)
	}
}

// AddedIn gives the lines a branch adds, each once, and waits when it drops
// or changes one of main's lines in the slot, unless that line's folder is gone.
func TestCommandsAddedIn(t *testing.T) {
	t.Parallel()
	main := Commands{Lint: Lines{{Run: "go vet ./..."}, {Dir: "web", Run: "npm run lint"}}}
	vet, web := Line{Run: "go vet ./..."}, Line{Dir: "web", Run: "npm run lint"}
	sc, app := Line{Run: "staticcheck ./..."}, Line{Dir: "app", Run: "npm run lint"}
	webGone := func(d string) bool { return d == "web" }
	cases := []struct {
		name   string
		slot   string
		branch Commands
		gone   func(string) bool
		want   []Line
		waits  bool
	}{
		{"none on main", "test", Commands{Test: Lines{{Run: "go test ./..."}}}, nil, []Line{{Run: "go test ./..."}}, false},
		{"same lines", "lint", main, nil, nil, false},
		{"reflowed", "lint", Commands{Lint: Lines{{Run: "go  vet\n./..."}, web}}, nil, nil, false},
		{"one more", "lint", Commands{Lint: Lines{vet, web, sc}}, nil, []Line{sc}, false},
		{"twice in spacing", "lint", Commands{Lint: Lines{vet, web, sc, {Run: "staticcheck  ./..."}}}, nil, []Line{sc}, false},
		{"other folder", "lint", Commands{Lint: Lines{vet, web, app}}, nil, []Line{app}, false},
		{"folder in the run", "lint", Commands{Lint: Lines{vet, {Run: "web: npm run lint"}}}, nil, []Line{{Run: "web: npm run lint"}}, true},
		{"changed one", "lint", Commands{Lint: Lines{{Run: "go vet -all ./..."}, web}}, nil, []Line{{Run: "go vet -all ./..."}}, true},
		{"dropped one, added one", "lint", Commands{Lint: Lines{vet, sc}}, nil, []Line{sc}, true},
		{"moved folder", "lint", Commands{Lint: Lines{vet, app}}, webGone, []Line{app}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, waits := main.AddedIn(c.branch, c.slot, c.gone)
			if !reflect.DeepEqual(got, c.want) || waits != c.waits {
				t.Errorf("AddedIn = %q, waits %v; want %q, %v", got, waits, c.want, c.waits)
			}
		})
	}
}

// A slot is one command line or a list of strings and {dir, run} maps;
// anything else fails.
func TestParseCommandLines(t *testing.T) {
	t.Parallel()
	c, err := ParseConfig("c", []byte(VersionLine()+"commands:\n  test: [a, {dir: web, run: b}]\n  lint: x\n"))
	if err != nil || !reflect.DeepEqual(c.Commands.Test, Lines{{Run: "a"}, {Dir: "web", Run: "b"}}) || !reflect.DeepEqual(c.Commands.Lint, Lines{{Run: "x"}}) {
		t.Fatalf("got %+v, %v", c, err)
	}
	if _, err := ParseConfig("c", []byte(VersionLine()+"commands:\n  test: {dir: web, run: x}\n")); err == nil {
		t.Fatal("a map: want an error")
	}
}

// A root line writes back as a plain string, a folder's as a map.
func TestLinesRoundTrip(t *testing.T) {
	t.Parallel()
	c := Commands{Test: Lines{{Run: "go test ./..."}, {Dir: "web", Run: "npm test"}}}
	b, err := yaml.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if want := "test:\n    - go test ./...\n    - dir: web\n      run: npm test\n"; string(b) != want {
		t.Fatalf("got\n%s", b)
	}
	var back Commands
	if err := yaml.Unmarshal(b, &back); err != nil || !reflect.DeepEqual(back, c) {
		t.Fatalf("back %+v, %v", back, err)
	}
}

func TestLineString(t *testing.T) {
	t.Parallel()
	for l, want := range map[Line]string{
		{Run: "go test ./..."}:           "go test ./...",
		{Dir: "web", Run: "npm\n  test"}: "web: npm test",
	} {
		if got := l.String(); got != want {
			t.Errorf("%+v: %q", l, got)
		}
	}
}

func TestCovers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		target, file string
		want         bool
	}{
		{"a_test.go", "a_test.go", true},
		{"x", "x/y/a_test.go", true},
		{"x/y", "x/a_test.go", false},
		{"x/*_test.go", "x/a_test.go", true},
		{"x/*_test.go", "x/y/a_test.go", false},
		{"src/**/*.test.ts", "src/a/b/c.test.ts", true},
		{".", "x/a_test.go", true},
		{"xy", "x/a_test.go", false},
	} {
		if got := Covers(tc.target, tc.file); got != tc.want {
			t.Errorf("%s %s: %v", tc.target, tc.file, got)
		}
	}
}

func TestIsTestFile(t *testing.T) {
	t.Parallel()
	c := &Config{Tests: []string{"**/*_test.go", "e2e/**"}}
	for p, want := range map[string]bool{"a_test.go": true, "x/a_test.go": true, "e2e/a.ts": true, "a.go": false} {
		if got := c.IsTestFile(p); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
	if (&Config{}).IsTestFile("a_test.go") {
		t.Error("no tests: key: nothing is a test file")
	}
}

func TestValidateTestPattern(t *testing.T) {
	t.Parallel()
	for p, ok := range map[string]bool{
		"**/*_test.go":    true,
		"e2e/**":          true,
		"src/**":          true,
		"**/*.go":         true,
		"**/__tests__/**": true,
		"**":              false,
		"**/*":            false,
		"*":               false,
		"**/**":           false,
		"*/**":            false,
		"**/*.*":          false,
		"**/*.{go,ts}":    false,
		"":                false,
		"[a-":             false,
	} {
		if err := ValidateTestPattern(p); (err == nil) != ok {
			t.Errorf("%q: %v", p, err)
		}
	}
}

func TestApprovalsLooser(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		a, b Approvals
		want bool
	}{
		{ApprovalsOff, ApprovalsAsk, true},
		{ApprovalsSession, ApprovalsAsk, true},
		{ApprovalsSession, "", true},
		{ApprovalsOff, ApprovalsSession, true},
		{ApprovalsAsk, ApprovalsSession, false},
		{"", ApprovalsAsk, false},
		{ApprovalsSession, ApprovalsSession, false},
	} {
		if got := tt.a.Looser(tt.b); got != tt.want {
			t.Errorf("%q.Looser(%q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}
