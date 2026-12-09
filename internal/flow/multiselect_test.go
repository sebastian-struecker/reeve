package flow

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/provider"
)

func TestMultiSelect(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, keys string
		want       []bool
		wantErr    string
	}{
		{"Enter keeps every tick", "\n", []bool{true, true}, ""},
		{"space unticks the first", " \n", []bool{false, true}, ""},
		{"j moves down", "j \r", []bool{true, false}, ""},
		{"the down arrow moves down", "\x1b[B \n", []bool{true, false}, ""},
		{"up stops at the top", "kk \n", []bool{false, true}, ""},
		{"down stops at the bottom", "jjj \n", []bool{true, false}, ""},
		{"other keys do nothing", "x\x1b[C\n", []bool{true, true}, ""},
		{"end of input aborts", "", nil, "aborted: no answer to the plugin question"},
		{"Ctrl-C aborts", "\x03", nil, "aborted: interrupted"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ticked := []bool{true, true}
			var out bytes.Buffer
			err := multiSelect(strings.NewReader(tt.keys), &out, "Pick:", []*provider.Provider{{Name: "A"}, {Name: "B"}}, ticked)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr || !errors.Is(err, ErrAborted) {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(ticked, tt.want) {
				t.Errorf("ticked %v, %v; want %v", ticked, err, tt.want)
			}
		})
	}
}

// Nothing after Enter is read: the next prompt gets it.
func TestMultiSelectStopsAtEnter(t *testing.T) {
	t.Parallel()
	in := strings.NewReader("\nrest")
	if err := multiSelect(in, &bytes.Buffer{}, "Pick:", []*provider.Provider{{Name: "A"}}, []bool{true}); err != nil {
		t.Fatal(err)
	}
	if in.Len() != len("rest") {
		t.Errorf("%d bytes left", in.Len())
	}
}

func TestPickerDraw(t *testing.T) {
	t.Parallel()
	p := &picker{cursor: 1, ticked: []bool{true, false}}
	names := []string{"A", "B"}
	want := "\r\x1b[K  [x] A\n\r\x1b[K> [ ] B\n"
	if got := p.draw(names, "\n", false); got != want {
		t.Errorf("first:\ngot  %q\nwant %q", got, want)
	}
	if got := p.draw(names, "\r\n", true); !strings.HasPrefix(got, "\x1b[2A\r\x1b[K  [x] A\r\n") {
		t.Errorf("again: %q", got)
	}
}

func TestPickerPress(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name               string
		cursor             int
		key                byte
		wantCursor         int
		wantTicked         []bool
		wantDone, wantDraw bool
		wantErr            error
	}{
		{"space toggles", 1, ' ', 1, []bool{false, false, false}, false, true, nil},
		{"k moves up", 1, 'k', 0, []bool{false, true, false}, false, true, nil},
		{"k stops at the top", 0, 'k', 0, []bool{false, true, false}, false, true, nil},
		{"j moves down", 1, 'j', 2, []bool{false, true, false}, false, true, nil},
		{"j stops at the bottom", 2, 'j', 2, []bool{false, true, false}, false, true, nil},
		{"Enter confirms", 1, '\r', 1, []bool{false, true, false}, true, false, nil},
		{"a newline confirms", 1, '\n', 1, []bool{false, true, false}, true, false, nil},
		{"Ctrl-C aborts", 1, 0x03, 1, []bool{false, true, false}, false, false, ErrAborted},
		{"another key does nothing", 1, 'x', 1, []bool{false, true, false}, false, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := &picker{cursor: tc.cursor, ticked: []bool{false, true, false}}
			done, redraw, err := p.press(tc.key)
			if done != tc.wantDone || redraw != tc.wantDraw || !errors.Is(err, tc.wantErr) {
				t.Errorf("press(%q) = %v, %v, %v; want %v, %v, %v", tc.key, done, redraw, err, tc.wantDone, tc.wantDraw, tc.wantErr)
			}
			if p.cursor != tc.wantCursor || !slices.Equal(p.ticked, tc.wantTicked) {
				t.Errorf("press(%q) left cursor %d, ticked %v; want %d, %v", tc.key, p.cursor, p.ticked, tc.wantCursor, tc.wantTicked)
			}
		})
	}
}
