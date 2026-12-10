package stacks

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
)

// Suggestions are each slot's top command; a slot with none is absent.
type Suggestions map[string]string

var entryNames = map[string][]string{
	"test":  {"test", "check"},
	"lint":  {"lint", "fmt-check", "vet"},
	"audit": {"audit"},
}

// SetupLine is the stack's setup line for r's location: in r's folder, or
// at the root when the file it needs is the root's (a workspace's lockfile).
// A project's own entry points aren't offered: a setup target may do more
// than install, and setup runs in every new worktree.
func SetupLine(r Recognition) (config.Line, bool) {
	cmd, atRoot, ok := r.Stack.setup(r.root, r.Dir)
	if !ok || cmd == "" {
		return config.Line{}, false
	}
	if atRoot {
		return config.Line{Run: cmd}, true
	}
	return config.Line{Dir: r.Dir, Run: cmd}, true
}

// Suggest prefers the project's own entry points to the stack's command,
// except for a stack like Docker: they check the languages, not it.
func Suggest(r Recognition) Suggestions {
	return suggest(gatherSuggest(r))
}

// suggestFacts is what Suggest reads from the location.
type suggestFacts struct {
	targets, recipes map[string]bool   // the Makefile's targets, the justfile's recipes
	scriptFiles      map[string]bool   // slot → scripts/<slot> is executable
	cmds             map[string]string // the stack's own command per slot
}

func gatherSuggest(r Recognition) suggestFacts {
	loc := filepath.Join(r.root, filepath.FromSlash(r.Dir))
	f := suggestFacts{scriptFiles: map[string]bool{}}
	if !r.Stack.Standalone {
		f.targets = makeTargets(readFile(filepath.Join(loc, "Makefile")))
		f.recipes = justRecipes(readJustfile(loc))
		for _, sl := range config.Slots {
			f.scriptFiles[sl] = isExecutable(filepath.Join(loc, "scripts", sl))
		}
	}
	f.cmds = foldLint(r.Stack.detect(r.root, r.Dir))
	return f
}

func suggest(f suggestFacts) Suggestions {
	out := Suggestions{}
	for _, sl := range config.Slots {
		if c := topCommand(sl, f); c != "" {
			out[sl] = c
		}
	}
	return out
}

// topCommand: a Makefile target, a justfile recipe, scripts/<slot>, then the
// stack's own command. fmt-check and vet come together, so neither is lost.
func topCommand(sl string, f suggestFacts) string {
	for _, e := range []struct {
		tool string
		has  map[string]bool
	}{{"make", f.targets}, {"just", f.recipes}} {
		for _, t := range entryNames[sl] {
			switch {
			case t == "fmt-check" && e.has[t] && e.has["vet"]:
				return e.tool + " fmt-check vet"
			case e.has[t]:
				return e.tool + " " + t
			}
		}
	}
	if f.scriptFiles[sl] {
		return "./scripts/" + sl
	}
	return f.cmds[sl]
}

// justRecipe's ":" doesn't start an assignment (":=").
var justRecipe = regexp.MustCompile(`^@?([A-Za-z_][A-Za-z0-9_-]*)[^:]*:($|[^=])`)

func justRecipes(data string) map[string]bool {
	has := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		if m := justRecipe.FindStringSubmatch(line); m != nil {
			has[m[1]] = true
		}
	}
	return has
}

func readJustfile(dir string) string {
	for _, name := range []string{"justfile", "Justfile", ".justfile"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			return string(data)
		}
	}
	return ""
}

func readFile(p string) string {
	data, _ := os.ReadFile(p)
	return string(data)
}

func isExecutable(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
