package state

import (
	"path/filepath"

	"github.com/sebastian-struecker/reeve/internal/gitx"
)

// Main locates main for FromMain; SHA is "" when it isn't known without git.
type Main struct {
	Work *WorkDir
	Dir  string
	SHA  string
}

// Ref is main's commit when known, else its ref.
func (m Main) Ref() string {
	if m.SHA != "" {
		return m.SHA
	}
	return gitx.BranchRef(gitx.DefaultBranch)
}

type mainCache[T any] struct {
	Commit string `json:"commit"`
	Key    string `json:"key"`
	Data   T      `json:"data"`
}

// FromMain caches load's result in .git/reeve/<name> per main's sha and key
// (callers put their format version in key). The hook runs on every tool call
// and a git process costs about as much as reeve itself, so git runs only when
// main moved. load's bool says whether to cache: only reeve repos get a .git/reeve/.
func FromMain[T any](m Main, name, key string, load func() (T, bool, error)) (T, error) {
	path := filepath.Join(m.Work.Dir, name)
	if m.SHA != "" {
		var c mainCache[T]
		if found, err := ReadJSON(path, &c); found && err == nil && c.Commit == m.SHA && c.Key == key {
			return c.Data, nil
		}
	}
	v, keep, err := load()
	if err != nil || m.SHA == "" || !keep {
		return v, err
	}
	WritePrivateJSON(path, mainCache[T]{Commit: m.SHA, Key: key, Data: v}) // a cache: a failed write only costs a reread
	return v, nil
}
