package textx

import (
	"strings"
	"testing"
)

func TestPlural(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]string{0: "files", 1: "file", 2: "files"} {
		if got := Plural(n, "file", "files"); got != want {
			t.Errorf("Plural(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestFlagNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"one or two dashes, value cut", []string{"--type=sk_live_x", "-draft"}, "type,draft"},
		{"arguments skipped", []string{"value", "-x"}, "x"},
		{"nothing after --", []string{"-a", "--", "--after"}, "a"},
		{"none", nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := strings.Join(FlagNames(tt.args), ","); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTail(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, s string
		n       int
		want    string
	}{
		{"empty", "", 3, ""},
		{"short enough", "a\nb\n", 3, "a\nb"},
		{"cut, marked", "a\nb\nc\nd\n", 2, "… (2 lines cut)\nc\nd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Tail(tt.s, tt.n); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPrintable(t *testing.T) {
	t.Parallel()
	u := func(hex string) string { return `\` + "u" + hex } // a \u escape, as escape writes it
	for _, tc := range []struct{ in, want, line string }{
		{"plain é", "plain é", "plain é"},
		{"+a\x1b[2K\tb\n+c\r", `+a\x1b[2K` + "\tb\n" + `+c\x0d`, `+a\x1b[2K\x09b\x0a+c\x0d`},
		{"\xc2\x85 \xc2\xad", `\x85 \xad`, `\x85 \xad`},
		{"a\xe2\x80\xaeb\xe2\x80\x8bc\xef\xbb\xbf", "a" + u("202e") + "b" + u("200b") + "c" + u("feff"), "a" + u("202e") + "b" + u("200b") + "c" + u("feff")},
	} {
		if got := Printable(tc.in); got != tc.want {
			t.Errorf("Printable(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if got := PrintableLine(tc.in); got != tc.line {
			t.Errorf("PrintableLine(%q) = %q, want %q", tc.in, got, tc.line)
		}
	}
}
