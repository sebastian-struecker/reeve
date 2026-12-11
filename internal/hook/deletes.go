package hook

import (
	"path/filepath"
	"slices"
)

// gone is a path a Bash call deletes, as a glob relative to the root, and
// for a move where it goes ("" for a delete): the new path, or with into the
// folder it lands in. A literal gone is a plain path, not a glob.
type gone struct {
	from, to string
	into     bool
	literal  bool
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
			out = append(out, gone{from: from, to: to, into: g.into && to != ""})
			if lit, ok := literalGone(f, dir, g); ok {
				out = append(out, lit)
			}
			if pat, ok := patternGone(f, dir, c.Globs[g.from], to, g.into); ok {
				out = append(out, pat)
			}
		}
	})
	return out
}

// patternGone: a word that mixes quoted glob characters with unquoted ones,
// such as 'app/[id]'/*, as the shell globs it. A word quoted whole is a
// plain path, which literalGone covers.
func patternGone(f facts, dir, pat, to string, into bool) (gone, bool) {
	if !hasGlobMeta(pat) {
		return gone{}, false
	}
	from, ok := target(f, dir, pat)
	return gone{from: from, to: to, into: into && to != ""}, ok
}

// hasGlobMeta: pat has a glob character that isn't escaped.
func hasGlobMeta(pat string) bool {
	for i := 0; i < len(pat); i++ {
		switch pat[i] {
		case '\\':
			i++
		case '*', '?', '[', '{':
			return true
		}
	}
	return false
}

// literalGone: a word with glob characters may have been quoted, so it also
// names the plain path; the parser doesn't keep the quotes.
func literalGone(f facts, dir string, g gone) (gone, bool) {
	if !hasMeta(g.from) {
		return gone{}, false
	}
	from, ok := literalTarget(f, dir, g.from)
	if !ok {
		return gone{}, false
	}
	to, _ := literalTarget(f, dir, g.to)
	return gone{from: from, to: to, into: g.into && to != "", literal: true}, true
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
		return transfers(dir, args, isDir)
	}
	return nil
}

// gitDeletes: git rm (but --cached, which keeps the file) and git mv, in
// the folder -C names.
func gitDeletes(dir string, args []string, isDir func(string) bool) []gone {
	sub, rest := gitSub(args)
	switch sub {
	case "rm":
		return deleted(gitPathArgs(sub, rest))
	case "mv":
		return transfers(dir, rest, isDir)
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
