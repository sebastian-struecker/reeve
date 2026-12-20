package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sebastian-struecker/reeve/internal/done"
	"github.com/sebastian-struecker/reeve/internal/state"
)

func init() {
	commands["pending"] = command{"print what a session's reeve done left waiting for approval: reeve pending [--json] [branch]", runPending}
	commands["approval"] = command{"for an approver service: reeve approval sign --key <file> < pending.json, reeve approval key <file>", runApproval}
}

func runPending(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	const use = "usage: reeve pending [--json] [branch]"
	fs := newFlags("pending", stderr)
	asJSON := fs.Bool("json", false, "print it as JSON, for reeve approval sign")
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 1 {
		return usageErr(stderr, "pending", use)
	}
	if err := done.Pending(done.PendingOptions{Dir: dir, Branch: fs.Arg(0), JSON: *asJSON, Stdout: stdout}); err != nil {
		return fail(stderr, "pending", err)
	}
	return exitOK
}

const approvalUse = "usage: reeve approval sign --key <file> [--expires 24h] [--name <approver>] < pending.json\n       reeve approval key [--name <approver>] <file>"

// runApproval is the approver service's side, so the statement's format
// lives in one codebase. It reads a private key, so it is never meant to
// run where the agent is.
func runApproval(h host, dir string, args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) > 0 && args[0] == "sign":
		return approvalSign(h, dir, args[1:], stdout, stderr)
	case len(args) > 0 && args[0] == "key":
		return approvalKey(dir, args[1:], stdout, stderr)
	case len(args) == 1 && isHelp(args[0]):
		fmt.Fprintln(stdout, approvalUse)
		return exitOK
	}
	return usageErr(stderr, "approval", approvalUse)
}

func approvalSign(h host, dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("approval sign", stderr)
	keyFile := fs.String("key", "", "the approver's key file, as reeve approval key writes it")
	expires := fs.Duration("expires", 24*time.Hour, "how long reeve approve --signed may keep it")
	name := fs.String("name", "", "the approver's name, for a human reading the envelope")
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 || *keyFile == "" || *expires <= 0 {
		return usageErr(stderr, "approval", approvalUse)
	}
	key, err := readKey(dir, *keyFile)
	if err != nil {
		return fail(stderr, "approval", err)
	}
	return signStdin(h, key, *expires, *name, stdout, stderr)
}

// approvalKey writes a new key file, readable by its owner alone, and
// prints the lines for approvers: on main. It never overwrites a file.
func approvalKey(dir string, args []string, stdout, stderr io.Writer) int {
	fs := newFlags("approval key", stderr)
	name := fs.String("name", "approver", "the approver's name in approvers:")
	if err := fs.Parse(args); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() != 1 {
		return usageErr(stderr, "approval", approvalUse)
	}
	text, pub, err := state.NewKey(rand.Reader)
	if err != nil {
		return fail(stderr, "approval", err)
	}
	if err := writeNew(absIn(dir, fs.Arg(0)), text); err != nil {
		return fail(stderr, "approval", err)
	}
	fmt.Fprintf(stdout, "approvers:\n  - name: %s\n    key: %s\n", *name, state.PublicKeyText(pub))
	return exitOK
}

func writeNew(name, text string) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func absIn(dir, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(dir, name)
}

func readKey(dir, name string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(absIn(dir, name))
	if err != nil {
		return nil, err
	}
	return state.ParsePrivateKey(data)
}

// signStdin signs what reeve pending --json printed, on stdin, and prints
// the envelope for reeve approve --signed.
func signStdin(h host, key ed25519.PrivateKey, ttl time.Duration, name string, stdout, stderr io.Writer) int {
	in, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fail(stderr, "approval", err)
	}
	st, err := state.StatementToSign(in, h.now(), ttl)
	if err != nil {
		return fail(stderr, "approval", err)
	}
	out, err := json.Marshal(state.Sign(key, st, name))
	if err != nil {
		return fail(stderr, "approval", err)
	}
	fmt.Fprintf(stdout, "%s\n", out)
	return exitOK
}
