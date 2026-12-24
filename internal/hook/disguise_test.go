package hook

import (
	"fmt"
	"strings"
)

// dice turns fuzz input into choices; it rolls 0 once the input runs out.
type dice struct{ data []byte }

func (d *dice) roll(n int) int {
	if len(d.data) == 0 {
		return 0
	}
	v := int(d.data[0]) % n
	d.data = d.data[1:]
	return v
}

// blockedCommands are commands the guards block however they are written.
var blockedCommands = [][]string{
	{"git", "push"},
	{"git", "-C", ".", "push", "origin", "HEAD"},
	{"git", "--no-pager", "push"},
	{"git", "--attr-source", "HEAD", "push"},
	{"git", "commit", "--no-verify"},
	{"git", "commit", "-an"},
	{"git", "-c", "core.hooksPath=x", "commit"},
	{"git", "config", "core.hooksPath", "x"},
	{"git", "remote", "set-url", "origin", "x"},
	{"reeve", "done", "--skip-review"},
	{"rm", "a_test.go"}, // on main, in the folder the script starts in
}

// disguise writes a blocked command as a bash script in the way d picks. runs
// says whether bash runs the command, or only handles its text.
func disguise(d *dice) (script string, argv []string, runs bool) {
	argv = blockedCommands[d.roll(len(blockedCommands))]
	script, runs = simpleCommand(d, argv), true
	for i := range d.roll(4) {
		c := scriptSettings[d.roll(len(scriptSettings))]
		script = c.wrap(d, script, fmt.Sprintf("EOF%d", i))
		runs = runs && !c.data
	}
	return script, argv, runs
}

// simpleCommand writes argv behind the wrappers bash and the PATH run it
// through, with its words quoted and redirects between them.
func simpleCommand(d *dice, argv []string) string {
	var words []string
	pick := func(options ...string) {
		if o := options[d.roll(len(options))]; o != "" {
			words = append(words, o)
		}
	}
	pick("", "", "time", "!")
	pick("", "", "A=1", "A="+quote(d, "x y"))
	pick("", "", "command", "exec")
	pick("", "", "env", "env -u B", "env C=1", "env -i PATH=\"$PATH\" LOG=\"$LOG\"")
	pick("", "", "nohup", "nice -n 5", "timeout 60", "timeout -k 5 60", "xargs -n 1")
	for _, a := range argv {
		words = append(words, quote(d, a))
	}
	var b strings.Builder
	for i, w := range words {
		if i > 0 {
			b.WriteString([]string{" ", "  ", "\t", " \\\n"}[d.roll(4)])
		}
		b.WriteString(w)
		if i >= len(words)-len(argv) {
			b.WriteString([]string{"", "", "", " 2>&1", ">/dev/null", " 2>/dev/null", " </dev/null", " &>/dev/null"}[d.roll(8)])
		}
	}
	return b.String()
}

const plainChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_./=-"

// quote writes s as one bash word, in pieces quoted each in its own way.
func quote(d *dice, s string) string {
	var b strings.Builder
	for s != "" {
		n := len(s)
		if d.roll(2) == 1 {
			n = 1 + d.roll(len(s))
		}
		b.WriteString(quotePiece(d.roll(7), s[:n]))
		s = s[n:]
	}
	return b.String()
}

func quotePiece(style int, s string) string {
	inDouble := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`").Replace(s)
	switch {
	case style == 0 && strings.Trim(s, plainChars) == "":
		return s
	case style == 1 && !strings.Contains(s, "\n"):
		var b strings.Builder
		for i := range len(s) {
			b.WriteString(`\` + s[i:i+1])
		}
		return b.String()
	case style == 2:
		return `"` + inDouble + `"`
	case style == 3:
		return `$"` + inDouble + `"`
	case style == 4:
		var b strings.Builder
		for i := range len(s) {
			fmt.Fprintf(&b, `\x%02x`, s[i])
		}
		return "$'" + b.String() + "'"
	case style == 5:
		return "''\\\n'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// setting puts a script inside another; data ones only handle its text. eof
// is a heredoc delimiter the script doesn't hold.
type setting struct {
	data bool
	wrap func(d *dice, s, eof string) string
}

func around(before, after string) setting {
	return setting{wrap: func(_ *dice, s, _ string) string { return before + s + after }}
}

func quotedAfter(before string, data bool) setting {
	return setting{data, func(d *dice, s, _ string) string { return before + quote(d, s) }}
}

// A newline ends the script inside each: a heredoc may end it.
var scriptSettings = []setting{
	around("true; ", ""), around("true && { ", "\n}"), around("false || { ", "\n}"), around("true | { ", "\n}"),
	around("{ ", "\n} | cat"), around("{ ", "\n} &\nwait"), around("( ", "\n)"),
	around("if true; then ", "\nfi"), around("if ", "\nthen :; fi"),
	around("while ", "\ndo break; done"), around("for i in 1; do ", "\ndone"),
	around("case x in x) ", "\n;; esac"),
	around("f() { ", "\n}; f"), around("function f { ", "\n}; f"),
	around("echo $( ", "\n)"), around(`echo "$( `, "\n)\""), around("x=$( ", "\n)"), around("{ cat <( ", "\n); wait $!; }"),
	around(`echo "${unset:-$( `, "\n)}\""), around("echo $(( 1 + 0$( ", "\n) ))"), around("[[ -n $( ", "\n) ]]"),
	around("echo \"${x#'}'}\"; ", ""),
	// A cd in a subshell moves nothing after it.
	around("( cd sub ); ", ""), around("echo $( cd sub && pwd ); ", ""), around("x=${x:-$( cd sub && pwd )}; ", ""),
	around("x=${unset:-$( { true; }; cd sub && pwd )}; ", ""), around("echo \"${unset:-$( { :; }; ", "\n)}\""),
	around("echo `cd sub` $(( 1 + 0$( cd sub ) )); ", ""), around("bash -c 'cd sub'; ", ""), around("echo $( (cd sub) ); ", ""),
	{wrap: func(_ *dice, s, eof string) string { return "cat <<" + eof + "\n$( cd sub )\n" + eof + "\n" + s }},
	{wrap: func(_ *dice, s, eof string) string { return "bash -s a <<'" + eof + "'\ncd sub\n" + eof + "\n" + s }},
	around("echo \"$( case x in esac )\" ${x/{/a}; ", ""), around("echo $( command case x in ); ", ""),
	around("# don't\n", ""), around("echo hi # \"\n", ""), around("echo it\\'s; ", ""), around("echo $#; ", ""),
	{wrap: func(_ *dice, s, _ string) string {
		return "echo `" + strings.NewReplacer(`\`, `\\`, "`", "\\`", "$", `\$`).Replace(s) + "\n`"
	}},
	{wrap: func(_ *dice, s, eof string) string { return "cat <<'" + eof + "'\nit's\n" + eof + "\n" + s }},
	{wrap: func(_ *dice, s, eof string) string { return "bash <<'" + eof + "'\n" + s + "\n" + eof }},
	{wrap: func(_ *dice, s, eof string) string { return "cat <<" + eof + "\n$(" + s + "\n)\n" + eof }},
	quotedAfter("bash -c ", false), quotedAfter("bash -eo pipefail -c ", false), quotedAfter("bash -login --norc -c ", false), quotedAfter("bash +e -c -- ", false), quotedAfter("eval ", false), quotedAfter("bash <<< ", false), quotedAfter("bash -s a <<< ", false),

	quotedAfter("echo ", true), quotedAfter("git commit -m ", true), quotedAfter("x=", true),
	{true, func(_ *dice, s, eof string) string {
		return "cat <<" + eof + "\n" + strings.NewReplacer(`\`, `\\`, "$", `\$`, "`", "\\`").Replace(s) + "\n" + eof
	}},
	{true, func(_ *dice, s, eof string) string { return "cat <<'" + eof + "'\n" + s + "\n" + eof }},
	{true, func(_ *dice, s, _ string) string { return ": # " + strings.ReplaceAll(s, "\n", " ") + "\n:" }},
}
