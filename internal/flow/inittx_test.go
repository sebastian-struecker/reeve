package flow

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/provider"
	"github.com/sebastian-struecker/reeve/internal/providertest"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

func fakeProviders(t *testing.T) []*provider.Provider {
	t.Helper()
	fake, ok := provider.Get(providertest.ID)
	if !ok {
		t.Fatal("no fake provider")
	}
	return []*provider.Provider{fake}
}

// Boundary: the providers' local files on disk.
func TestNewInitTx(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	testenv.Write(t, filepath.Join(repo, ".faketool/other"), "x")
	tx := newInitTx(repo, "", fakeProviders(t), true)
	if !slices.Equal(tx.locals, []string{providertest.SettingsFile, ".faketool"}) {
		t.Errorf("locals %q", tx.locals)
	}
	if tx.existed[providertest.SettingsFile] || !tx.existed[".faketool"] || !tx.gitHooks {
		t.Errorf("tx %+v", tx)
	}
}

// Boundary: the files init writes.
func TestInitTxWriteFiles(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	tx := newInitTx(repo, "", nil, false)
	if err := tx.writeFiles(map[string]string{".reeve/a.yaml": "a", config.ConfigPath: "c"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tx.created, []string{".reeve/a.yaml", config.ConfigPath}) {
		t.Errorf("created %q, want sorted", tx.created)
	}
	if b, _ := os.ReadFile(filepath.Join(repo, config.ConfigPath)); string(b) != "c" {
		t.Errorf("config.yaml: %q", b)
	}
	// A file that can't be written stops it; what was written is listed.
	bad := newInitTx(repo, "", nil, false)
	if err := bad.writeFiles(map[string]string{"no/such/dir/x": "x"}); err == nil {
		t.Error("no error for a missing folder")
	}
	if len(bad.created) != 0 {
		t.Errorf("created %q", bad.created)
	}
}

// Boundary: the fake provider's install, run as its tool would.
func TestInitTxInstall(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	tx := newInitTx(repo, "", fakeProviders(t), false)
	if err := tx.install(fakeProviders(t)); err != nil {
		t.Fatal(err)
	}
	if len(tx.installed) != 1 || !(providertest.Driver{}).Enabled(repo) {
		t.Errorf("installed %v", tx.installed)
	}
	t.Setenv("FAKETOOL_FAIL", "install")
	failed := newInitTx(repo, "", fakeProviders(t), false)
	if err := failed.install(fakeProviders(t)); err == nil || len(failed.installed) != 0 {
		t.Errorf("a failed install: %v, installed %v", err, failed.installed)
	}
}

// Boundary: the local files a provider's install leaves on disk.
func TestInitTxRecord(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	tx := newInitTx(repo, "", fakeProviders(t), false)
	tx.created = []string{config.ConfigPath}
	tx.gitignoreCreated = true
	testenv.Write(t, filepath.Join(repo, providertest.SettingsFile), "{}")
	want := []string{config.ConfigPath, ".gitignore", providertest.SettingsFile, ".faketool"}
	if got := tx.record().Created; !slices.Equal(got, want) {
		t.Errorf("record %q, want %q", got, want)
	}
	// A local file that was there before isn't reeve init's.
	before := newInitTx(repo, "", fakeProviders(t), false)
	if got := before.record().Created; len(got) != 0 {
		t.Errorf("existing locals: %q", got)
	}
}

// Boundary: the files and the plugin install init undoes.
func TestInitTxRollback(t *testing.T) {
	testenv.Integration(t)
	repo := testenv.Repo(t, nil)
	tx := newInitTx(repo, "", fakeProviders(t), false)
	if err := tx.writeFiles(map[string]string{config.ConfigPath: "c"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.install(fakeProviders(t)); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	tx.rollback(&b)
	for _, gone := range []string{".reeve", providertest.SettingsFile, ".faketool"} {
		if _, err := os.Lstat(filepath.Join(repo, gone)); err == nil {
			t.Errorf("%s is left", gone)
		}
	}
	if !strings.Contains(b.String(), "undid its changes to this repo and the plugin install") {
		t.Errorf("message %q", b.String())
	}
	quiet := newInitTx(repo, "", nil, false)
	b.Reset()
	quiet.rollback(&b)
	if b.Len() != 0 {
		t.Errorf("quiet rollback said %q", b.String())
	}
}

// orderDriver logs its installs and uninstalls; fail makes its install fail.
type orderDriver struct {
	provider.Driver
	name string
	log  *[]string
	fail bool
}

func (d orderDriver) Install(string, string) (string, error) {
	*d.log = append(*d.log, "install "+d.name)
	if d.fail {
		return "", errors.New("failed")
	}
	return "", nil
}

func (d orderDriver) Uninstall(string) error {
	*d.log = append(*d.log, "uninstall "+d.name)
	return nil
}

// A failed install undoes the ones before it, newest first.
func TestInitTxUndoesTheOtherInstalls(t *testing.T) {
	t.Parallel()
	var log []string
	var ps []*provider.Provider
	for _, n := range []string{"claude", "other", "fake"} {
		ps = append(ps, &provider.Provider{Name: n, Driver: orderDriver{name: n, log: &log, fail: n == "fake"}})
	}
	tx := &initTx{root: t.TempDir(), existed: map[string]bool{}}
	if err := tx.install(ps); err == nil {
		t.Fatal("no error")
	}
	var b bytes.Buffer
	tx.rollback(&b)
	want := []string{"install claude", "install other", "install fake", "uninstall other", "uninstall claude"}
	if !slices.Equal(log, want) {
		t.Errorf("got %q", log)
	}
	if !strings.Contains(b.String(), "undid its changes to this repo and the plugin install") {
		t.Errorf("said %q", b.String())
	}
}
