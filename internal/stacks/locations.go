package stacks

import (
	"os"
	"regexp"
	"slices"
	"strings"
)

var locationName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// skippedDirs hold dependencies, fixtures or build logic, never a stack.
var skippedDirs = []string{"node_modules", "vendor", "testdata", "buildSrc"}

func validLocation(dir string) bool {
	return locationName.MatchString(dir) && !strings.HasPrefix(dir, ".") && !slices.Contains(skippedDirs, dir)
}

// locations asks git once for all folders; outside a git repo there are none.
func locations(root string, ignored ignoredFunc) []string {
	entries, _ := os.ReadDir(root)
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && validLocation(e.Name()) {
			dirs = append(dirs, e.Name())
		}
	}
	if len(dirs) == 0 {
		return nil
	}
	ign, err := ignored(root, dirs)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(dirs, func(d string) bool { return ign[d] })
}
