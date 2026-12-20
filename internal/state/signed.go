package state

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Signed approvals: an approver service outside the agent's reach holds an
// ed25519 private key, and main's approvers: list its public key. The service
// signs a statement naming the items it approves; reeve checks the signature
// over the exact bytes it received, then reads them.

// signedContext comes before the statement in what is signed, so a
// signature made for anything else never reads as an approval.
const signedContext = "reeve-approval-v1"

// StatementVersion is the statement format this reeve reads.
const StatementVersion = 1

// Statement is what an approver signs: the items it approves on a branch,
// by their full keys and the words reeve shows for them. Head and ID are for
// the human reading it; an approval holds for the items' content, as one
// made in the terminal does, so it survives a rebase.
type Statement struct {
	V       int          `json:"v"`
	Branch  string       `json:"branch"`
	Head    string       `json:"head,omitempty"`
	ID      string       `json:"id,omitempty"`
	Items   []SignedItem `json:"items"`
	Issued  string       `json:"issued,omitempty"` // RFC 3339
	Expires string       `json:"expires"`          // RFC 3339; checked when reeve approve --signed keeps it
}

type SignedItem struct {
	Key     string `json:"key"`
	Summary string `json:"summary"`
}

// Envelope is a signed statement as the service hands it over. Statement is
// the exact bytes signed, as a JSON string; Signer is the approver's name,
// for a human only: the key that verifies names the approver.
type Envelope struct {
	Statement string `json:"statement"`
	Sig       string `json:"sig"` // base64 of the ed25519 signature
	Signer    string `json:"signer,omitempty"`
}

// Signer is one of main's approvers.
type Signer struct {
	Name string
	Key  ed25519.PublicKey
}

func signedMessage(statement []byte) []byte {
	return append([]byte(signedContext+"\x00"), statement...)
}

// Sign signs statement with key.
func Sign(key ed25519.PrivateKey, statement []byte, signer string) Envelope {
	sig := ed25519.Sign(key, signedMessage(statement))
	return Envelope{Statement: string(statement), Sig: base64.StdEncoding.EncodeToString(sig), Signer: signer}
}

// OpenSigned checks env's signature against keys and reads its statement; it
// returns the name of the approver whose key verified it. It doesn't check
// the expiry: Verify does, once, when the approval is kept.
func OpenSigned(env Envelope, keys []Signer) (Statement, string, error) {
	sig, err := base64.StdEncoding.DecodeString(env.Sig)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Statement{}, "", errors.New("the signature isn't an ed25519 signature in base64")
	}
	msg := signedMessage([]byte(env.Statement))
	signer := ""
	for _, k := range keys {
		if len(k.Key) == ed25519.PublicKeySize && ed25519.Verify(k.Key, msg, sig) {
			signer = k.Name
			break
		}
	}
	if signer == "" {
		return Statement{}, "", errors.New("no approver on main signed this")
	}
	st, err := parseStatement([]byte(env.Statement))
	return st, signer, err
}

// Verify is OpenSigned, and the statement must not have expired at now.
func Verify(env Envelope, keys []Signer, now time.Time) (Statement, string, error) {
	st, signer, err := OpenSigned(env, keys)
	if err != nil {
		return Statement{}, "", err
	}
	exp, err := time.Parse(time.RFC3339, st.Expires)
	if err != nil {
		return Statement{}, "", fmt.Errorf("expires %q isn't an RFC 3339 time", st.Expires)
	}
	if !now.Before(exp) {
		return Statement{}, "", fmt.Errorf("the approval expired at %s", st.Expires)
	}
	return st, signer, nil
}

func parseStatement(b []byte) (Statement, error) {
	var st Statement
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&st); err != nil {
		return Statement{}, fmt.Errorf("the signed statement doesn't read: %w", err)
	}
	switch {
	case st.V != StatementVersion:
		return Statement{}, fmt.Errorf("the signed statement is version %d; this reeve reads version %d", st.V, StatementVersion)
	case st.Branch == "" || len(st.Items) == 0:
		return Statement{}, errors.New("the signed statement names no branch or no item")
	}
	return st, nil
}

// ParsePublicKey reads an approver's key: an OpenSSH line (ssh-ed25519
// AAAA… [comment]) or ed25519:<base64 of the 32-byte key>.
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	f := strings.Fields(s)
	switch {
	case len(f) >= 2 && f[0] == "ssh-ed25519":
		return sshPublicKey(f[1])
	case len(f) == 1 && strings.HasPrefix(f[0], "ed25519:"):
		b, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(f[0], "ed25519:"))
		if err != nil || len(b) != ed25519.PublicKeySize {
			return nil, errors.New("ed25519: must be followed by the 32-byte key in base64")
		}
		return ed25519.PublicKey(b), nil
	}
	return nil, errors.New("not an ed25519 key: write ssh-ed25519 AAAA… or ed25519:<base64>")
}

// sshPublicKey reads the base64 blob of an OpenSSH ed25519 public key: the
// type name, then the key, each with a 4-byte length.
func sshPublicKey(b64 string) (ed25519.PublicKey, error) {
	blob, err := base64.StdEncoding.DecodeString(b64)
	bad := errors.New("the ssh-ed25519 key doesn't read")
	if err != nil {
		return nil, bad
	}
	var parts [][]byte
	for len(blob) >= 4 && len(parts) < 2 {
		n := binary.BigEndian.Uint32(blob)
		if uint64(len(blob)-4) < uint64(n) {
			return nil, bad
		}
		parts, blob = append(parts, blob[4:4+n]), blob[4+n:]
	}
	if len(parts) != 2 || len(blob) != 0 || string(parts[0]) != "ssh-ed25519" || len(parts[1]) != ed25519.PublicKeySize {
		return nil, bad
	}
	return ed25519.PublicKey(parts[1]), nil
}

// ParsePrivateKey reads an approver's private key file: base64 of the
// 32-byte seed or of the 64-byte key, optionally after ed25519:.
func ParsePrivateKey(data []byte) (ed25519.PrivateKey, error) {
	s := strings.TrimPrefix(strings.TrimSpace(string(data)), "ed25519:")
	b, err := base64.StdEncoding.DecodeString(s)
	switch {
	case err != nil:
		return nil, errors.New("the key file isn't base64 (of an ed25519 seed or private key)")
	case len(b) == ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(b), nil
	case len(b) == ed25519.PrivateKeySize:
		return ed25519.PrivateKey(b), nil
	}
	return nil, fmt.Errorf("the key file holds %d bytes; an ed25519 seed has 32, a private key 64", len(b))
}

// PublicKeyText is the approvers: line for key.
func PublicKeyText(key ed25519.PublicKey) string {
	return "ed25519:" + base64.StdEncoding.EncodeToString(key)
}
