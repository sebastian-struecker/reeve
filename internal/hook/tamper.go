package hook

import (
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/event"
)

// Guards against turning reeve's own checks off: git settings or files that
// skip or redirect git's hooks. A sandbox keeps the rest out of reach.

func reasonGitConfig(key string) string {
	if strings.HasPrefix(key, "git ") {
		return "reeve: `" + key + "` is blocked in a reeve session: the editor can write any of git's settings, including the ones that skip git's hooks or change where main comes from." + reportAndStop
	}
	return "reeve: setting git's `" + key + "` is blocked in a reeve session: it can skip git's hooks or turn a command into another." + reportAndStop
}

func reasonGitRemote(what string) string {
	return "reeve: `" + what + "` is blocked in a reeve session: it changes which remote git asks for main, or how it reaches it, and reeve lets an agent move main only to that remote's main." + reportAndStop
}

func reasonGitDir(rel string) string {
	return "reeve: `" + rel + "` holds git's hooks, settings or branches, or reeve's own records, so it can't be changed in a reeve session." + reportAndStop
}

// protectedGitPath: what a session may not write in git's own folder: the hooks,
// the settings, the refs (main holds reeve's rules; git commands that move it meet
// the reference-transaction hook) and reeve's records (whose caches the hooks trust).
func (c *call) protectedGitPath(abs string) (string, bool) {
	abs = filepath.Clean(abs)
	for _, dir := range c.f.gitDirs() {
		if dir == "" {
			continue
		}
		rel, err := filepath.Rel(dir, abs)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		first := strings.Split(filepath.ToSlash(rel), "/")[0]
		switch first {
		case "hooks", "reeve", "config", "config.worktree", "refs", "packed-refs", "reftable", ".":
			return filepath.Join(filepath.Base(dir), rel), true
		}
	}
	return "", false
}

// gitDirWrites checks a Write or Edit's file, and what a shell command writes,
// chmods or removes, against protectedGitPath.
func (c *call) gitDirWrites(cmds []Cmd) (string, bool) {
	if c.in.Kind == event.Write {
		if abs, _, _ := c.toolFile(); abs != "" {
			return c.protectedGitPath(abs)
		}
		if c.in.Path != "" {
			p := c.in.Path
			if !filepath.IsAbs(p) {
				p = filepath.Join(c.in.Cwd, p)
			}
			return c.protectedGitPath(p)
		}
		return "", false
	}
	var hit string
	forEachCmd(c.f.resolve, c.in.Cwd, cmds, func(dir string, cmd Cmd) {
		if hit != "" || dir == "" {
			return
		}
		ws := cmdWrites(c.f, dir, cmd)
		if len(cmd.Words) > 0 && filepath.Base(cmd.Words[0]) == "chmod" {
			for _, a := range operands(cmd.Words[1:], nil) {
				ws = append(ws, written{dir, a})
			}
		}
		for _, w := range ws {
			p := w.word
			if !filepath.IsAbs(p) {
				p = filepath.Join(w.dir, p)
			}
			if rel, ok := c.protectedGitPath(p); ok {
				hit = rel
				return
			}
		}
	})
	return hit, hit != ""
}
