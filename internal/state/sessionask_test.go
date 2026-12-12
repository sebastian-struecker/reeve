package state

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestDecideSessionAsk(t *testing.T) {
	t.Parallel()
	test := Item{Kind: ItemTest, Part: "a_test.go", Shown: "a_test.go", Key: "kt"}
	secret := Item{Kind: ItemSecret, Part: "k.go", Shown: "k.go:3: aws", Key: "ks"}
	line := Item{Kind: ItemAsk, Part: "the change to commands.test", Shown: "commands.test: go test ./... dropped", Key: "ka"}
	makefile := Item{Kind: ItemAsk, Part: "the change to Makefile", Shown: "Makefile changed", Key: "km", Terminal: true}
	for _, tc := range []struct {
		name     string
		head     string
		items    []Item
		approved []Approval
		summary  string // "" when there is no ask
		why      string
	}{
		{"a test file", "tip", []Item{test}, nil, "approve on fix/y: deleting test file a_test.go", ""},
		{"each kind, in order", "tip", []Item{line, test, secret}, nil,
			"approve on fix/y: commands.test: go test ./... dropped; deleting test file a_test.go; possible secret k.go:3: aws (a false positive)", ""},
		{"approved items left out", "tip", []Item{test, secret}, []Approval{{Key: "kt"}}, "approve on fix/y: possible secret k.go:3: aws (a false positive)", ""},
		{"nothing waits", "tip", []Item{test}, []Approval{{Key: "kt"}}, "", "nothing on fix/y waits"},
		{"a stale pending file", "old", []Item{test}, nil, "", "run reeve done again"},
		{"a change only the terminal approves", "tip", []Item{test, makefile}, nil, "", "the change to Makefile only the human approves, in their terminal: `reeve approve fix/y`"},
		{"control characters escaped", "tip", []Item{{Kind: ItemTest, Shown: "a\nb_test.go", Key: "k"}}, nil, `approve on fix/y: deleting test file a\x0ab_test.go`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, why := DecideSessionAsk("fix/y", "tip", Pending{Head: tc.head, Items: tc.items}, tc.approved)
			if a.Summary != tc.summary || (tc.why == "") != (why == "") || !strings.Contains(why, tc.why) {
				t.Fatalf("got %+v, %q", a, why)
			}
			if tc.summary != "" && a.Command != "reeve approve --in-session --id "+a.ID+" --what '"+tc.summary+"' fix/y" {
				t.Fatalf("command %q", a.Command)
			}
		})
	}
}

// The id holds for exactly what waits: another item, or another branch, is another id.
func TestSessionAskID(t *testing.T) {
	t.Parallel()
	one := []Item{{Kind: ItemTest, Shown: "a_test.go", Key: "k1"}}
	two := append([]Item{{Kind: ItemTest, Shown: "b_test.go", Key: "k2"}}, one...)
	id := func(branch string, items []Item) string {
		a, _ := DecideSessionAsk(branch, "h", Pending{Head: "h", Items: items}, nil)
		return a.ID
	}
	a := id("x", one)
	if id("x", slices.Clone(one)) != a || id("x", two) == a || id("y", one) == a || len(a) != 12 {
		t.Fatal("ids don't follow what waits")
	}
}

func TestTakeSessionTicket(t *testing.T) {
	testenv.Integration(t) // the file system
	t.Parallel()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		id   string
		at   time.Time
		want bool
	}{
		{"its id, in time", "abc", now, true},
		{"another id", "xyz", now, false},
		{"too late", "abc", now.Add(TicketTTL), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := &WorkDir{Dir: t.TempDir()}
			if err := w.SaveSessionTicket("fix/y", SessionTicket{ID: "abc", Until: now.Add(TicketTTL)}); err != nil {
				t.Fatal(err)
			}
			if ok, err := w.TakeSessionTicket("fix/y", tc.id, tc.at); ok != tc.want || err != nil {
				t.Fatalf("got %v, %v", ok, err)
			}
			if ok, err := w.TakeSessionTicket("fix/y", "abc", now); ok || err != nil {
				t.Fatalf("a ticket is taken once: got %v, %v", ok, err)
			}
		})
	}
}
