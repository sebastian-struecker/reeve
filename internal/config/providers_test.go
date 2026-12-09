package config

import (
	"slices"
	"strings"
	"testing"
)

func TestProviders(t *testing.T) {
	t.Parallel()
	for in, want := range map[string][]string{
		VersionLine():                            nil,
		VersionLine() + "providers: []\n":        nil,
		VersionLine() + "providers: [claude]\n":  {"claude"},
		VersionLine() + "providers:\n- claude\n": {"claude"},
	} {
		s, err := Merge("c", []byte(in))
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if len(s.Providers) != len(want) || !slices.Equal(s.Providers, want) && len(want) > 0 {
			t.Errorf("%q: providers %q, want %q", in, s.Providers, want)
		}
	}
}

func TestUnknownProviderIsAnError(t *testing.T) {
	t.Parallel()
	_, err := Merge("c", []byte(VersionLine()+"providers: [claude, emacs]\n"))
	if err == nil || !strings.Contains(err.Error(), `provider "emacs" is not one of claude`) {
		t.Fatalf("err = %v", err)
	}
}
