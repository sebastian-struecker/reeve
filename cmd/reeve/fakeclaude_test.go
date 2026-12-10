package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// fakeClaude stands in for the claude CLI in testscripts. It logs each call
// as "[<physical cwd>] <args>" to $REEVE_STUB_LOG and emulates:
//   - plugin marketplace list --json: the reeve marketplace in
//     $REEVE_STUB_STATE, from a folder (a path) or GitHub (a repo);
//   - plugin marketplace add <source>: records it as reeve's source;
//   - plugin install|uninstall <id> --scope local: sets or deletes
//     enabledPlugins[<id>] in ./.claude/settings.local.json, keeping other
//     keys (an emptied enabledPlugins stays {}, as claude 2.1.334 leaves it).
//
// REEVE_STUB_FAIL=<text> fails any call whose args contain <text>.
func fakeClaude() int {
	args := os.Args[1:]
	line := strings.Join(args, " ")
	wd, _ := os.Getwd()
	if real, err := filepath.EvalSymlinks(wd); err == nil {
		wd = real
	}
	appendLog(os.Getenv("REEVE_STUB_LOG"), fmt.Sprintf("[%s] %s", wd, line))
	if fail := os.Getenv("REEVE_STUB_FAIL"); fail != "" && strings.Contains(line, fail) {
		fmt.Fprintf(os.Stderr, "stub claude: refusing: %s\n", line)
		return 1
	}
	state := os.Getenv("REEVE_STUB_STATE")
	switch {
	case hasPrefix(args, "-p"): // a reviewer: read the brief, find nothing
		io.Copy(io.Discard, os.Stdin)
		fmt.Println("[]")
	case hasPrefix(args, "plugin", "marketplace", "list"):
		list := []map[string]string{}
		if data, err := os.ReadFile(filepath.Join(state, "marketplaces")); err == nil {
			list = append(list, fakeMarketplace(strings.TrimSpace(string(data))))
		}
		out, _ := json.Marshal(list)
		fmt.Println(string(out))
	case hasPrefix(args, "plugin", "marketplace", "add"):
		os.MkdirAll(state, 0o755)
		if err := os.WriteFile(filepath.Join(state, "marketplaces"), []byte(args[len(args)-1]+"\n"), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Println("Successfully added marketplace: reeve")
	case hasPrefix(args, "plugin", "install") && len(args) > 2 && scopeLocal(args):
		if err := editSettings(true, func(enabled map[string]any) { enabled[args[2]] = true }); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Printf("Successfully installed plugin: %s (scope: local)\n", args[2])
	case hasPrefix(args, "plugin", "uninstall") && len(args) > 2 && scopeLocal(args):
		if err := editSettings(false, func(enabled map[string]any) { delete(enabled, args[2]) }); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		fmt.Printf("Successfully uninstalled plugin: %s (scope: local)\n", args[2])
	}
	return 0
}

// fakeMarketplace is how claude lists the reeve marketplace from source.
func fakeMarketplace(source string) map[string]string {
	if filepath.IsAbs(source) {
		return map[string]string{"name": "reeve", "source": "directory", "path": source}
	}
	return map[string]string{"name": "reeve", "source": "github", "repo": source}
}

func hasPrefix(args []string, prefix ...string) bool {
	return len(args) >= len(prefix) && slices.Equal(args[:len(prefix)], prefix)
}

func scopeLocal(args []string) bool {
	i := slices.Index(args, "--scope")
	return i >= 0 && i+1 < len(args) && args[i+1] == "local"
}

// Without create, editSettings leaves a missing settings file missing.
func editSettings(create bool, edit func(map[string]any)) error {
	path := filepath.Join(".claude", "settings.local.json")
	settings := map[string]any{}
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	case !create:
		return nil
	}
	enabled, _ := settings["enabledPlugins"].(map[string]any)
	if enabled == nil {
		enabled = map[string]any{}
	}
	edit(enabled)
	settings["enabledPlugins"] = enabled
	if err := os.MkdirAll(".claude", 0o755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

// fakeTool is the fake provider's tool; `faketool review` logs where it ran
// and finds nothing.
func fakeTool() int {
	if len(os.Args) < 2 || os.Args[1] != "review" {
		fmt.Fprintln(os.Stderr, "faketool: only review is faked")
		return 2
	}
	io.Copy(io.Discard, os.Stdin)
	wd, _ := os.Getwd()
	appendLog(os.Getenv("FAKETOOL_LOG"), fmt.Sprintf("review in %s (REEVE_REVIEWER=%s)", filepath.Base(filepath.Dir(wd))+"/"+filepath.Base(wd), os.Getenv("REEVE_REVIEWER")))
	fmt.Println("[]")
	return 0
}

// appendLog adds line to the log at path, when there is one.
func appendLog(path, line string) {
	if path == "" {
		return
	}
	if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, line)
		f.Close()
	}
}
