package state

import (
	"fmt"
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
	var many []Item
	var fortyShown []string
	for i := range 100 {
		f := fmt.Sprintf("src/feature_%03d/component_%03d.test.ts", i, i)
		many = append(many, Item{Kind: ItemTest, Part: f, Shown: f, Key: f})
		if i < 40 {
			fortyShown = append(fortyShown, "deleting test file "+f)
		}
	}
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
		{"too long to read in a prompt", "tip", many, nil, "", "what waits on fix/y (100 items) is too long"},
		{"many, but short enough", "tip", many[:40], nil, "approve on fix/y: " + strings.Join(fortyShown, "; "), ""},
		{"one long item", "tip", []Item{{Kind: ItemAsk, Shown: strings.Repeat("x", 3000), Key: "k"}}, nil, "",
			"what waits on fix/y (1 item) is too long to read in a prompt; the human approves it in their terminal: `reeve approve fix/y`"},
		{"control characters escaped", "tip", []Item{{Kind: ItemTest, Shown: "a\nb_test.go", Key: "k"}}, nil, `approve on fix/y: deleting test file a\x0ab_test.go`, ""},
		{"bidi overrides escaped", "tip", []Item{{Kind: ItemSecret, Shown: "a\u202eog.txt", Key: "k"}}, nil, `approve on fix/y: possible secret a\u202eog.txt (a false positive)`, ""},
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

func TestSessionTicketMatches(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	tk := SessionTicket{ID: "abc", Session: "claude/s1", Command: "reeve approve --in-session x", Until: now.Add(TicketTTL)}
	for _, tc := range []struct {
		name, session, command string
		at                     time.Time
		want                   bool
	}{
		{"the call it names", "claude/s1", "reeve approve --in-session x", now, true},
		{"with spaces around it", "claude/s1", " reeve approve --in-session x\n", now, true},
		{"another session", "claude/s2", "reeve approve --in-session x", now, false},
		{"another command", "claude/s1", "sh -c 'reeve approve --in-session x'", now, false},
		{"too late", "claude/s1", "reeve approve --in-session x", now.Add(TicketTTL), false},
	} {
		if got := tk.Matches(tc.session, tc.command, tc.at); got != tc.want {
			t.Errorf("%s: got %v", tc.name, got)
		}
	}
	if (SessionTicket{}).Matches("", "", now) {
		t.Error("no ticket matches nothing")
	}
}

func TestSessionTicketFile(t *testing.T) {
	testenv.Integration(t) // the file system
	t.Parallel()
	w := &WorkDir{Dir: t.TempDir()}
	tk := SessionTicket{ID: "abc", Session: "s1", Command: "c", Until: time.Date(2026, 12, 12, 11, 0, 0, 0, time.UTC)}
	if err := w.SaveSessionTicket("fix/y", tk); err != nil {
		t.Fatal(err)
	}
	if got, err := w.LoadSessionTicket("fix/y"); err != nil || got != tk {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := w.DropSessionTicket("fix/y"); err != nil {
		t.Fatal(err)
	}
	if got, err := w.LoadSessionTicket("fix/y"); err != nil || got.ID != "" {
		t.Fatalf("dropped: %+v, %v", got, err)
	}
}

func TestWithWaiting(t *testing.T) {
	t.Parallel()
	a, b := Item{Kind: ItemAsk, Key: "a"}, TestItem("b_test.go", []byte("b"))
	for _, tc := range []struct {
		name string
		p    Pending
		want []Item
	}{
		{"nothing waits", Pending{}, []Item{b}},
		{"waits at the tip", Pending{Head: "t1", Items: []Item{a}}, []Item{a, b}},
		{"left at another commit", Pending{Head: "t0", Items: []Item{a}}, []Item{b}},
		{"already waits", Pending{Head: "t1", Items: []Item{a, b}}, []Item{a, b}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := WithWaiting(tc.p, "t1", []Item{b})
			if got.Head != "t1" || !slices.Equal(got.Items, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// The cap is on the command's bytes: at it the session asks, past it not.
func TestDecideSessionAskCap(t *testing.T) {
	t.Parallel()
	ask := func(n int) (SessionAsk, string) {
		return DecideSessionAsk("b", "tip", Pending{Head: "tip", Items: []Item{{Kind: ItemAsk, Shown: strings.Repeat("x", n), Key: "k"}}}, nil)
	}
	a, _ := ask(1)
	fixed := len(a.Command) - 1 // the command without the item's text
	if a, why := ask(maxSessionCommand - fixed); len(a.Command) != maxSessionCommand || why != "" {
		t.Errorf("at the cap: %d bytes, %q", len(a.Command), why)
	}
	if a, why := ask(maxSessionCommand - fixed + 1); a.Command != "" || why == "" {
		t.Errorf("past the cap: %d bytes, %q", len(a.Command), why)
	}
}
