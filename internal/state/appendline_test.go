package state

import "testing"

func TestHalfCut(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		b     string
		limit int
		want  int
	}{
		{"fits in half: nothing cut", "ab\ncd\n", 20, 0},
		{"moves on to the next line", "aaaa\nbbbb\ncccc\n", 12, 10},
		{"a cut at a line's start drops that line too", "aaaa\nbbbb\n", 10, 10},
		{"no newline after the cut: it stays", "aaaa\nbbbbbb", 8, 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := halfCut([]byte(tt.b), tt.limit); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
