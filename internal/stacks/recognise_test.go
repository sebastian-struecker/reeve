package stacks

import (
	"reflect"
	"testing"
)

func TestRecogniseKeysAndFiles(t *testing.T) {
	t.Parallel()
	recs := recogniseOn(fixture(t, map[string]string{
		"go.mod":       "module x\n",
		"package.json": `{"scripts": {"start": "node ."}}`,
		"Makefile":     "test:\n",
	}))
	var ks, files []string
	for _, r := range recs {
		ks = append(ks, r.Key)
		files = append(files, r.File)
	}
	if !reflect.DeepEqual(ks, []string{"go", "node", "make"}) || !reflect.DeepEqual(files, []string{"go.mod", "package.json", "Makefile"}) {
		t.Fatalf("keys %v, files %v", ks, files)
	}
}

// The first detect file that is there is the one recognised; a folder of
// that name doesn't count.
func TestRecogniseFirstDetectFile(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"kts before groovy", map[string]string{"build.gradle": "", "build.gradle.kts": ""}, []string{"build.gradle.kts"}},
		{"settings alone", map[string]string{"settings.gradle": ""}, []string{"settings.gradle"}},
		{"a folder named like the file", map[string]string{"go.mod/x": ""}, nil},
		{"a package.json that isn't JSON still counts", map[string]string{"package.json": "{"}, []string{"package.json"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, r := range recogniseOn(fixture(t, c.files)) {
				got = append(got, r.File)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestTestGlobs(t *testing.T) {
	t.Parallel()
	goStack := &Stack{Tests: []string{"**/*_test.go"}}
	node := &Stack{Tests: []string{"**/*.test.ts", "**/__tests__/**"}}
	recs := []Recognition{{Key: "go", Stack: goStack}, {Key: "node@web", Stack: node}, {Key: "go@api", Stack: goStack}}
	want := []string{"**/*_test.go", "**/*.test.ts", "**/__tests__/**"}
	if got := TestGlobs(recs); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := TestGlobs(nil); got != nil {
		t.Errorf("none: %q", got)
	}
}
