package claude

// reeve runs the claude CLI only from here, so tests can stub it on PATH.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	MarketplaceName = "reeve"
	// MarketplaceRepo serves the plugin when reeve's install has no plugin
	// folder (go run, or a build that copied only the binary).
	MarketplaceRepo = "sebastian-struecker/reeve"
	PluginID        = "reeve@" + MarketplaceName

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

// EnsureMarketplace points claude's reeve marketplace at source, a folder or
// a GitHub repo; added reports whether it changed what claude had. Adding
// the name again moves it, for every repo that has the plugin installed.
func EnsureMarketplace(dir, source string) (bool, error) {
	out, err := run(dir, "plugin", "marketplace", "list", "--json")
	if err != nil {
		return false, err
	}
	current, err := marketplaceSource(out)
	if err != nil || sameSource(current, source) {
		return false, err
	}
	if _, err := run(dir, "plugin", "marketplace", "add", source); err != nil {
		return false, err
	}
	return true, nil
}

// marketplaceSource reads the output of claude plugin marketplace list
// --json: where the reeve marketplace comes from, or "" when claude doesn't
// know it.
func marketplaceSource(listJSON []byte) (string, error) {
	var list []struct {
		Name   string `json:"name"`
		Source string `json:"source"`
		Path   string `json:"path"`
		Repo   string `json:"repo"`
		URL    string `json:"url"`
	}
	if err := json.Unmarshal(listJSON, &list); err != nil {
		return "", fmt.Errorf("claude plugin marketplace list --json: unexpected output: %v", err)
	}
	for _, m := range list {
		if m.Name == MarketplaceName {
			return cmp.Or(m.Path, m.Repo, m.URL, m.Source, "unknown"), nil
		}
	}
	return "", nil
}

func sameSource(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	return a == b || filepath.IsAbs(a) && filepath.Clean(a) == filepath.Clean(b)
}

func Install(dir, scope string) error {
	_, err := run(dir, "plugin", "install", PluginID, "--scope", scope)
	return err
}

func Uninstall(dir, scope string) error {
	_, err := run(dir, "plugin", "uninstall", PluginID, "--scope", scope)
	return err
}
