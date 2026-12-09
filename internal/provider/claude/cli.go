package claude

// reeve runs the claude CLI only from here, so tests can stub it on PATH.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

const (
	MarketplaceName   = "reeve"
	MarketplaceSource = "sebastian-struecker/reeve"
	PluginID          = "reeve@" + MarketplaceName

	// LocalScope enables the plugin for one clone only.
	LocalScope    = "local"
	SettingsLocal = ".claude/settings.local.json"
)

// run returns claude's stdout; on failure the error carries its output.
func run(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("claude", args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, runError(args, stdout.String(), stderr.String(), err)
	}
	return stdout.Bytes(), nil
}

// runError names the call and carries claude's own words, stderr first.
func runError(args []string, stdout, stderr string, err error) error {
	msg := strings.TrimSpace(stderr)
	if out := strings.TrimSpace(stdout); out != "" {
		msg = strings.TrimSpace(msg + "\n" + out)
	}
	if msg != "" {
		return fmt.Errorf("claude %s: %s (%w)", strings.Join(args, " "), msg, err)
	}
	return fmt.Errorf("claude %s: %w", strings.Join(args, " "), err)
}

// EnsureMarketplace skips a marketplace of that name claude already knows.
func EnsureMarketplace(dir string) (bool, error) {
	out, err := run(dir, "plugin", "marketplace", "list", "--json")
	if err != nil {
		return false, err
	}
	known, err := hasMarketplace(out)
	if err != nil || known {
		return false, err
	}
	if _, err := run(dir, "plugin", "marketplace", "add", MarketplaceSource); err != nil {
		return false, err
	}
	return true, nil
}

// hasMarketplace reads the output of claude plugin marketplace list --json.
func hasMarketplace(listJSON []byte) (bool, error) {
	var list []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(listJSON, &list); err != nil {
		return false, fmt.Errorf("claude plugin marketplace list --json: unexpected output: %v", err)
	}
	for _, m := range list {
		if m.Name == MarketplaceName {
			return true, nil
		}
	}
	return false, nil
}

func Install(dir, scope string) error {
	_, err := run(dir, "plugin", "install", PluginID, "--scope", scope)
	return err
}

func Uninstall(dir, scope string) error {
	_, err := run(dir, "plugin", "uninstall", PluginID, "--scope", scope)
	return err
}
