package flow

import "testing"

func TestEmptyJSON(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]bool{
		"{}":                                true,
		"{}\n":                              true,
		`{"enabledPlugins": {}}`:            true,
		`{"a": {"b": {}}}`:                  true,
		`{"enabledPlugins": {"x@y": true}}`: false,
		`{"permissions": {"allow": []}}`:    false,
		`[]`:                                false,
		``:                                  false,
		`not json`:                          false,
		`{"enabledPlugins": {"reeve@a": false}, "":{}}`: false,
	} {
		if got := emptyJSON([]byte(in)); got != want {
			t.Errorf("emptyJSON(%q) = %v, want %v", in, got, want)
		}
	}
}
