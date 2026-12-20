package done

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// approveSigned is reeve approve --signed: it keeps an approval an approver
// on main signed, for the items its statement names. It needs no terminal,
// as the signature, not the caller, is what approves; reeve done and the
// hooks check it again on every read (state.Trusted).
func approveSigned(o ApproveOptions) (int, error) {
	if o.InSession || len(o.TestDeletes) > 0 {
		return ExitFail, errors.New("--signed goes alone, without --in-session or --test-delete")
	}
	env, err := readEnvelope(o)
	if err != nil {
		return ExitFail, err
	}
	if o.Branch == "" {
		o.Branch = claimedBranch(env)
	}
	t, err := approveTarget(o)
	if err != nil {
		return ExitFail, err
	}
	st, signer, err := verifySigned(t, env, o)
	if err != nil {
		return ExitFail, err
	}
	return keepSigned(o, t, st, env, signer)
}

// readEnvelope reads the envelope from the file o.Signed names, - for stdin.
func readEnvelope(o ApproveOptions) (state.Envelope, error) {
	var data []byte
	var err error
	if o.Signed == "-" {
		data, err = io.ReadAll(o.Stdin)
	} else {
		name := o.Signed
		if !filepath.IsAbs(name) {
			name = filepath.Join(o.Dir, name)
		}
		data, err = os.ReadFile(name)
	}
	if err != nil {
		return state.Envelope{}, err
	}
	var env state.Envelope
	if err := json.Unmarshal(data, &env); err != nil || env.Statement == "" || env.Sig == "" {
		return state.Envelope{}, errors.New("--signed takes an envelope: {\"statement\": …, \"sig\": …}, as reeve approval sign prints it")
	}
	return env, nil
}

// claimedBranch is the branch the statement names, unverified: only to
// find the branch when none is named; Verify checks it.
func claimedBranch(env state.Envelope) string {
	var st state.Statement
	_ = json.Unmarshal([]byte(env.Statement), &st)
	return st.Branch
}

// verifySigned checks the envelope against main's approvers, now.
func verifySigned(t target, env state.Envelope, o ApproveOptions) (state.Statement, string, error) {
	settings, err := config.Load(t.root)
	if err != nil {
		return state.Statement{}, "", err
	}
	keys := settings.Signers()
	if len(keys) == 0 {
		return state.Statement{}, "", errors.New("main lists no approvers:, so no signature approves")
	}
	st, signer, err := state.Verify(env, keys, o.Now())
	if err != nil {
		return state.Statement{}, "", err
	}
	if st.Branch != t.branch {
		return state.Statement{}, "", fmt.Errorf("this approval is for %s, not %s", st.Branch, t.branch)
	}
	return st, signer, nil
}

// keepSigned keeps an approval for each signed item no approval holds for
// yet, but for one only the terminal approves.
func keepSigned(o ApproveOptions, t target, st state.Statement, env state.Envelope, signer string) (int, error) {
	approved, err := t.work.LoadApprovals(t.branch)
	if err != nil {
		return ExitFail, err
	}
	p, err := t.work.LoadPending(t.branch)
	if err != nil {
		return ExitFail, err
	}
	keep, terminal := signedItems(st, p.Items)
	for _, it := range terminal {
		fmt.Fprintf(o.Stdout, "Not kept: %s; only the human approves it, in their terminal: `reeve approve %s`.\n", textx.PrintableLine(it.Part), t.branch)
	}
	keep = state.Unapproved(keep, countedHere(t, approved))
	if len(keep) == 0 {
		fmt.Fprintf(o.Stdout, "Nothing new to approve on %s.\n", t.branch)
		return ExitOK, nil
	}
	if err := t.work.SaveApprovals(t.branch, state.WithSigned(approved, st, env, keep, o.Now().Format("2006-01-02 15:04"))); err != nil {
		return ExitFail, err
	}
	fmt.Fprintf(o.Stdout, "Approved %d %s signed by %s. The next reeve done on %s pushes if all else passes.\n",
		len(keep), textx.Plural(len(keep), "item", "items"), signer, t.branch)
	return ExitOK, nil
}

// signedItems are the statement's items, as what waits shows them where it
// has them; terminal are those only the terminal approves.
func signedItems(st state.Statement, waiting []state.Item) (keep, terminal []state.Item) {
	for _, s := range st.Items {
		it := state.Item{Key: s.Key, Part: s.Summary, Shown: s.Summary, Summary: s.Summary, Signable: true}
		for _, w := range waiting {
			if w.Key == s.Key {
				it = w
			}
		}
		if !it.Signable {
			terminal = append(terminal, it)
			continue
		}
		keep = append(keep, it)
	}
	return keep, terminal
}

// countedHere are the approvals reeve approve counts in deciding what
// still waits: a signed one needs a key main lists here. reeve done also
// needs main to be the remote's before it counts one.
func countedHere(t target, approved []state.Approval) []state.Approval {
	if !state.HasSigned(approved) {
		return approved
	}
	var keys []state.Signer
	if settings, err := config.Load(t.root); err == nil {
		keys = settings.Signers()
	}
	return state.Trusted(approved, t.branch, keys, true)
}
