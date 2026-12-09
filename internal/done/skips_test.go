package done

import (
	"reflect"
	"testing"
)

func TestSkipsLines(t *testing.T) {
	t.Parallel()
	if got := (Skips{}).lines(); len(got) != 0 {
		t.Errorf("none: %q", got)
	}
	got := Skips{Force: true, Tests: true, Review: true, Checks: true}.lines()
	want := []string{"--skip-review (human-only)", "--skip-checks (human-only)", "--skip-tests (human-only)", "--force (human-only)"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
