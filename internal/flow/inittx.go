package flow

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/sebastian-struecker/reeve/internal/fsx"
	"github.com/sebastian-struecker/reeve/internal/provider"
	reevesync "github.com/sebastian-struecker/reeve/internal/sync"
)

// initTx is what a reeve init changed so far, so a failure can undo it.
type initTx struct {
	root             string
	plugins          string // reeve's plugin folder, or ""
	gitHooks         bool
	locals           []string        // the providers' local paths
	existed          map[string]bool // which of locals were there before
	created          []string        // the files it wrote, sorted
	gitignoreCreated bool
	installed        []*provider.Provider
	kept             []string // what an install leaves behind on undo
}

func newInitTx(root, plugins string, ps []*provider.Provider, gitHooks bool) *initTx {
	tx := &initTx{root: root, plugins: plugins, gitHooks: gitHooks, locals: localPaths(ps), existed: map[string]bool{}}
	for _, l := range tx.locals {
		tx.existed[l] = fsx.Present(filepath.Join(root, l))
	}
	return tx
}

func (tx *initTx) writeFiles(files map[string]string) error {
	if err := os.MkdirAll(filepath.Join(tx.root, ".reeve"), 0o755); err != nil {
		return err
	}
	for path, content := range files {
		if err := os.WriteFile(filepath.Join(tx.root, path), []byte(content), 0o644); err != nil {
			return err
		}
		tx.created = append(tx.created, path)
	}
	sort.Strings(tx.created)
	return nil
}

func (tx *initTx) install(ps []*provider.Provider) error {
	for _, p := range ps {
		k, err := p.Driver.Install(tx.root, tx.plugins)
		if k != "" {
			tx.kept = append(tx.kept, k)
		}
		if err != nil {
			return err
		}
		tx.installed = append(tx.installed, p)
	}
	return nil
}

// record lists every file reeve init created.
func (tx *initTx) record() initRecord {
	rec := initRecord{Created: append([]string{}, tx.created...)}
	if tx.gitignoreCreated {
		rec.Created = append(rec.Created, ".gitignore")
	}
	for _, l := range tx.locals {
		if !tx.existed[l] && fsx.Present(filepath.Join(tx.root, l)) {
			rec.Created = append(rec.Created, l)
		}
	}
	return rec
}

// rollback undoes it all, newest first.
func (tx *initTx) rollback(w io.Writer) {
	for _, p := range slices.Backward(tx.installed) {
		if err := p.Driver.Uninstall(tx.root); err != nil {
			fmt.Fprintf(w, "reeve init: undoing the %s plugin install failed too: %v\n", p.Name, err)
		}
	}
	removeEmptyLocals(tx.root, tx.locals, func(l string) bool { return !tx.existed[l] })
	if tx.gitHooks {
		reevesync.RemoveGitHooks(tx.root)
	}
	rollbackInit(tx.root, tx.created, tx.gitignoreCreated)
	if len(tx.installed) == 0 && len(tx.kept) == 0 {
		return
	}
	msg := "reeve init: undid its changes to this repo"
	if len(tx.installed) > 0 {
		msg += " and the plugin install"
	}
	for _, k := range tx.kept {
		msg += "; " + k
	}
	fmt.Fprintln(w, msg)
}

func rollbackInit(root string, created []string, gitignoreCreated bool) {
	for _, p := range created {
		os.Remove(filepath.Join(root, p))
	}
	os.Remove(filepath.Join(root, ".reeve")) // only if empty
	reevesync.RemoveGitignoreBlock(root, gitignoreCreated)
}
