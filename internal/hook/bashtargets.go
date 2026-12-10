package hook

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

type written struct{ dir, word string }

func writesFile(rd Redirect) bool {
	switch rd.Op {
	case ">", ">>", ">|", "&>", "&>>", "<>":
		return rd.Target != "/dev/null"
	case ">&":
		return !allDigits(rd.Target) && rd.Target != "-" && rd.Target != "/dev/null"
	}
	return false
}

func cmdWrites(f facts, dir string, c Cmd) []written {
	var out []written
	for _, rd := range c.Redirects {
		if writesFile(rd) {
			out = append(out, written{dir, rd.Target})
		}
	}
	if len(c.Words) == 0 {
		return out
	}
	name, args := filepath.Base(c.Words[0]), c.Words[1:]
	if name == "git" {
		return append(out, gitWrites(dir, args)...)
	}
	for _, w := range commandWrites(dir, name, args, f.isDir) {
		out = append(out, written{dir, w})
	}
	return out
}

func commandWrites(dir, name string, args []string, isDir func(string) bool) []string {
	switch name {
	case "find":
		return findDeletes(args)
	case "rm", "unlink", "rmdir", "shred", "tee":
		return operands(args, nil)
	case "truncate":
		return operands(args, map[string]bool{"-s": true, "--size": true, "-r": true, "--reference": true})
	case "mv", "cp", "install", "ln":
		return copyTargets(dir, name, args, isDir)
	}
	return nil
}

// findDeletes is the words before a find -delete's expression.
func findDeletes(args []string) []string {
	if !slices.Contains(args, "-delete") {
		return nil
	}
	for i, a := range args {
		if strings.HasPrefix(a, "-") || a == "!" || a == "(" {
			return args[:i]
		}
	}
	return args
}

// copyTargets also lists mv's sources, which it deletes.
func copyTargets(dir, name string, args []string, isDir func(string) bool) []string {
	ts := transfers(dir, args, isDir)
	var out []string
	for _, g := range ts {
		if g.into {
			out = append(out, filepath.Join(g.to, filepath.Base(g.from)))
		} else {
			out = append(out, g.to)
		}
	}
	if name == "mv" {
		for _, g := range ts {
			out = append(out, g.from)
		}
	}
	return out
}

// transferOpts are the options of mv, cp, install, ln and git mv that take
// the next word.
var transferOpts = map[string]bool{"-t": true, "--target-directory": true, "-S": true, "--suffix": true, "-m": true, "-o": true, "-g": true}

// transfers pairs each source of an mv, cp, install, ln or git mv with where
// it lands: into -t's folder, into a folder destination (one ending in /, an
// existing folder, or the last of several operands), or at the destination
// itself.
func transfers(dir string, args []string, isDir func(string) bool) []gone {
	ops := operands(args, transferOpts)
	var out []gone
	if t := optValue(args, "-t", "--target-directory"); t != "" {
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

func gitWrites(dir string, args []string) []written {
	gdir := gitDir(dir, args)
	sub, rest := gitSub(args)
	var out []written
	for _, a := range gitPathArgs(sub, rest) {
		out = append(out, written{gdir, a})
	}
	return out
}

// gitDir is the folder git runs in after its -C options; "" when dir is unknown.
func gitDir(dir string, args []string) string {
	for i := range len(args) - 1 {
		if args[i] == "-C" && dir != "" {
			dir = filepath.Join(dir, args[i+1])
		}
	}
	return dir
}

// target resolves only word's fixed part against dir, keeping its glob; ok is
// false when it can't be resolved or lies outside the repo.
func target(f facts, dir, word string) (string, bool) {
	if strings.HasPrefix(word, "/") {
		dir = "/"
	}
	if word == "" || dir == "" || strings.ContainsAny(word, "$`") || strings.HasPrefix(word, "~") {
		return "", false
	}
	fixed, glob := word, ""
	if hasMeta(word) {
		fixed, glob = doublestar.SplitPattern(word)
	}
	rel, ok := f.rel(filepath.Join(dir, fixed))
	if !ok {
		return "", false
	}
	rel = quoteMeta(rel)
	if glob != "" {
		rel = path.Join(rel, glob)
	}
	return rel, true
}

func absIn(dir, p string) string {
	if !filepath.IsAbs(p) {
		return filepath.Join(dir, p)
	}
	return p
}

// operands returns the non-option arguments; withValue are options that
// take the next word.
func operands(args []string, withValue map[string]bool) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return append(out, args[i+1:]...)
		case strings.HasPrefix(a, "-") && a != "-":
			if withValue[a] {
				i++
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

func optValue(args []string, short, long string) string {
	for i, a := range args {
		switch {
		case (a == short || a == long) && i+1 < len(args):
			return args[i+1]
		case strings.HasPrefix(a, long+"="):
			return strings.TrimPrefix(a, long+"=")
		case strings.HasPrefix(a, short) && len(a) > len(short) && !strings.HasPrefix(a, "--"):
			return a[len(short):]
		}
	}
	return ""
}

// gitPathArgs are the paths a git command writes in the working tree.
func gitPathArgs(sub string, args []string) []string {
	switch sub {
	case "checkout":
		if i := slices.Index(args, "--"); i >= 0 {
			return args[i+1:]
		}
		if ops := operands(args, map[string]bool{"-b": true, "-B": true, "--orphan": true}); len(ops) > 1 {
			return ops[1:] // git checkout <ref> <paths>
		}
		return nil
	case "restore":
		return operands(args, map[string]bool{"-s": true, "--source": true})
	case "rm":
		if slices.Contains(args, "--cached") {
			return nil // the index only
		}
		return operands(args, nil)
	case "mv":
		return operands(args, nil)
	}
	return nil
}
