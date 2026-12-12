package done

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: git, for main's config and the branch's tip, and the files under
// .git/reeve/. reeve approve --in-session checks that it names what waits,
// and keeps nothing: the hook keeps the approval after the human allowed it.
func TestApproveInSession(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	tests := allItems(nil, []string{"a_test.go"}, nil)
	for _, tc := range []struct {
		name  string
		cfg   string
		items []state.Item
		id    string // "" is the session ask's
		want  string // part of the error; "" passes
	}{
		{"what waits", "approvals: session\n", tests, "", ""},
		{"another id", "approvals: session\n", tests, "0000", "isn't what waits on feature/x now; run exactly: reeve approve --in-session"},
		{"approvals: ask on main", "", tests, "", "approvals on main isn't session"},
		{"a change only the terminal approves", "approvals: session\n", []state.Item{{Kind: state.ItemAsk, Part: "the change to Makefile", Key: "k", Terminal: true}}, "", "only the human approves, in their terminal"},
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
			if tc.id != "" {
				a.ID = tc.id
			}
			var out bytes.Buffer
			code, err := Approve(ApproveOptions{Dir: dir, InSession: true, ID: a.ID, What: a.Summary, Stdout: &out, Now: newFakeClock().now})
			if got, _ := w.LoadApprovals("feature/x"); got != nil {
				t.Fatalf("the command kept %+v", got)
			}
			if tc.want == "" {
				if code != ExitOK || err != nil || !strings.Contains(out.String(), "reeve's hook keeps this approval if the human allowed this command") {
					t.Fatalf("%d, %v\n%s", code, err, out.String())
				}
				return
			}
			if code != ExitFail || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q: %d, %v", tc.want, code, err)
			}
		})
	}
}
