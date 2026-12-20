package done

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

type PendingOptions struct {
	Dir    string
	Branch string // "" is the current branch
	JSON   bool
	Stdout io.Writer
}

// PendingView is reeve pending --json: what waits on Branch, as the last
// reeve done (or the test guard) left it, and the statement an approver
// signs for the items a signature may approve. A changed file a check runs
// carries its run parts (Item.Run), so the approver can show the diff.
// Head is the commit that reeve done checked, Tip the branch now; Current
// says they are the same.
type PendingView struct {
	Branch    string           `json:"branch"`
	Head      string           `json:"head,omitempty"`
	Tip       string           `json:"tip"`
	Current   bool             `json:"current"`
	ID        string           `json:"id,omitempty"`
	Items     []state.Item     `json:"items"`
	Statement *state.Statement `json:"statement,omitempty"`
}

// Pending is reeve pending: it reads, never writes, so anyone may run it.
func Pending(o PendingOptions) error {
	v, err := pendingView(o)
	if err != nil {
		return err
	}
	if o.JSON {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(o.Stdout, "%s\n", b)
		return err
	}
	_, err = fmt.Fprint(o.Stdout, pendingText(v))
	return err
}

func pendingView(o PendingOptions) (PendingView, error) {
	t, err := approveTarget(ApproveOptions{Dir: o.Dir, Branch: o.Branch})
	if err != nil {
		return PendingView{}, err
	}
	p, err := t.work.LoadPending(t.branch)
	if err != nil {
		return PendingView{}, err
	}
	approved, err := t.work.LoadApprovals(t.branch)
	if err != nil {
		return PendingView{}, err
	}
	p.Items = state.Unapproved(p.Items, countedHere(t, approved))
	return decidePendingView(t.branch, t.tip, p), nil
}

// decidePendingView: the statement covers only the signable items.
func decidePendingView(branch, tip string, p state.Pending) PendingView {
	v := PendingView{Branch: branch, Head: p.Head, Tip: tip, Current: p.Head == tip, Items: p.Items}
	if len(p.Items) == 0 {
		v.Head, v.Current, v.Items = "", true, []state.Item{}
		return v
	}
	v.ID = state.WaitID(branch, p.Items)
	if st := state.ToSign(branch, p); len(st.Items) > 0 {
		v.Statement = &st
	}
	return v
}

// pendingText is reeve pending for a human.
func pendingText(v PendingView) string {
	if len(v.Items) == 0 {
		return fmt.Sprintf("Nothing on %s waits for approval.\n", v.Branch)
	}
	s := fmt.Sprintf("What waits on %s at %s (id %s):\n%s", v.Branch, short(v.Head), v.ID, view(v.Items))
	var terminal []string
	for _, it := range v.Items {
		if !it.Signable {
			terminal = append(terminal, textx.PrintableLine(unsignablePart(it)))
		}
	}
	if len(terminal) > 0 {
		s += fmt.Sprintf("\nNo signature approves %s; the human runs `reeve approve %s` in their terminal.\n", strings.Join(terminal, ", "), v.Branch)
	}
	if !v.Current {
		s += fmt.Sprintf("\nThe branch is at %s now; the next reeve done there says what waits.\n", short(v.Tip))
	}
	return s
}

// unsignablePart names an item no signature approves, and why where reeve
// knows: "the change to Makefile (main's Makefile is over 64 KiB)".
func unsignablePart(it state.Item) string {
	if it.Unsignable == "" {
		return it.Part
	}
	return it.Part + " (" + it.Unsignable + ")"
}
