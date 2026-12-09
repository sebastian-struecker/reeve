package flow

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/runx"
)

const ProviderNone = "none"

// ProviderFlagValues are what --provider accepts, alone or comma-joined.
func ProviderFlagValues() []string {
	return append(provider.IDs(), ProviderNone)
}

// ParseProviderFlag returns the IDs by order; "" means ask.
func ParseProviderFlag(flag string) ([]string, error) {
	if flag == "" || flag == ProviderNone {
		return nil, nil
	}
	var ids []string
	for _, id := range strings.Split(flag, ",") {
		id = strings.TrimSpace(id)
		if _, ok := provider.Get(id); !ok {
			return nil, fmt.Errorf("provider %q is not one of %s", id, strings.Join(ProviderFlagValues(), ", "))
		}
		ids = append(ids, id)
	}
	var out []string
	for _, p := range provider.Of(ids) {
		out = append(out, p.ID)
	}
	return out, nil
}

// chooseProviders: the flag's providers when given, else the multi-select's
// on a terminal, else none.
func chooseProviders(flag string, tty bool, in io.Reader, out io.Writer) ([]string, error) {
	switch {
	case flag == ProviderNone:
		return []string{}, nil
	case flag != "":
		return ParseProviderFlag(flag)
	case !tty:
		return []string{}, nil
	}
	providers := provider.All()
	ticked := make([]bool, len(providers))
	for i := range ticked {
		ticked[i] = true
	}
	if err := multiSelect(in, out, "Install the reeve plugin for (space toggles, Enter confirms):", providers, ticked); err != nil {
		return nil, err
	}
	ids := []string{}
	for i, p := range providers {
		if ticked[i] {
			ids = append(ids, p.ID)
		}
	}
	return ids, nil
}

// asksAboutReview: on a terminal, no provider to bring a reviewer fails
// every reeve done, so init asks before it writes.
func asksAboutReview(chosen []string, tty bool) bool {
	return tty && len(config.ProviderReviewers(chosen)) == 0
}

// askNoReview asks whether to go without review; only a yes writes
// reviewers: [], so review is never dropped without one.
func askNoReview(o InitOptions, in *bufio.Reader, chosen []string) bool {
	if !asksAboutReview(chosen, o.TTY) {
		return false
	}
	prompt := "No provider brings a reviewer, so reeve done fails until reviewers: is set.\n" +
		"Go without review for now (writes reviewers: [])? [y/N] "
	return runx.Yes(runx.Ask(in, o.Stdout, prompt))
}

func addPluginHint(indent string) string {
	var lines []string
	for _, p := range provider.All() {
		lines = append(lines, indent+p.Name+":")
		for _, h := range p.InstallHint {
			lines = append(lines, indent+"  "+h)
		}
	}
	return strings.Join(lines, "\n")
}
