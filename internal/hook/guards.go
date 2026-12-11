package hook

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// PreToolUse guards catch honest mistakes; every reason says what to do instead.

const reportAndStop = " If that doesn't fit the task, report to the human and stop."

func reasonPush() string {
	return "reeve: `git push` is blocked in a reeve session. Work ends with `reeve done`, which runs the checks and the review and then pushes the branch." + reportAndStop
}

func reasonNoVerify() string {
	return "reeve: skipping git hooks (`--no-verify`, `git commit -n`) is blocked in a reeve session. Fix what the hook reports and commit again." + reportAndStop
}

func reasonHumanFlag(flag string) string {
	return fmt.Sprintf("reeve: `%s` is a human-only flag: only the human may skip a step, from their own terminal. Run the command without it.", flag) + reportAndStop
}

func reasonHumanCommand(cmd string) string {
	return fmt.Sprintf("reeve: `%s` is human-only. Ask the human to run it in their own terminal.", cmd) + reportAndStop
}

func reasonBare(cmd, redirect string) string {
	if strings.TrimSpace(redirect) == "" {
		redirect = "Use `reeve test` instead."
	}
	return fmt.Sprintf("reeve: `%s` is a bare command in this repo (.reeve/config.yaml on main): %s", cmd, redirect)
}

func reasonEnvSplit() string {
	return "reeve: reeve can't check what `env -S` runs here: its value expands a variable or isn't one env accepts. Run the command without `env -S`." + reportAndStop
}

func commandGuards(c *call, cmds []Cmd) string {
	for _, cmd := range cmds {
		if cmd.Unchecked {
			return reasonEnvSplit()
		}
		if key, ok := gitConfigTamper(cmd); ok {
			return reasonGitConfig(key)
		}
		if what, ok := gitRemoteTamper(cmd); ok {
			return reasonGitRemote(what)
		}
		if len(cmd.Words) == 0 {
			continue
		}
		if reason := policyGuards(c.f.settings(), cmd.Words); reason != "" {
			return reason
		}
	}
	return ""
}

// policyGuards are the built-in rules and the repo's settings, on a command's words.
func policyGuards(s *config.Settings, w []string) string {
	name := filepath.Base(w[0])
	if hasNoVerify(name, w) {
		return reasonNoVerify()
	}
	if name == "git" {
		if sub, _ := gitSub(w[1:]); sub == "push" {
			return reasonPush()
		}
	}
	for _, hc := range s.Guards.HumanOnly.Commands {
		if matchCommand(w, hc) {
			return reasonHumanCommand(hc)
		}
	}
	if name == "reeve" {
		if f, ok := humanOnlyFlag(w[1:], s.Guards.HumanOnly.Flags); ok {
			return reasonHumanFlag(f)
		}
	}
	for bare, redirect := range s.Bare {
		if matchCommand(w, bare) {
			return reasonBare(bare, redirect)
		}
	}
	return ""
}

// flags are written with their dashes.
func humanOnlyFlag(args, flags []string) (string, bool) {
	for _, name := range textx.FlagNames(args) {
		for _, f := range flags {
			if name == strings.TrimLeft(f, "-") {
				return f, true
			}
		}
	}
	return "", false
}

// matchCommand matches the program's base name, then pattern's other words as
// the next arguments ("go build").
func matchCommand(words []string, pattern string) bool {
	pw := strings.Fields(pattern)
	if len(pw) == 0 || len(words) < len(pw) || filepath.Base(words[0]) != pw[0] {
		return false
	}
	for i := 1; i < len(pw); i++ {
		if words[i] != pw[i] {
			return false
		}
	}
	return true
}

// hasNoVerify also catches abbreviations git accepts (--no-verif) and commit's
// -n; other programs may mention the flag freely.
func hasNoVerify(name string, w []string) bool {
	if name != "git" {
		return false
	}
	for _, a := range w[1:] {
		if a == "--" {
			break
		}
		flag, _, _ := strings.Cut(a, "=")
		if len(flag) >= len("--no-v") && strings.HasPrefix("--no-verify", flag) {
			return true
		}
	}
	sub, args := gitSub(w[1:])
	if sub != "commit" {
		return false
	}
	for _, a := range args {
		if a == "--" {
			break
		}
		if len(a) < 2 || a[0] != '-' || a[1] == '-' {
			continue
		}
		// A cluster of short flags: letters up to one that takes a value.
		for _, ch := range a[1:] {
			if ch == 'n' {
				return true
			}
			if strings.ContainsRune("mFCctSu", ch) {
				break
			}
		}
	}
	return false
}

var gitGlobalWithValue = map[string]bool{
	"-C": true, "-c": true, "--git-dir": true, "--work-tree": true,
	"--namespace": true, "--config-env": true, "--super-prefix": true,
}

func gitSub(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			return a, args[i+1:]
		}
		if gitGlobalWithValue[a] {
			i++
		}
	}
	return "", nil
}

var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true}

var reserved = map[string]bool{
	"!": true, "{": true, "}": true, "if": true, "then": true, "else": true,
	"elif": true, "fi": true, "do": true, "done": true, "while": true,
	"until": true,
}

// effective strips assignments, reserved words and wrappers from the front,
// and reads scripts given to `sh -c`, `eval` or a shell's heredoc as commands too.
func effective(cmds []Cmd) []Cmd {
	return effectiveDepth(cmds, 0)
}

func effectiveDepth(cmds []Cmd, depth int) []Cmd {
	var out []Cmd
	for _, c := range cmds {
		var ok bool
		c.Words, c.Stripped, ok = stripWrappers(c.Words)
		c.Unchecked = !ok
		out = append(out, c)
		if depth >= 3 || len(c.Words) == 0 {
			continue
		}
		name := filepath.Base(c.Words[0])
		switch {
		case name == "eval":
			out = append(out, effectiveDepth(ParseCommands(strings.Join(c.Words[1:], " ")), depth+1)...)
		case shells[name]:
			if script, ok := shellScript(c); ok {
				out = append(out, effectiveDepth(ParseCommands(script), depth+1)...)
			}
		}
	}
	return out
}

// shellScript is -c's argument or, without a script file, the heredoc or here-string.
func shellScript(c Cmd) (string, bool) {
	args := c.Words[1:]
	for i, a := range args {
		if a == "--" || a == "-" || !strings.HasPrefix(a, "-") {
			break
		}
		if !strings.HasPrefix(a, "--") && strings.ContainsRune(a[1:], 'c') {
			if i+1 < len(args) {
				return args[i+1], true
			}
			return "", false
		}
	}
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			return "", false // a script file: not read
		}
	}
	for _, r := range c.Redirects {
		switch r.Op {
		case "<<", "<<-":
			return r.Body, true
		case "<<<":
			return r.Target, true
		}
	}
	return "", false
}

// wrapperOpts lists each wrapper's options: true for one that takes a value,
// false for a long one that doesn't, so an abbreviation (--uns for --unset)
// is read only when it names one option, as getopt_long reads it. An option
// a wrapper doesn't know makes it fail, so it runs nothing.
var wrapperOpts = map[string]map[string]bool{
	"env": {"-u": true, "--unset": true, "-C": true, "--chdir": true, "-S": true, "--split-string": true, "-P": true, "-a": true, "--argv0": true,
		"--ignore-environment": false, "--null": false, "--block-signal": false, "--default-signal": false, "--ignore-signal": false,
		"--list-signal-handling": false, "--debug": false, "--help": false, "--version": false},
	"command": {},
	"builtin": {},
	"exec":    {"-a": true},
	"nohup":   {"--help": false, "--version": false},
	"time":    {"-o": true, "--output": true, "-f": true, "--format": true, "--append": false, "--portability": false, "--verbose": false, "--quiet": false, "--help": false, "--version": false},
	"nice":    {"-n": true, "--adjustment": true, "--help": false, "--version": false},
	"sudo": {"-u": true, "-g": true, "-C": true, "-D": true, "-h": true, "-p": true, "-r": true, "-t": true, "-U": true, "-T": true, "-R": true,
		"--user": true, "--group": true, "--close-from": true, "--chdir": true, "--host": true, "--prompt": true, "--role": true, "--type": true,
		"--other-user": true, "--command-timeout": true, "--chroot": true,
		"--askpass": false, "--background": false, "--bell": false, "--preserve-env": false, "--edit": false, "--set-home": false, "--help": false,
		"--login": false, "--remove-timestamp": false, "--reset-timestamp": false, "--list": false, "--non-interactive": false,
		"--preserve-groups": false, "--stdin": false, "--shell": false, "--version": false, "--validate": false},
	"timeout": {"-s": true, "--signal": true, "-k": true, "--kill-after": true, "--foreground": false, "--preserve-status": false, "--verbose": false,
		"--help": false, "--version": false},
	"xargs": {"-I": true, "-n": true, "-L": true, "-P": true, "-d": true, "-E": true, "-s": true, "-a": true,
		"--arg-file": true, "--delimiter": true, "--max-args": true, "--max-chars": true, "--max-procs": true, "--process-slot-var": true,
		"--null": false, "--eof": false, "--replace": false, "--max-lines": false, "--interactive": false, "--verbose": false,
		"--show-limits": false, "--no-run-if-empty": false, "--exit": false, "--open-tty": false, "--help": false, "--version": false},
}

// stripWrappers returns the command under the wrappers and the words it
// dropped. They are listed, not counted, as an -S value can split into more
// words than it replaces. ok is false for an -S value it can't read.
func stripWrappers(w []string) (rest, dropped []string, ok bool) {
	for len(w) > 0 {
		head := w[0]
		if reserved[head] || isAssignment(head) {
			dropped, w = append(dropped, head), w[1:]
			continue
		}
		if head == "function" { // function NAME { …; }: the body follows the name
			n := min(2, len(w))
			dropped, w = append(dropped, w[:n]...), w[n:]
			continue
		}
		opts, wrapper := wrapperOpts[filepath.Base(head)]
		if !wrapper {
			return w, dropped, true
		}
		var opt []string
		w, opt, ok = skipOptions(w[1:], opts)
		dropped = append(append(dropped, head), opt...)
		if !ok {
			return nil, dropped, false
		}
		if filepath.Base(head) == "timeout" && len(w) > 0 {
			dropped, w = append(dropped, w[0]), w[1:] // the duration
		}
	}
	return w, dropped, true
}

// skipOptions drops a wrapper's options and their values. env's -S value
// is a command line: its words take its place, options first, as env reads
// them (env -S 'git push'). ok is false for a value with a $, whose words
// depend on the variables, or one env refuses.
func skipOptions(w []string, opts map[string]bool) (rest, dropped []string, ok bool) {
	for len(w) > 0 && strings.HasPrefix(w[0], "-") {
		dropped = append(dropped, w[0])
		if w[0] == "--" {
			return w[1:], dropped, true
		}
		o, v, inWord := option(w[0], opts)
		w = w[1:]
		if o == "" {
			continue
		}
		if !inWord {
			if len(w) == 0 {
				return nil, dropped, true // the option ends the command
			}
			v, w = w[0], w[1:]
			dropped = append(dropped, v)
		}
		if o == "-S" || o == "--split-string" {
			split, ok := envSplit(v)
			if !ok || strings.Contains(v, "$") {
				return nil, dropped, false
			}
			w = append(split, w...)
		}
	}
	return w, dropped, true
}

func isAssignment(w string) bool {
	name, _, ok := strings.Cut(w, "=")
	if !ok || name == "" {
		return false
	}
	for i, c := range name {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
