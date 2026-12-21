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

// Pending is reeve pending: it reads, never writes, so anyone may run it.
func Pending(o PendingOptions) error {
	v, tip, err := pendingView(o)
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
	_, err = fmt.Fprint(o.Stdout, pendingText(v, tip))
	return err
}

func pendingView(o PendingOptions) (state.PendingView, string, error) {
	t, err := approveTarget(ApproveOptions{Dir: o.Dir, Branch: o.Branch})
	if err != nil {
		return state.PendingView{}, "", err
	}
	p, err := t.work.LoadPending(t.branch)
	if err != nil {
		return state.PendingView{}, "", err
	}
	approved, err := t.work.LoadApprovals(t.branch)
	if err != nil {
		return state.PendingView{}, "", err
	}
	p.Items = state.Unapproved(p.Items, countedHere(t, approved))
	return decidePendingView(t.branch, t.tip, p), t.tip, nil
}

func decidePendingView(branch, tip string, p state.Pending) state.PendingView {
	if len(p.Items) == 0 {
		return state.PendingView{Branch: branch, Current: true, Items: []state.Item{}}
	}
	return state.PendingView{Branch: branch, Head: p.Head, Current: p.Head == tip, ID: state.WaitID(branch, p.Items), Items: p.Items}
}

// pendingText is reeve pending for a human.
func pendingText(v state.PendingView, tip string) string {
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
		s += fmt.Sprintf("\nThe branch is at %s now; the next reeve done there says what waits.\n", short(tip))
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
