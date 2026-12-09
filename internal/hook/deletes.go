package hook

import (
	"path/filepath"
	"slices"
	"strings"
)

// gone is a path a Bash call deletes, as a glob relative to the root, and
// for a move where it goes ("" for a delete): the new path, or with into the
// folder it lands in.
type gone struct {
	from, to string
	into     bool
}

// deleteTargets lists what a Bash call deletes or moves away; writing to a
// file isn't deleting it. Paths it can't resolve ($VAR, ~user) are skipped.
func deleteTargets(f facts, cwd string, cmds []Cmd) []gone {
	var out []gone
	forEachCmd(f.resolve, cwd, cmds, func(dir string, c Cmd) {
		if len(c.Words) > 0 && filepath.Base(c.Words[0]) == "git" {
			dir = gitDir(dir, c.Words[1:])
		}
		for _, g := range cmdDeletes(dir, c, f.isDir) {
			from, ok := target(f, dir, g.from)
			if !ok {
				continue
			}
			// A move out of the repo, or to a path it can't resolve, deletes.
			to, _ := target(f, dir, g.to)
			out = append(out, gone{from, to, g.into && to != ""})
		}
	})
	return out
}

func cmdDeletes(dir string, c Cmd, isDir func(string) bool) []gone {
	if len(c.Words) == 0 {
		return nil
	}
	name, args := filepath.Base(c.Words[0]), c.Words[1:]
	if name == "git" {
		return gitDeletes(dir, args, isDir)
	}
	switch name {
	case "rm", "unlink", "rmdir", "shred":
		return deleted(operands(args, nil))
	case "find":
		return deleted(findGone(args))
	case "mv":
		return moves(dir, args, isDir, map[string]bool{"-t": true, "--target-directory": true, "-S": true, "--suffix": true})
	}
	return nil
}

// gitDeletes: git rm (but --cached, which keeps the file) and git mv, in
// the folder -C names.
func gitDeletes(dir string, args []string, isDir func(string) bool) []gone {
	sub, rest := gitSub(args)
	switch sub {
	case "rm":
		for _, a := range rest {
			if a == "--cached" {
				return nil
			}
		}
		return deleted(operands(rest, nil))
	case "mv":
		return moves(dir, rest, isDir, nil)
	}
	return nil
}

func deleted(paths []string) []gone {
	var out []gone
	for _, p := range paths {
		out = append(out, gone{from: p})
	}
	return out
}

// moves pairs each source with where it lands: in -t's folder, in a folder
// destination, or at the destination itself.
func moves(dir string, args []string, isDir func(string) bool, withValue map[string]bool) []gone {
	ops := operands(args, withValue)
	var out []gone
	if t := optValue(args, "-t", "--target-directory"); t != "" && withValue != nil {
		for _, s := range ops {
			out = append(out, gone{s, t, true})
		}
		return out
	}
	if len(ops) < 2 {
		return nil
	}
	dst, srcs := ops[len(ops)-1], ops[:len(ops)-1]
	into := strings.HasSuffix(dst, "/") || isDir(absIn(dir, dst)) || len(srcs) > 1
	for _, s := range srcs {
		out = append(out, gone{s, dst, into})
	}
	return out
}

// findGone is find's starting points when it deletes what it finds: with
// -delete, or by running rm, unlink, rmdir, shred, mv or git on it.
func findGone(args []string) []string {
	if !slices.Contains(args, "-delete") && !findRunsDelete(args) {
		return nil
	}
	return findDeletes(append(slices.Clone(args), "-delete"))
}

func findRunsDelete(args []string) bool {
	for i, a := range args[:max(len(args)-1, 0)] {
		switch a {
		case "-exec", "-execdir", "-ok", "-okdir":
			switch filepath.Base(args[i+1]) {
			case "rm", "unlink", "rmdir", "shred", "mv", "git":
				return true
			}
		}
	}
	return false
}
