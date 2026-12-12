package done

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: git, for main's config and the branch's tip, and the files under
// .git/reeve/ the hook writes and reeve approve --in-session reads.
func TestApproveInSession(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	for _, tc := range []struct {
		name   string
		cfg    string
		items  []state.Item
		ticket bool
		id     string // "" is the session ask's
		want   string // part of the error; "" approves
	}{
		{"with the hook's ticket", "approvals: session\n", allItems(nil, []string{"a_test.go"}, nil), true, "", ""},
		{"without a ticket", "approvals: session\n", allItems(nil, []string{"a_test.go"}, nil), false, "", "wasn't asked about this in the session"},
		{"another id", "approvals: session\n", allItems(nil, []string{"a_test.go"}, nil), true, "0000", "isn't what waits on feature/x now"},
		{"approvals: ask on main", "", allItems(nil, []string{"a_test.go"}, nil), true, "", "approvals on main isn't session"},
		{"a change only the terminal approves", "approvals: session\n", []state.Item{{Kind: state.ItemAsk, Part: "the change to Makefile", Key: "k", Terminal: true}}, true, "", "only the human approves, in their terminal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := session(t, config.VersionLine()+tc.cfg+"reviewers: []\n")
			w := mustWork(t, dir)
			tip := testenv.Git(t, dir, "rev-parse", "HEAD")
			p := state.Pending{Head: tip, Items: tc.items}
			if err := w.SavePending("feature/x", p); err != nil {
				t.Fatal(err)
			}
			a, _ := state.DecideSessionAsk("feature/x", tip, p, nil)
			clock := newFakeClock()
			if tc.ticket {
				if err := w.SaveSessionTicket("feature/x", state.SessionTicket{ID: a.ID, Until: clock.now().Add(time.Hour)}); err != nil {
					t.Fatal(err)
				}
			}
			id := a.ID
			if tc.id != "" {
				id = tc.id
			}
			var out bytes.Buffer
			code, err := Approve(ApproveOptions{Dir: dir, InSession: true, ID: id, What: a.Summary, Stdout: &out, Now: clock.now})
			got, _ := w.LoadApprovals("feature/x")
			if tc.want != "" {
				if code != ExitFail || err == nil || !strings.Contains(err.Error(), tc.want) || got != nil {
					t.Fatalf("want %q: %d, %v, %+v", tc.want, code, err, got)
				}
				return
			}
			if code != ExitOK || err != nil || len(got) != 1 || got[0].Via != state.ViaSession || !strings.Contains(out.String(), "Approved 1 item in the session") {
				t.Fatalf("%d, %v, %+v\n%s", code, err, got, out.String())
			}
			// The ticket is gone: a second run approves nothing more.
			if _, err := Approve(ApproveOptions{Dir: dir, InSession: true, ID: id, What: a.Summary, Stdout: &out, Now: clock.now}); err == nil || errors.Is(err, errNoTicket) {
				t.Fatalf("again: %v", err)
			}
		})
	}
}
