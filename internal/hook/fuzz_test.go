package hook

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/state"
	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// rolls are n inputs for disguise, the same on every run.
func rolls(n int) [][]byte {
	r := rand.New(rand.NewPCG(1, 2))
	out := make([][]byte, n)
	for i := range out {
		out[i] = make([]byte, r.IntN(120))
		for j := range out[i] {
			out[i][j] = byte(r.Uint32())
		}
	}
	return out
}

// However a blocked command is quoted, wrapped or nested, the guards block
// it when bash would run it, and leave it alone when it is only text.
func FuzzGuardSeesThroughDisguise(f *testing.F) {
	for _, data := range rolls(2000) {
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		script, argv, runs := disguise(&dice{data})
		facts := newFacts(t, goodConfig)
		facts.mainFiles = []string{"a_test.go"}
		if got := denied(facts.pre(bashPayload(t, root, script))); got != runs {
			t.Errorf("%q: blocked %v, want %v, in:\n%s", argv, got, runs, script)
		}
	})
}

// No text makes the guards panic, and none hides a blocked command before
// it or, quoted, after it.
func FuzzGuardAnyText(f *testing.F) {
	for _, s := range []string{"", "$(`", "<<EOF\n$(", "'", "$'\\", "${x:-$(", "env -S x", "<<-'a b'\n\ta b\n"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		facts := newFacts(t, goodConfig)
		facts.pre(bashPayload(t, root, s))
		for _, script := range []string{
			"git push\n" + s,
			": " + runx.ShellQuote(s) + "\ngit push",
			"echo \"$(echo " + runx.ShellQuote(s) + ")\"; git push",
		} {
			if !denied(facts.pre(bashPayload(t, root, script))) {
				t.Errorf("git push let through in %q", script)
			}
		}
	})
}

// The one command the agent asks the human with reads back as exactly its
// words, whatever the branch and the item are called.
func FuzzSessionAskIsOneCommand(f *testing.F) {
	f.Add("fix/tidy", "a_test.go")
	f.Add("it's", "a'; git push #\n$(x)`y`\u202e\x00\xff")
	f.Fuzz(func(t *testing.T, branch, file string) {
		p := state.Pending{Items: []state.Item{state.TestItem(file, nil)}}
		a, why := state.DecideSessionAsk(branch, "", p, nil)
		if why != "" {
			return // too long to read in a prompt
		}
		want := []string{"reeve", "approve", "--in-session", "--id", a.ID, "--what", a.Summary, branch}
		if got := ParseCommands(a.Command); len(got) != 1 || !slices.Equal(got[0].Words, want) || len(got[0].Redirects) > 0 {
			t.Errorf("%q reads as %+v", a.Command, got)
		}
	})
}

// The boundary is bash: it runs a disguised command exactly when disguise
// says so, which is what the fuzz test above holds the guards to.
// Other rolls may disagree: after a heredoc in $(…), bash 5.2 can lose the
// next ";", and so not run what follows it.
func TestDisguiseMatchesBash(t *testing.T) {
	testenv.Integration(t)
	if runtime.GOOS != "linux" {
		t.Skip("the scripts need GNU timeout and xargs, and a newer bash than macOS has")
	}
	t.Parallel()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a_test.go"), "")
	write(t, filepath.Join(dir, "sub", "x"), "")
	for _, name := range []string{"git", "reeve", "rm"} {
		stub := "#!/bin/sh\n[ -e a_test.go ] && { printf '%s ' " + name + " \"$@\"; echo; } >>\"$LOG\"\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, data := range rolls(200) {
		script, argv, runs := disguise(&dice{data})
		log := filepath.Join(dir, "log")
		cmd := exec.Command("bash", "-c", script)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG="+log)
		out, _ := cmd.CombinedOutput() // the exit code is the script's own
		ran, _ := os.ReadFile(log)
		os.Remove(log)
		if got := slices.Contains(strings.Split(string(ran), "\n"), strings.Join(argv, " ")+" "); got != runs {
			t.Errorf("%q: bash ran it %v, want %v, in:\n%s\n%s", argv, got, runs, script, out)
		}
	}
}
