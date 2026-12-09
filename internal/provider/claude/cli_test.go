package claude

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m, testenv.ClaudeStub()) }

func TestRunError(t *testing.T) {
	t.Parallel()
	args := []string{"plugin", "install", "reeve@reeve"}
	exit := errors.New("exit status 1")
	for _, tc := range []struct{ name, stdout, stderr, want string }{
		{"silent", "", " \n", "claude plugin install reeve@reeve: exit status 1"},
		{"stderr", "", "nope\n", "claude plugin install reeve@reeve: nope (exit status 1)"},
		{"stdout only", "said this\n", "", "claude plugin install reeve@reeve: said this (exit status 1)"},
		{"stderr before stdout", "out\n", "err\n", "claude plugin install reeve@reeve: err\nout (exit status 1)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := runError(args, tc.stdout, tc.stderr, exit)
			if err.Error() != tc.want || !errors.Is(err, exit) {
				t.Errorf("err = %q, want %q wrapping the exit", err, tc.want)
			}
		})
	}
}

func TestMarketplaceSource(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, out, want, err string
	}{
		{"none", `[]`, "", ""},
		{"others only", `[{"name":"other","source":"directory","path":"/x"}]`, "", ""},
		{"a folder", `[{"name":"other"},{"name":"reeve","source":"directory","path":"/opt/share/reeve"}]`, "/opt/share/reeve", ""},
		{"github", `[{"name":"reeve","source":"github","repo":"sebastian-struecker/reeve"}]`, "sebastian-struecker/reeve", ""},
		{"a url", `[{"name":"reeve","source":"url","url":"https://x/m.json"}]`, "https://x/m.json", ""},
		{"a kind it doesn't read", `[{"name":"reeve","source":"npm"}]`, "npm", ""},
		{"no source at all", `[{"name":"reeve"}]`, "unknown", ""},
		{"not json", `Marketplaces:`, "", "unexpected output"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := marketplaceSource([]byte(tc.out))
			if got != tc.want || (err == nil) != (tc.err == "") || (err != nil && !strings.Contains(err.Error(), tc.err)) {
				t.Errorf("got %q, %v; want %q, %q", got, err, tc.want, tc.err)
			}
		})
	}
}

func TestSameSource(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"", "", true},
		{"", "/opt/share/reeve", false},
		{"/opt/share/reeve", "/opt/share/reeve/", true},
		{"/opt/share/reeve", "/usr/local/share/reeve", false},
		{"sebastian-struecker/reeve", "sebastian-struecker/reeve", true},
		{"sebastian-struecker/reeve", "/opt/share/reeve", false},
	} {
		if got := sameSource(tc.a, tc.b); got != tc.want {
			t.Errorf("sameSource(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestKeptText(t *testing.T) {
	t.Parallel()
	if got := keptText(true); got != "the reeve marketplace stays registered with claude (other repos use it)" {
		t.Errorf("added: %q", got)
	}
	if got := keptText(false); got != "the reeve marketplace stays as it was" {
		t.Errorf("known: %q", got)
	}
}

func TestEnablesPlugin(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, settings string
		want           bool
	}{
		{"enabled", `{"enabledPlugins":{"reeve@reeve":true}}`, true},
		{"disabled", `{"enabledPlugins":{"reeve@reeve":false}}`, false},
		{"another plugin", `{"enabledPlugins":{"other@x":true}}`, false},
		{"a string, not true", `{"enabledPlugins":{"reeve@reeve":"true"}}`, false},
		{"broken json", `{"enabledPlugins":`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := enablesPlugin([]byte(tc.settings)); got != tc.want {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestMentionsPlugin(t *testing.T) {
	t.Parallel()
	if !mentionsPlugin([]byte(`{"enabledPlugins":{"reeve@reeve":false}}`)) {
		t.Error("a disabled entry still mentions the plugin")
	}
	if mentionsPlugin([]byte(`{"enabledPlugins":{"xreeve@reeve":true}}`)) {
		t.Error("only the quoted ID counts")
	}
}

func TestDriverEnabledReadsBothSettingsFiles(t *testing.T) {
	t.Parallel()
	for _, f := range settingsFiles {
		root := t.TempDir()
		testenv.Write(t, filepath.Join(root, f), `{"enabledPlugins":{"reeve@reeve":true}}`)
		if !(Driver{}).Enabled(root) {
			t.Errorf("%s: not enabled", f)
		}
	}
	if (Driver{}).Enabled(t.TempDir()) {
		t.Error("no settings: enabled")
	}
}

// The claude on PATH is testenv's failing stub, so a call would error.
func TestDriverUninstallSkipsWithoutKey(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := (Driver{}).Uninstall(root); err != nil {
		t.Errorf("no settings: %v", err)
	}
	testenv.Write(t, filepath.Join(root, SettingsLocal), `{"enabledPlugins":{"other@x":true}}`)
	if err := (Driver{}).Uninstall(root); err != nil {
		t.Errorf("settings without reeve: %v", err)
	}
}

// stub puts testdata/claude first on PATH; it logs each call with its
// directory and fails calls matching $REEVE_STUB_FAIL.
func stub(t *testing.T) (logPath string) {
	t.Helper()
	src, err := filepath.Abs("testdata/claude")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	bin := testenv.Stub(t, "claude", strings.TrimPrefix(string(data), "#!/bin/sh\n"))
	logPath = filepath.Join(t.TempDir(), "claude.log")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("REEVE_STUB_LOG", logPath)
	t.Setenv("REEVE_STUB_STATE", t.TempDir())
	t.Setenv("REEVE_STUB_FAIL", "")
	t.Setenv("HOME", t.TempDir())
	return logPath
}

func calls(t *testing.T, logPath string) string {
	t.Helper()
	b, err := os.ReadFile(logPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.TrimRight(string(b), "\n")
}

func physDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Boundary: the claude CLI, run in the repo's folder.
func TestCLIRunsInRepoDir(t *testing.T) {
	testenv.Integration(t)
	log := stub(t)
	repo := physDir(t)
	if err := Install(repo, "local"); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(repo, "local"); err != nil {
		t.Fatal(err)
	}
	want := "[" + repo + "] plugin install reeve@reeve --scope local\n" +
		"[" + repo + "] plugin uninstall reeve@reeve --scope local"
	if got := calls(t, log); got != want {
		t.Fatalf("calls:\n%s\nwant:\n%s", got, want)
	}
}

// Boundary: the claude CLI's marketplace list and add. A marketplace from
// elsewhere is pointed at the folder; one already there is left alone.
func TestEnsureMarketplaceAddsOnlyWhenElsewhere(t *testing.T) {
	testenv.Integration(t)
	log := stub(t)
	dir := physDir(t)
	const folder = "/opt/share/reeve"
	for i, tc := range []struct {
		source string
		added  bool
	}{{MarketplaceRepo, true}, {folder, true}, {folder, false}} {
		added, err := EnsureMarketplace(dir, tc.source)
		if err != nil || added != tc.added {
			t.Fatalf("call %d (%s): added=%v err=%v", i, tc.source, added, err)
		}
	}
	want := "[" + dir + "] plugin marketplace list --json\n" +
		"[" + dir + "] plugin marketplace add sebastian-struecker/reeve\n" +
		"[" + dir + "] plugin marketplace list --json\n" +
		"[" + dir + "] plugin marketplace add " + folder + "\n" +
		"[" + dir + "] plugin marketplace list --json"
	if got := calls(t, log); got != want {
		t.Fatalf("calls:\n%s\nwant:\n%s", got, want)
	}
}

// Boundary: a failing claude; its words reach the error, and the
// marketplace reeve added is reported as kept.
func TestDriverInstallKeptText(t *testing.T) {
	testenv.Integration(t)
	stub(t)
	t.Setenv("REEVE_STUB_FAIL", "plugin install")
	kept, err := (Driver{}).Install(physDir(t), "")
	if err == nil || !strings.Contains(err.Error(), "stub claude: refusing: plugin install reeve@reeve --scope local") {
		t.Fatalf("err = %v", err)
	}
	if kept != keptText(true) {
		t.Errorf("kept = %q", kept)
	}
}

// Boundary: no claude on PATH.
func TestMissingClaude(t *testing.T) {
	testenv.Integration(t)
	t.Setenv("PATH", t.TempDir())
	err := Install(physDir(t), "local")
	if err == nil || !strings.Contains(err.Error(), "claude") {
		t.Fatalf("err = %v", err)
	}
}

// Boundary: git's index decides whether the settings file is tracked.
func TestCheckInstallRefusesTrackedSettings(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, map[string]string{SettingsLocal: "{}\n"})
	err := (Driver{}).CheckInstall(repo)
	if err == nil || !strings.Contains(err.Error(), "git rm --cached "+SettingsLocal) {
		t.Fatalf("tracked: err = %v", err)
	}
	if err := (Driver{}).CheckInstall(testenv.Repo(t, nil)); err != nil {
		t.Fatalf("untracked: %v", err)
	}
}
