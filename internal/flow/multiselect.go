package flow

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/sebastian-struecker/reeve/internal/provider"
)

// multiSelect: space toggles, Enter confirms, up/down (or k/j) move, Ctrl-C
// or end of input aborts. It reads one byte at a time, so nothing after
// Enter is consumed.
func multiSelect(in io.Reader, out io.Writer, title string, items []*provider.Provider, ticked []bool) error {
	nl, restore, err := rawMode(in)
	if err != nil {
		return err
	}
	defer restore()
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.Name
	}
	p := &picker{ticked: ticked}
	fmt.Fprint(out, title+nl+p.draw(names, nl, false))
	for {
		k, err := nextKey(in)
		if err != nil {
			return err
		}
		done, redraw, err := p.press(k)
		switch {
		case err != nil:
			return err
		case done:
			fmt.Fprint(out, nl)
			return nil
		case redraw:
			fmt.Fprint(out, p.draw(names, nl, true))
		}
	}
}

// rawMode puts a terminal in raw mode, where a line ends in \r\n.
func rawMode(in io.Reader) (nl string, restore func(), err error) {
	f, ok := in.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return "\n", func() {}, nil
	}
	old, err := term.MakeRaw(int(f.Fd()))
	if err != nil {
		return "", nil, err
	}
	return "\r\n", func() { term.Restore(int(f.Fd()), old) }, nil
}

// nextKey reads one key; the up and down arrows come as k and j.
func nextKey(in io.Reader) (byte, error) {
	b := make([]byte, 1)
	var esc []byte
	for {
		n, err := in.Read(b)
		if n == 0 {
			if err == nil {
				continue
			}
			if errors.Is(err, io.EOF) {
				return 0, fmt.Errorf("%w: no answer to the plugin question", ErrAborted)
			}
			return 0, err
		}
		var whole bool
		var k byte
		if k, esc, whole = decodeKey(esc, b[0]); whole {
			return k, nil
		}
	}
}

// decodeKey adds b to an escape sequence read so far. An escape sequence
// is three bytes; one that isn't an arrow gives its last byte.
func decodeKey(esc []byte, b byte) (k byte, rest []byte, whole bool) {
	if len(esc) == 0 && b != 0x1b {
		return b, nil, true
	}
	esc = append(esc, b)
	if len(esc) < 3 {
		return 0, esc, false
	}
	switch string(esc) {
	case "\x1b[A":
		return 'k', nil, true
	case "\x1b[B":
		return 'j', nil, true
	}
	return b, nil, true
}

type picker struct {
	cursor int
	ticked []bool
}

// press applies key k: done when Enter confirms, redraw when it changed
// anything.
func (p *picker) press(k byte) (done, redraw bool, err error) {
	switch k {
	case ' ':
		p.ticked[p.cursor] = !p.ticked[p.cursor]
	case 'k':
		p.cursor = max(p.cursor-1, 0)
	case 'j':
		p.cursor = min(p.cursor+1, len(p.ticked)-1)
	case '\r', '\n':
		return true, false, nil
	case 0x03:
		return false, false, fmt.Errorf("%w: interrupted", ErrAborted)
	default:
		return false, false, nil
	}
	return false, true, nil
}

// draw gives a line per item; again moves up over the last drawing first.
func (p *picker) draw(names []string, nl string, again bool) string {
	var b strings.Builder
	if again {
		fmt.Fprintf(&b, "\x1b[%dA", len(names))
	}
	for i, name := range names {
		mark, box := " ", "[ ]"
		if i == p.cursor {
			mark = ">"
		}
		if p.ticked[i] {
			box = "[x]"
		}
		fmt.Fprintf(&b, "\r\x1b[K%s %s %s%s", mark, box, name, nl)
	}
	return b.String()
}
