package claude

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sebastian-struecker/reeve/internal/testenv"

	"github.com/sebastian-struecker/reeve/internal/event"
	"github.com/sebastian-struecker/reeve/internal/testbuild"
)

// TestLatencyRegression is a loose guard, not a budget: best of 3 rounds, so a
// busy machine doesn't fail it. The strict part: warm caches spawn no git.
func TestLatencyRegression(t *testing.T) {
	testenv.Integration(t)
	dist := testbuild.Dist(t)
	bin := filepath.Join(dist, "bin", "reeve")
	guard := hookCommand(t, event.PreToolUse)
	repo := testenv.Repo(t, map[string]string{".reeve/config.yaml": goodConfig})
	cases := []struct {
		name string
		data []byte
		deny bool
	}{
		{"no-op Read", filePayload(t, repo, "Read", filepath.Join(repo, "README")), false},
		{"Bash git push", bashPayload(t, repo, "git push"), true},
		{"Bash writing a new file", bashPayload(t, repo, "printf 'x\\n' > notes/new.txt && git add notes"), false},
		{"Edit of a file", filePayload(t, repo, "Edit", filepath.Join(repo, "ui", "app.css")), false},
		{"Bash append to a file", payload(t, event.PreToolUse, repo, map[string]any{
			"tool_name": "Bash", "tool_input": map[string]any{"command": "cat >> ui/app.css <<'EOF'\nb{}\nEOF"},
		}), false},
	}
	env := countingGit(t, filepath.Dir(bin))
	count := os.Getenv("REEVE_GIT_COUNT")
	timed := func(t *testing.T, cmd *exec.Cmd, data []byte, deny bool) time.Duration {
		t.Helper()
		cmd.Dir, cmd.Env = repo, env
		cmd.Stdin = bytes.NewReader(data)
		var out bytes.Buffer
		cmd.Stdout = &out
		start := time.Now()
		if err := cmd.Run(); err != nil {
			t.Fatalf("reeve hook: %v", err)
		}
		d := time.Since(start)
		if got := bytes.Contains(out.Bytes(), []byte(`"deny"`)); got != deny || !deny && out.Len() != 0 {
			t.Fatalf("output %q, want deny=%v", out.String(), deny)
		}
		return d
	}
	t.Run("guard cost", func(t *testing.T) {
		data := filePayload(t, repo, "Read", filepath.Join(repo, "README"))
		const n = 100
		var direct, guarded []time.Duration
		for range n {
			direct = append(direct, timed(t, exec.Command(bin, "hook", event.PreToolUse), data, false))
			guarded = append(guarded, timed(t, exec.Command(guard[0], guard[1:]...), data, false))
		}
		slices.Sort(direct)
		slices.Sort(guarded)
		t.Logf("no-op Read over %d runs: p50 %v direct, %v through the sh guard", n, direct[n/2], guarded[n/2])
	})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			runOnce := func() time.Duration {
				return timed(t, exec.Command(guard[0], guard[1:]...), c.data, c.deny)
			}
			for range 10 { // warm the page cache and reeve's own caches
				runOnce()
			}
			os.WriteFile(count, nil, 0o644)
			for range 20 {
				runOnce()
			}
			if b, _ := os.ReadFile(count); len(b) > 0 {
				t.Fatalf("20 calls with warm caches spawned git %d times, want 0:\n%s", bytes.Count(b, []byte("\n")), b)
			}
			const n, rounds = 200, 3
			limit := 50 * time.Millisecond
			best := time.Duration(1<<63 - 1)
			for round := 1; round <= rounds && best >= limit; round++ {
				times := make([]time.Duration, n)
				for i := range times {
					times[i] = runOnce()
				}
				slices.Sort(times)
				p50, p95 := times[n/2], times[n*95/100]
				t.Logf("%s, round %d, over %d runs: p50 %v, p95 %v, max %v", c.name, round, n, p50, p95, times[n-1])
				best = min(best, p95)
			}
			if best >= limit {
				t.Fatalf("best p95 of %d rounds %v, want < %v", rounds, best, limit)
			}
		})
	}
}

// countingGit's git logs its arguments to $REEVE_GIT_COUNT.
func countingGit(t *testing.T, reeveDir string) []string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	script := "#!/bin/sh\necho \"$*\" >> \"$REEVE_GIT_COUNT\"\nexec " + real + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REEVE_GIT_COUNT", count)
	sep := string(os.PathListSeparator)
	return append(os.Environ(), "PATH="+dir+sep+reeveDir+sep+os.Getenv("PATH"))
}

func hookCommand(t *testing.T, event string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "providers", "claude", "plugin", "hooks", "hooks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	g := f.Hooks[event]
	if len(g) != 1 || len(g[0].Hooks) != 1 {
		t.Fatalf("%s: %+v", event, g)
	}
	return append([]string{g[0].Hooks[0].Command}, g[0].Hooks[0].Args...)
}

// goodConfig names version 1: this package sits below config, so it can't
// ask for the current one, and every later reeve reads version 1.
const goodConfig = "version: 1\nlevel: standard\n"

func payload(t *testing.T, ev, cwd string, extra map[string]any) []byte {
	t.Helper()
	m := map[string]any{
		"session_id":      "s1",
		"transcript_path": "/nonexistent/t.jsonl",
		"cwd":             cwd,
		"permission_mode": "default",
		"hook_event_name": ev,
	}
	for k, v := range extra {
		m[k] = v
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func bashPayload(t *testing.T, cwd, command string) []byte {
	return payload(t, event.PreToolUse, cwd, map[string]any{
		"tool_name":  "Bash",
		"tool_input": map[string]any{"command": command},
	})
}

func filePayload(t *testing.T, cwd, tool, path string) []byte {
	return payload(t, event.PreToolUse, cwd, map[string]any{
		"tool_name":  tool,
		"tool_input": map[string]any{"file_path": path},
	})
}
