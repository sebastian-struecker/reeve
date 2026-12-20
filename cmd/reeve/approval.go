package main

import (
	"crypto/ed25519"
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
	commands["approval"] = command{"for an approver service: reeve approval sign --key <file> < pending.json, reeve approval public --key <file>", runApproval}
}

func runPending(_ host, dir string, args []string, stdout, stderr io.Writer) int {
	const use = "usage: reeve pending [--json] [branch]"
	fs := newFlags("pending", stderr)
	asJSON := fs.Bool("json", false, "print it as JSON, with the statement an approver signs")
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

const approvalUse = "usage: reeve approval sign --key <file> [--expires 24h] [--name <approver>] < pending.json\n       reeve approval public --key <file>"

// runApproval is the approver service's side, so the statement's format
// lives in one codebase. It reads a private key, so it is never meant to
// run where the agent is.
func runApproval(h host, dir string, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || (args[0] != "sign" && args[0] != "public") {
		if len(args) == 1 && isHelp(args[0]) {
			fmt.Fprintln(stdout, approvalUse)
			return exitOK
		}
		return usageErr(stderr, "approval", approvalUse)
	}
	fs := newFlags("approval "+args[0], stderr)
	keyFile := fs.String("key", "", "the approver's ed25519 private key: base64 of its 32-byte seed (or 64-byte key)")
	expires := fs.Duration("expires", 24*time.Hour, "with sign: how long reeve approve --signed may keep it")
	name := fs.String("name", "", "with sign: the approver's name, for a human reading the envelope")
	if err := fs.Parse(args[1:]); err != nil {
		return parseExit(fs, err, stdout)
	}
	if fs.NArg() > 0 || *keyFile == "" || *expires <= 0 {
		return usageErr(stderr, "approval", approvalUse)
	}
	key, err := readKey(dir, *keyFile)
	if err != nil {
		return fail(stderr, "approval", err)
	}
	if args[0] == "public" {
		fmt.Fprintln(stdout, state.PublicKeyText(key.Public().(ed25519.PublicKey)))
		return exitOK
	}
	return signStdin(h, key, *expires, *name, stdout, stderr)
}

func readKey(dir, name string) (ed25519.PrivateKey, error) {
	if !filepath.IsAbs(name) {
		name = filepath.Join(dir, name)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return state.ParsePrivateKey(data)
}

// signStdin signs the statement on stdin and prints the envelope for
// reeve approve --signed.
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
