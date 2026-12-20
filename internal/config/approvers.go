package config

import (
	"fmt"
	"slices"

	"github.com/sebastian-struecker/reeve/internal/state"
)

// Approver is a service, outside the agent's reach, whose ed25519 signature
// approves what waits on a branch. Key is its public key: an OpenSSH line
// (ssh-ed25519 AAAA…) or ed25519:<base64>.
type Approver struct {
	Name string `yaml:"name"`
	Key  string `yaml:"key"`
}

// checkApprovers: each approver has a name of its own and a key that reads.
func checkApprovers(as []Approver) error {
	var names []string
	for i, a := range as {
		if a.Name == "" {
			return fmt.Errorf("approvers[%d]: name is missing", i)
		}
		if slices.Contains(names, a.Name) {
			return fmt.Errorf("approvers: %q is listed twice", a.Name)
		}
		names = append(names, a.Name)
		if _, err := state.ParsePublicKey(a.Key); err != nil {
			return fmt.Errorf("approvers: %s: key: %w", a.Name, err)
		}
	}
	return nil
}

// Signers are the approvers' keys, for checking a signature; a key that
// doesn't read is left out (validation refuses it).
func (c *Config) Signers() []state.Signer {
	var out []state.Signer
	for _, a := range c.Approvers {
		if k, err := state.ParsePublicKey(a.Key); err == nil {
			out = append(out, state.Signer{Name: a.Name, Key: k})
		}
	}
	return out
}
