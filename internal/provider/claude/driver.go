package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/gitx"
)

type Driver struct{}

func (Driver) Decode(payload []byte) (*event.Call, error) { return ParseHook(payload) }

func (Driver) Encode(eventName string, r *event.Result) ([]byte, error) {
	return EncodeHook(eventName, r)
}

// CheckInstall refuses a tracked local settings file: the install would edit a committed file.
func (Driver) CheckInstall(root string) error {
	if gitx.Tracked(root, SettingsLocal) {
		return fmt.Errorf("%s is tracked by git, so enabling the plugin at local scope would edit a committed file (and could commit a local path); untrack it first: git rm --cached %s", SettingsLocal, SettingsLocal)
	}
	return nil
}

// Install reads the plugin from plugins, reeve's own folder, when its
// install has one: Claude Code loads a folder's plugin in place, so it
// follows each upgrade of reeve. Without one, it comes from the repo.
func (Driver) Install(root, plugins string) (string, error) {
	added, err := EnsureMarketplace(root, plugins)
	if err != nil {
		return keptText(added, plugins), err
	}
	return keptText(added, plugins), Install(root, LocalScope)
}

// keptText is what an undone install leaves: a marketplace reeve added or
// moved stays, since other repos use it.
func keptText(added bool, folder string) string {
	switch {
	case !added:
		return fmt.Sprintf("the %s marketplace stays as it was", MarketplaceName)
	case folder != "":
		return fmt.Sprintf("the %s marketplace now reads the plugin from %s, for every repo", MarketplaceName, folder)
	}
	return fmt.Sprintf("the %s marketplace stays registered with claude (other repos use it)", MarketplaceName)
}

// Uninstall runs claude only when the local settings mention the plugin.
func (Driver) Uninstall(root string) error {
	data, err := os.ReadFile(filepath.Join(root, SettingsLocal))
	if err != nil || !mentionsPlugin(data) {
		return nil
	}
	return Uninstall(root, LocalScope)
}

func mentionsPlugin(settings []byte) bool {
	return bytes.Contains(settings, []byte(`"`+PluginID+`"`))
}

var settingsFiles = []string{SettingsLocal, ".claude/settings.json"}

// Enabled counts a missing or unreadable settings file as not enabled.
func (Driver) Enabled(root string) bool {
	for _, f := range settingsFiles {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err == nil && enablesPlugin(data) {
			return true
		}
	}
	return false
}

// enablesPlugin is false for settings that don't parse.
func enablesPlugin(settings []byte) bool {
	var s struct {
		EnabledPlugins map[string]any `json:"enabledPlugins"`
	}
	return json.Unmarshal(settings, &s) == nil && s.EnabledPlugins[PluginID] == true
}
