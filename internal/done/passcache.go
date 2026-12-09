package done

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"

	"github.com/sebastian-struecker/reeve/internal/slots"
	"github.com/sebastian-struecker/reeve/internal/state"
)

// passCache keeps the lint and test steps that passed on HEAD's tree, so a
// rerun on the same tree (the agent only answered findings, or the human
// reruns to approve) doesn't run them again. Audits always run: they read
// advisories outside the repo. Like reeve's other records it stops honest
// waste, not a forger.
type passCache struct {
	mu   sync.Mutex
	path string
	data passes
}

// passes is the file: one tree's passed steps; another tree starts afresh.
type passes struct {
	Tree string   `json:"tree"`
	Keys []string `json:"keys"`
}

func openPassCache(path, tree string) *passCache {
	c := &passCache{path: path}
	if found, err := state.ReadJSON(path, &c.data); !found || err != nil || c.data.Tree != tree {
		c.data = passes{Tree: tree}
	}
	return c
}

// cacheable: the slots whose result only the tree decides.
func cacheable(slot string) bool { return slot == "test" || slot == "lint" }

// stepKey: a step's slot, folder, command line and reeve's version, on the
// cache's tree.
func stepKey(version string, st slots.Step) string {
	h := sha256.Sum256([]byte(strings.Join([]string{version, st.Slot, st.Line.Dir, st.Line.Run}, "\x00")))
	return hex.EncodeToString(h[:])
}

func (c *passCache) has(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Contains(c.data.Keys, key)
}

func (c *passCache) add(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !slices.Contains(c.data.Keys, key) {
		c.data.Keys = append(c.data.Keys, key)
	}
	return state.WriteJSON(c.path, c.data)
}

const passedBefore = "passed on this tree before"

// cachedStep runs st unless it passed on this tree before, and records a pass.
func (r *run) cachedStep(name string, st slots.Step) func() Step {
	run := func() Step { return r.d.step(name, r.slotStep(st)) }
	if r.passes == nil || !cacheable(st.Slot) {
		return run
	}
	key := stepKey(r.o.Version, st)
	return func() Step {
		if r.passes.has(key) {
			return Step{Name: name, Status: OK, Note: passedBefore}
		}
		s := run()
		if s.Status == OK && !s.MayFail {
			if err := r.passes.add(key); err != nil {
				s.Note = strings.TrimSpace(s.Note + " (pass not kept: " + err.Error() + ")")
			}
		}
		return s
	}
}
