package stacks

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestGradleSettings(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		settings string
		want     []string // nil: can't tell
	}{
		{"include 'a', 'b'\n", []string{"a", "b"}},
		{"include(\"app\", \":lib\")\n", []string{"app", "lib"}},
		{"include ':a:b'\n", []string{"a/b"}},
		{"rootProject.name = 'x'\ninclude 'app'\nincludeBuild 'tools'\n", []string{"app"}},
		{"include 'app'\nproject(':app').projectDir = file('src/app')\n", nil},
		{"include(names)\n", nil},
		{"include \"$name\"\n", nil},
		{"include 'a',\n  'b'\n", nil},
		{"rootProject.name = 'x'\n", nil},
		{"include 'app'\n/*\ninclude 'old'\n*/\n", []string{"app"}},
		{"include 'app'\nif (ci) {\n  include 'slow'\n}\n", nil},
	} {
		dir := t.TempDir()
		testenv.Write(t, filepath.Join(dir, "settings.gradle"), c.settings)
		got, ok := gradleSettings(dir)
		if c.want == nil && ok || c.want != nil && !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: %q %v, want %q", c.settings, got, ok, c.want)
		}
	}
}

// detekt is declared in an included project's build file: the root still
// suggests it.
func TestGradleSettingsOnlyRoot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testenv.Write(t, filepath.Join(dir, "settings.gradle.kts"), "include(\"app\")\n")
	testenv.Write(t, filepath.Join(dir, "gradlew"), "#!/bin/sh\n")
	testenv.Write(t, filepath.Join(dir, "app", "build.gradle.kts"), "plugins { id(\"io.gitlab.arturbosch.detekt\") }\n")
	root, _ := recognised(t, dir, "gradle")
	if lint := Suggest(root)["lint"]; own(root)["test"] != "./gradlew test" || lint != "./gradlew detekt" {
		t.Fatalf("root commands %v, lint %v", own(root), lint)
	}
}
