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

// transferOpts are the options of mv, cp, install and ln that take a value.
// A command that lacks one (git mv has none) fails on it and moves nothing.
var transferOpts = map[string]bool{"-t": true, "--target-directory": true, "-S": true, "--suffix": true, "-m": true, "-o": true, "-g": true}

// transfers pairs each source of an mv, cp, install, ln or git mv with where
// it lands: into -t's folder, into a folder destination (one ending in /, an
// existing folder, or the last of several operands), or at the destination
// itself.
func transfers(dir string, args []string, isDir func(string) bool) []gone {
	ops := operands(args, transferOpts)
	var out []gone
	if t := targetDir(args); t != "" {
		for _, s := range ops {
			out = append(out, gone{from: s, to: t, into: true})
		}
		return out
	}
	if len(ops) < 2 {
		return nil
	}
	dst, srcs := ops[len(ops)-1], ops[:len(ops)-1]
	into := strings.HasSuffix(dst, "/") || isDir(absIn(dir, dst)) || len(srcs) > 1
	for _, s := range srcs {
		out = append(out, gone{from: s, to: dst, into: into})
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
	dir, ok := wordDir(dir, word)
	if !ok {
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

// literalTarget is word as a plain path, which is what the shell passes when
// the word was quoted: 'app/[id]' names that folder, not app/i or app/d.
func literalTarget(f facts, dir, word string) (string, bool) {
	dir, ok := wordDir(dir, word)
	if !ok {
		return "", false
	}
	return f.rel(filepath.Join(dir, word))
}

// wordDir is the folder word is read from; ok is false for a word the shell
// must work out ($VAR, ~user).
func wordDir(dir, word string) (string, bool) {
	if strings.HasPrefix(word, "/") {
		dir = "/"
	}
	return dir, word != "" && dir != "" && !strings.ContainsAny(word, "$`") && !strings.HasPrefix(word, "~")
}

func absIn(dir, p string) string {
	if !filepath.IsAbs(p) {
		return filepath.Join(dir, p)
	}
	return p
}

// operands returns the non-option arguments; withValue are options that
// take a value, in the rest of their word or as the next one.
func operands(args []string, withValue map[string]bool) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return append(out, args[i+1:]...)
		case strings.HasPrefix(a, "-") && a != "-":
			if o, _, inWord := option(a, withValue); o != "" && !inWord {
				i++
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

// option finds the option in word a that takes a value, if any, and the
// value when the word holds it (--suffix=x, -tdir). A cluster of short
// options such as -ft is read up to its first letter that takes a value.
func option(a string, withValue map[string]bool) (opt, val string, inWord bool) {
	if !strings.HasPrefix(a, "-") || a == "-" {
		return "", "", false
	}
	if withValue[a] {
		return a, "", false
	}
	if strings.HasPrefix(a, "--") {
		name, v, inWord := strings.Cut(a, "=")
		if o := longOpt(name, withValue); withValue[o] {
			return o, v, inWord
		}
		return "", "", false
	}
	for i := 1; i < len(a); i++ {
		if o := "-" + a[i:i+1]; withValue[o] {
			return o, a[i+1:], i+1 < len(a)
		}
	}
	return "", "", false
}

// longOpt is the long option name is, or the one it is a prefix of, as
// getopt_long reads an abbreviation; "" when it names none or several.
func longOpt(name string, known map[string]bool) string {
	if name == "--" {
		return "" // the end of the options, not a prefix of each
	}
	if _, ok := known[name]; ok {
		return name
	}
	found := ""
	for k := range known {
		if strings.HasPrefix(k, "--") && strings.HasPrefix(k, name) {
			if found != "" {
				return ""
			}
			found = k
		}
	}
	return found
}

// targetDir is the folder -t or --target-directory names, "" without one.
func targetDir(args []string) string {
	for i := 0; i < len(args) && args[i] != "--"; i++ {
		o, v, inWord := option(args[i], transferOpts)
		if o != "" && !inWord {
			if i++; i == len(args) {
				return ""
			}
			v = args[i]
		}
		if o == "-t" || o == "--target-directory" {
			return v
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
