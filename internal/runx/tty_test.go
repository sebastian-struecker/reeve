package runx

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: the terminal ioctl on a pipe and /dev/null.
func TestIsTTYFalseForPipes(t *testing.T) {
	testenv.Integration(t)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if IsTerminal(r) || IsTerminal(w) || onTerminal(r) {
		t.Fatal("a pipe counts as a terminal")
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if IsTerminal(null) {
		t.Fatal("/dev/null counts as a terminal")
	}
}

func TestOnTerminalNeedsAFile(t *testing.T) {
	t.Parallel()
	if onTerminal(strings.NewReader("")) || onTerminal(nil) {
		t.Error("a reader that isn't a file counts as a terminal")
	}
}

func TestReadAnswer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, in string
		answer   string
		ended    bool
	}{
		{"a line", "  yes \nmore\n", "yes", true},
		{"input ran out mid-line", "y", "y", false},
		{"no input", "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			answer, ended := ReadAnswer(bufio.NewReader(strings.NewReader(c.in)))
			if answer != c.answer || ended != c.ended {
				t.Errorf("got %q %v, want %q %v", answer, ended, c.answer, c.ended)
			}
		})
	}
	if answer, ended := ReadAnswer(nil); answer != "" || ended {
		t.Errorf("nil: %q %v", answer, ended)
	}
}

func TestAsk(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, in, answer, out string }{
		{"the answer's newline ends the line", "n\n", "n", "Go? "},
		{"input that runs out gets a newline", "n", "n", "Go? \n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var out strings.Builder
			if got := Ask(bufio.NewReader(strings.NewReader(c.in)), &out, "Go? "); got != c.answer || out.String() != c.out {
				t.Errorf("got %q, printed %q", got, out.String())
			}
		})
	}
}

func TestYes(t *testing.T) {
	t.Parallel()
	for answer, want := range map[string]bool{"y": true, "Y": true, "yes": true, "YES": true, "": false, "n": false, "yeah": false} {
		if got := Yes(answer); got != want {
			t.Errorf("Yes(%q) = %v", answer, got)
		}
	}
}
