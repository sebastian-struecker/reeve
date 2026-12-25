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

func reasonHookCommand() string {
	return "reeve: `reeve hook` is only for your tool's plugin: what it reads counts as what the tool did and what the human answered. Work with reeve's other commands." + reportAndStop
}

func reasonBare(cmd, redirect string) string {
	if strings.TrimSpace(redirect) == "" {
		redirect = "Use `reeve test` instead."
	}
	return fmt.Sprintf("reeve: `%s` is a bare command in this repo (.reeve/config.yaml on main): %s", cmd, redirect)
}

func reasonEnvSplit() string {
	return "reeve: `env -S` is blocked: reeve doesn't read its value as env does. Run the command without `env -S`." + reportAndStop
}

func commandGuards(c *call, cmds []Cmd) string {
	for _, cmd := range cmds {
		if cmd.EnvSplit {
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
	// Not in guards.human_only: reeve refuses those to every process under
	// the agent's tool, and the plugin's own hooks are such processes.
	if matchCommand(w, "reeve hook") {
		return reasonHookCommand()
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
	"--namespace": true, "--config-env": true, "--super-prefix": true, "--attr-source": true,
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
		all := c.Words
		var ok bool
		c.Words, ok = stripWrappers(all)
		c.Stripped, c.EnvSplit = all[:len(all)-len(c.Words)], !ok
		leave := c.Leave
		c.Leave = 0
		out = append(out, c)
		if depth < 3 {
			out = append(out, scriptCmds(c, depth+1)...)
		}
		out[len(out)-1].Leave += leave // after the script c runs
	}
	return out
}

// scriptCmds are the commands of the script an eval or a shell is given;
// only eval's run in the calling shell.
func scriptCmds(c Cmd, depth int) []Cmd {
	if len(c.Words) == 0 {
		return nil
	}
	name := filepath.Base(c.Words[0])
	if name == "eval" {
		return effectiveDepth(ParseCommands(strings.Join(c.Words[1:], " ")), depth)
	}
	if script, ok := shellScript(c); ok && shells[name] {
		return subshell(effectiveDepth(ParseCommands(script), depth))
	}
	return nil
}

// shellScript is -c's argument or, without a script file, the heredoc or here-string.
func shellScript(c Cmd) (string, bool) {
	flags, args := shellOptions(c.Words[1:])
	switch {
	case strings.Contains(flags, "c") && len(args) > 0:
		return args[0], true
	case strings.Contains(flags, "c"):
		return "", false
	case len(args) > 0 && !strings.Contains(flags, "s"):
		return "", false // a script file: not read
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

// bashLongOpts are bash's long options, which one dash may start too; true
// for one that takes a value.
var bashLongOpts = map[string]bool{
	"rcfile": true, "init-file": true, "login": false, "posix": false, "norc": false, "noprofile": false,
	"noediting": false, "restricted": false, "verbose": false, "version": false, "help": false,
	"debug": false, "debugger": false, "dump-strings": false, "dump-po-strings": false, "pretty-print": false,
}

// shellOptions splits a shell's arguments into its one-letter flags and what
// follows the options: -c takes its script from there, not as its value.
func shellOptions(args []string) (flags string, rest []string) {
	for len(args) > 0 {
		a := args[0]
		if a == "--" || a == "-" {
			return flags, args[1:]
		}
		if a == "" || a[0] != '-' && a[0] != '+' {
			break
		}
		args = args[1:]
		takesValue, long := bashLongOpts[strings.TrimLeft(a, "-")]
		values := 0
		switch {
		case takesValue:
			values = 1
		case long || strings.HasPrefix(a, "--"):
		default:
			values = strings.Count(a, "o") + strings.Count(a, "O") // set -o's and shopt's names
			if a[0] == '-' {
				flags += a[1:]
			}
		}
		args = args[min(values, len(args)):]
	}
	return flags, args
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

// stripWrappers returns the command under the wrappers, a tail of w. ok is
// false for env -S, which the guards don't read: rest is then empty.
func stripWrappers(w []string) (rest []string, ok bool) {
	for len(w) > 0 {
		head := w[0]
		switch {
		case reserved[head] || isAssignment(head):
			w = w[1:]
			continue
		case head == "function": // function NAME { …; }: the body follows the name
			w = w[min(2, len(w)):]
			continue
		}
		opts, wrapper := wrapperOpts[filepath.Base(head)]
		if !wrapper {
			return w, true
		}
		if w, ok = skipOptions(w[1:], opts); !ok {
			return nil, false
		}
		if filepath.Base(head) == "timeout" && len(w) > 0 {
			w = w[1:] // the duration
		}
	}
	return w, true
}

// skipOptions drops a wrapper's options and their values; ok is false at
// env's -S, whose value is a command line split by env's own rules.
func skipOptions(w []string, opts map[string]bool) (rest []string, ok bool) {
	for len(w) > 0 && strings.HasPrefix(w[0], "-") {
		if w[0] == "--" {
			return w[1:], true
		}
		o, _, inWord := option(w[0], opts)
		w = w[1:]
		switch {
		case o == "-S" || o == "--split-string":
			return w, false
		case o != "" && !inWord && len(w) > 0:
			w = w[1:]
		}
	}
	return w, true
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
