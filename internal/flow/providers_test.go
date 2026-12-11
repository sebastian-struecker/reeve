package flow

import (
	"bufio"
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/providertest"
)

func TestParseProviderFlag(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, flag string
		want       []string
		wantErr    string
	}{
		{"none asks nothing and installs nothing", ProviderNone, nil, ""},
		{"empty means ask", "", nil, ""},
		{"one provider", "claude", []string{"claude"}, ""},
		{"in the providers' order, spaces trimmed", providertest.ID + ", claude", []string{"claude", providertest.ID}, ""},
		{"an unknown provider names the known ones", "emacs", nil, `provider "emacs" is not one of claude, ` + providertest.ID + ", none"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseProviderFlag(tt.flag)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

// noRead fails the test that reads it: the question isn't asked.
type noRead struct{ t *testing.T }

func (r noRead) Read([]byte) (int, error) {
	r.t.Error("read stdin")
	return 0, errors.New("no")
}

func TestChooseProviders(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, flag string
		tty        bool
		want       []string
	}{
		{"no terminal and no flag: no plugin", "", false, []string{}},
		{"none on a terminal asks nothing", ProviderNone, true, []string{}},
		{"a flag on a terminal asks nothing", "claude", true, []string{"claude"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			got, err := chooseProviders(tt.flag, tt.tty, bufio.NewReader(noRead{t}), &out)
			if err != nil || !slices.Equal(got, tt.want) || got == nil {
				t.Errorf("got %#v, %v; want %q", got, err, tt.want)
			}
			if out.Len() > 0 {
				t.Errorf("asked: %q", out.String())
			}
		})
	}
}

func TestChooseProvidersAsksOnATerminal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, answers string
		want          []string
		wantErr       string
	}{
		{"Enter says yes, n says no", "\nn\n", []string{"claude"}, ""},
		{"yes to both", "y\nYES\n", []string{"claude", providertest.ID}, ""},
		{"no to both", "no\nN\n", []string{}, ""},
		{"end of input aborts", "\n", nil, "aborted: no answer to the plugin question"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			got, err := chooseProviders("", true, bufio.NewReader(strings.NewReader(tt.answers)), &out)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr || !errors.Is(err, ErrAborted) {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
			if !strings.HasPrefix(out.String(), "Install the reeve plugin for Claude Code? [Y/n] ") {
				t.Errorf("question %q", out.String())
			}
		})
	}
}

func TestAsksAboutReview(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		chosen []string
		tty    bool
		want   bool
	}{
		{"no provider on a terminal", nil, true, true},
		{"an empty provider list on a terminal", []string{}, true, true},
		{"without a terminal the summary's hint stays", nil, false, false},
		{"a provider brings its reviewer", []string{"claude"}, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := asksAboutReview(tt.chosen, tt.tty); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAskNoReview(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		answer string
		want   bool
	}{{"y\n", true}, {"\n", false}, {"n\n", false}} {
		var out bytes.Buffer
		o := InitOptions{TTY: true, Stdin: strings.NewReader(tt.answer), Stdout: &out}
		if got := askNoReview(o, bufio.NewReader(o.Stdin), nil); got != tt.want || !strings.Contains(out.String(), "(writes reviewers: [])? [y/N]") {
			t.Errorf("answer %q: got %v, asked %q", tt.answer, got, out.String())
		}
	}
}
