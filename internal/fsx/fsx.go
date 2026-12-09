// Package fsx holds the small file-system checks reeve makes in many places.
package fsx

import (
	"os"
	"path/filepath"
)

func IsFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

func IsDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// Exists is false for a broken link.
func Exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// Present counts a broken symlink too: use it before creating p.
func Present(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// Real is p as it is when its symlinks can't be resolved.
func Real(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		return real
	}
	return p
}
