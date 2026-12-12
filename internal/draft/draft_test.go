package draft

import (
	"reflect"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/stacks"
)

func TestParseDraft(t *testing.T) {
	t.Parallel()
	c, err := parseDraft([]byte("commands:\n  test:\n    - go test ./...\n    - {dir: web, run: npm test}\n  lint: make lint\n"))
	if err != nil || len(c.Of("test")) != 2 || c.Of("lint")[0].Run != "make lint" {
		t.Errorf("%+v, %v", c, err)
	}
	for bad, want := range map[string]string{
		"commands:\n  build: make\n":         "field build not found",
		"commands: {}\ntests: ['x']\n":       "field tests not found",
		"commands:\n  format_check: gofmt\n": "format_check is the human's",
	} {
		if _, err := parseDraft([]byte(bad)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", bad, err, want)
		}
	}
}

func TestFloorProblems(t *testing.T) {
	t.Parallel()
	s := &stacks.Stack{}
	recs := []stacks.Recognition{{Key: "go", Stack: s, File: "go.mod"}, {Key: "node@web", Stack: s, File: "web/package.json"}}
	both := config.Commands{Test: config.Lines{{Run: "go test ./..."}}, Lint: config.Lines{{Run: "go vet ./..."}}}
	cases := []struct {
		name string
		recs []stacks.Recognition
		c    config.Commands
		want []string
	}{
		{"both", recs, both, []string{}},
		{"no lint", recs, config.Commands{Test: both.Test}, []string{"no lint line: reeve recognised go (go.mod), node@web (web/package.json), so it needs one"}},
		{"a blank line doesn't count", recs, config.Commands{Test: config.Lines{{Run: " "}}, Lint: both.Lint}, []string{"no test line: reeve recognised go (go.mod), node@web (web/package.json), so it needs one"}},
		{"no stack, no floor", nil, config.Commands{}, []string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := floorProblems(c.recs, c.c); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestSameLines(t *testing.T) {
	t.Parallel()
	a := config.Commands{Test: config.Lines{{Run: "go test ./..."}}, FormatCheck: "gofmt -l {file}"}
	cases := []struct {
		name string
		b    config.Commands
		want bool
	}{
		{"same, format_check aside", config.Commands{Test: config.Lines{{Run: "go test ./..."}, {Run: "go test ./..."}}}, true},
		{"a slot added", config.Commands{Test: a.Test, Audit: config.Lines{{Run: "govulncheck ./..."}}}, false},
		{"a line's folder changed", config.Commands{Test: config.Lines{{Dir: "web", Run: "go test ./..."}}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := sameLines(a, c.b); got != c.want {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestMerged(t *testing.T) {
	t.Parallel()
	cur := config.Commands{
		Test:        config.Lines{{Run: "make test"}},
		Audit:       config.Lines{{Run: "make audit"}},
		FormatCheck: "gofmt -l {file}",
	}
	d := config.Commands{Test: config.Lines{{Run: "go test ./..."}, {Run: "go test ./..."}}, Lint: config.Lines{{Run: "go vet ./..."}}}
	want := config.Commands{
		Test:        config.Lines{{Run: "go test ./..."}},
		Lint:        config.Lines{{Run: "go vet ./..."}},
		Audit:       config.Lines{{Run: "make audit"}},
		FormatCheck: "gofmt -l {file}",
	}
	if got := merged(cur, d); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
