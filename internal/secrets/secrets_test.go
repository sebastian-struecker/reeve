package secrets

import (
	"reflect"
	"strings"
	"testing"
)

// Fake secrets are assembled at run time, so this file holds none whole.
func rep(s string, n int) string { return strings.Repeat(s, n) }

func TestSecretPatterns(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		pattern, hit, miss string
	}{
		{"private-key", "-----BEGIN " + "RSA PRIVATE KEY-----", "-----BEGIN PUBLIC KEY-----"},
		{"private-key", "-----BEGIN " + "OPENSSH PRIVATE KEY-----", "a private key goes here"},
		{"aws-access-key", "key=" + "AKIA" + rep("ABCD2345", 2), "AKIA" + "short"},
		{"github-token", "ghp_" + rep("a1B2", 9), "ghp_" + "tooShort"},
		{"github-token", "github_pat_" + rep("Ab1_", 6), "github_pat_x"},
		{"slack-token", "xoxb-" + "1234567890-abcdef", "xoxz-1234567890-abcdef"},
		{"anthropic-key", "sk-ant-" + "api03-" + rep("aB3_", 6), "sk-ant-short"},
		{"openai-key", "sk-" + "proj-" + rep("aB3d", 6), "sk-" + "short"},
		{"openai-key", "OPENAI=sk-" + rep("aB3d", 6), "task-" + rep("aB3d", 6)},
		{"jwt", "eyJ" + "hbGciOiJIUzI1NiJ9.eyJ" + "zdWIiOiIxMjM0NTY3ODkwIn0.abcdefghijkl", "eyJhbGciOiJIUzI1NiJ9 alone"},
	} {
		if got := ScanLine(tc.hit); !contains(got, tc.pattern) {
			t.Errorf("%s: no hit in %q (got %v)", tc.pattern, tc.hit, got)
		}
		if got := ScanLine(tc.miss); contains(got, tc.pattern) {
			t.Errorf("%s: false hit in %q", tc.pattern, tc.miss)
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestScanDiffNamesFileAndLine(t *testing.T) {
	t.Parallel()
	diff := "diff --git a/src/cases/a.json b/src/cases/a.json\n" +
		"--- a/src/cases/a.json\n+++ b/src/cases/a.json\n" +
		"@@ -3,0 +4,2 @@\n+{\"ok\": 1}\n+{\"key\": \"AKIA" + rep("ABCD2345", 2) + "\"}\n" +
		"@@ -10 +12 @@\n-old\n+++ not a header, but -----BEGIN " + "EC PRIVATE KEY-----\n"
	want := []Hit{
		{"src/cases/a.json", 5, "aws-access-key", lineSum("{\"key\": \"AKIA" + rep("ABCD2345", 2) + "\"}")},
		{"src/cases/a.json", 12, "private-key", lineSum("++ not a header, but -----BEGIN " + "EC PRIVATE KEY-----")},
	}
	if got, err := ScanDiff([]byte(diff)); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The sum is the line's own: the same line has it anywhere, another line
// doesn't.
func TestHitSumFollowsTheLine(t *testing.T) {
	t.Parallel()
	key := "k = AKIA" + rep("ABCD2345", 2)
	a, _ := ScanText("a.go", []byte(key+"\n"))
	b, _ := ScanText("b.go", []byte("x\n\n"+key+"\n"))
	c, _ := ScanText("a.go", []byte(key+" // other\n"))
	if len(a) != 1 || len(b) != 1 || len(c) != 1 || a[0].Sum != b[0].Sum || a[0].Sum == c[0].Sum {
		t.Fatalf("a %v, b %v, c %v", a, b, c)
	}
}

// With -U0 a removed "-- note" line reads "--- note" and an added "++ x"
// line "+++ x": inside a hunk neither is a file header.
func TestScanDiffDashDashLines(t *testing.T) {
	t.Parallel()
	diff := "diff --git a/q.sql b/q.sql\n--- a/q.sql\n+++ b/q.sql\n" +
		"@@ -1 +1 @@\n--- old note\n+++ key AKIA" + rep("ABCD2345", 2) + "\n"
	want := []Hit{{"q.sql", 1, "aws-access-key", lineSum("++ key AKIA" + rep("ABCD2345", 2))}}
	if got, err := ScanDiff([]byte(diff)); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v", got, err)
	}
}

// The personal-data patterns are gone: over all code they hit package
// authors, CODEOWNERS and fixtures.
func TestNoPersonalDataPatterns(t *testing.T) {
	t.Parallel()
	for _, line := range []string{
		"mail anna" + "@posteo.de",
		"(+49 30 1234" + "5678)",
		"DE89 3704 0044 " + "0532 0130 00",
	} {
		if got := ScanLine(line); len(got) > 0 {
			t.Errorf("hit %v in %q", got, line)
		}
	}
}

func TestUnscannable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		content []byte
		want    string
	}{
		{"text", []byte("hello\n"), ""},
		{"empty", nil, ""},
		{"a NUL makes it binary", []byte("a\x00b"), "binary file"},
		{"a NUL past 8000 bytes is text", append([]byte(rep("a", 8000)), 0), ""},
		{"a Git LFS pointer", []byte("version https://git-lfs.github.com/spec/v1\noid sha256:abc\nsize 12\n"), "Git LFS file"},
		{"the pointer's line elsewhere is text", []byte("see version https://git-lfs.github.com/spec/v1\n"), ""},
		{"over 8 MiB", make([]byte, MaxSize+1), TooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := Unscannable(c.content); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestUnscannedString(t *testing.T) {
	t.Parallel()
	if got := (Unscanned{"web/logo.png", "binary file"}).String(); got != "web/logo.png: binary file, not scanned" {
		t.Fatalf("got %q", got)
	}
}
