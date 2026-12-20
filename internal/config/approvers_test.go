package config

import (
	"strings"
	"testing"
)

// The 32-byte key 0x01…0x20, written both ways reeve reads.
const (
	edKey  = "ed25519:AQIDBAUGBwgJCgsMDQ4PEBESExQVFhcYGRobHB0eHyA="
	sshKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8g approver@homeserver"
)

func TestParseApprovers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, yaml string
		err        string // "" parses
	}{
		{"an ed25519: key", "approvers:\n  - name: homeserver\n    key: " + edKey + "\n", ""},
		{"an OpenSSH key", "approvers:\n  - name: homeserver\n    key: " + sshKey + "\n", ""},
		{"two", "approvers:\n  - {name: a, key: " + edKey + "}\n  - {name: b, key: '" + sshKey + "'}\n", ""},
		{"no name", "approvers:\n  - key: " + edKey + "\n", "approvers[0]: name is missing"},
		{"a name twice", "approvers:\n  - {name: a, key: " + edKey + "}\n  - {name: a, key: " + edKey + "}\n", `"a" is listed twice`},
		{"a key that doesn't read", "approvers:\n  - {name: a, key: ed25519:AAAA}\n", "approvers: a: key:"},
		{"an RSA key", "approvers:\n  - {name: a, key: ssh-rsa AAAAB3NzaC1yc2E}\n", "not an ed25519 key"},
		{"an unknown key", "approvers:\n  - {name: a, key: " + edKey + ", url: x}\n", `unknown key "approvers[0].url"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, err := ParseConfig(ConfigPath, []byte(VersionLine()+tc.yaml))
			if tc.err == "" {
				if err != nil || len(c.Signers()) != len(c.Approvers) || len(c.Approvers) == 0 {
					t.Fatalf("ParseConfig: %v; signers %v", err, c.Signers())
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("err %v, want %q", err, tc.err)
			}
		})
	}
}

func TestSignersKeepTheNames(t *testing.T) {
	t.Parallel()
	c := Config{Approvers: []Approver{{Name: "homeserver", Key: edKey}, {Name: "bad", Key: "x"}}}
	s := c.Signers()
	if len(s) != 1 || s[0].Name != "homeserver" || s[0].Key[0] != 1 || s[0].Key[31] != 32 {
		t.Fatalf("Signers = %v", s)
	}
}
