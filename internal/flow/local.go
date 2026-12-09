package flow

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/provider"
)

// localPaths lists each local file followed by its folders, innermost
// first: the order to remove them in.
func localPaths(ps []*provider.Provider) []string {
	var out []string
	for _, p := range ps {
		for _, f := range p.LocalFiles {
			for l := f; l != "." && l != "/"; l = filepath.Dir(l) {
				if !slices.Contains(out, l) {
					out = append(out, l)
				}
			}
		}
	}
	return out
}

func allLocalFiles() []string {
	var out []string
	for _, p := range provider.All() {
		out = append(out, p.LocalFiles...)
	}
	return out
}

// removeEmptyLocals removes, of locals that ours accepts, a file only when
// it holds nothing (empty, or JSON with only empty objects) and a folder only
// when it is empty.
func removeEmptyLocals(root string, locals []string, ours func(string) bool) error {
	for _, l := range locals {
		if !ours(l) {
			continue
		}
		path := filepath.Join(root, l)
		info, err := os.Lstat(path)
		if err != nil {
			continue
		}
		if info.IsDir() {
			os.Remove(path) // only if empty
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.TrimSpace(string(data)) == "" || emptyJSON(data) {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
	}
	return nil
}
