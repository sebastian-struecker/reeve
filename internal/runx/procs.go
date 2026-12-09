package runx

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Ancestors are the command lines of the processes above this one, nearest
// first. One ps call; nil when ps fails.
func Ancestors() []string {
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,args=").Output()
	if err != nil {
		return nil
	}
	return ancestors(string(out), os.Getppid())
}

func ancestors(ps string, pid int) []string {
	return walkUp(parsePS(ps), pid)
}

type proc struct {
	ppid int
	args string
}

// parsePS reads `ps -o pid=,ppid=,args=` lines.
func parsePS(ps string) map[int]proc {
	procs := map[int]proc{}
	for _, line := range strings.Split(ps, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		p, err1 := strconv.Atoi(f[0])
		pp, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue
		}
		// The command line is the rest of the line, spaces and all.
		rest := strings.TrimSpace(line)
		for range 2 {
			rest = strings.TrimSpace(rest[strings.IndexAny(rest, " \t"):])
		}
		procs[p] = proc{pp, rest}
	}
	return procs
}

// walkUp lists the command lines from pid up to below init, stopping at a
// loop, a missing parent or 64 steps.
func walkUp(procs map[int]proc, pid int) []string {
	var out []string
	seen := map[int]bool{}
	for pid > 1 && !seen[pid] && len(out) < 64 {
		seen[pid] = true
		p, ok := procs[pid]
		if !ok {
			break
		}
		out = append(out, p.args)
		pid = p.ppid
	}
	return out
}

// Runs: the command line runs the program name, as itself or under an
// interpreter (`node …/claude`): name, or a path ending in /name, followed
// by a space or the end. A path may hold spaces, so the line isn't split.
func Runs(args, name string) bool {
	for i := 0; ; {
		j := strings.Index(args[i:], name)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(name)
		if (start == 0 || args[start-1] == '/') && (end == len(args) || args[end] == ' ' || args[end] == '\t') {
			return true
		}
		i = start + 1
	}
}
