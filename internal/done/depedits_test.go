package done

import (
	"reflect"
	"testing"
)

func TestDependencyEdits(t *testing.T) {
	t.Parallel()
	got := dependencyEdits([]string{"go.mod", "main.go", "web/package.json", "web/package-lock.json", "docs/go.mod.md"})
	want := []string{"go.mod", "web/package.json", "web/package-lock.json"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
