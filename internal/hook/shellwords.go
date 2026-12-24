package hook

import (
	"slices"
	"strings"
)

// A best-effort reader of Bash tool calls that respects quotes, so `echo "git
// push"` is an echo. It guards against honest mistakes, not an adversary.

type Redirect struct {
	Op     string // ">", ">>", ">|", "&>", "&>>", "<", "<<", "<<-", "<<<", "<>", ">&", "<&"
	Target string // a heredoc's delimiter
	Body   string // a heredoc's text
	Raw    bool   // a heredoc with a quoted delimiter: the shell expands nothing in it
}

// Cmd's words are unquoted, but words built from $(…) or ${…} keep the raw text.
// Stripped holds what effective took off the front: assignments, wrappers and
// their options (`CLAUDECODE= `, `env -u X`).
// Bare names the words with an unquoted $(…), ${…}, $VAR or `…`: the shell
// splits what those give into more words.
// Globs gives, for a word with quoted glob characters, the pattern the shell
// matches: 'app/[id]'/* is app/\[id\]/*.
// Enter and Leave count the subshells that open before it and close after
// it: a cd inside one doesn't move the commands that follow.
// EnvSplit marks a command under env -S, which the guards block.
type Cmd struct {
	Words     []string
	Redirects []Redirect
	Stripped  []string
	Bare      map[string]bool
	Globs     map[string]string
	EnvSplit  bool
	Enter     int
	Leave     int
}

// subshell marks cmds as run in a subshell of their own.
func subshell(cmds []Cmd) []Cmd {
	if len(cmds) > 0 {
		cmds[0].Enter++
		cmds[len(cmds)-1].Leave++
	}
	return cmds
}

// ParseCommands lists commands from substitutions before the command holding
// them. It never fails: unbalanced quotes run to the end of the text.
func ParseCommands(s string) []Cmd {
	p := &parser{src: s, pendRedi: -1}
	p.parse()
	return p.out
}

type parser struct {
	src string
	i   int
	out []Cmd

	cur      Cmd
	word     strings.Builder
	pat      strings.Builder // the word as a glob: quoted glob characters escaped
	inWord   bool            // a word has started (quotes can make an empty word)
	bare     bool            // the word has an unquoted expansion
	quoted   bool            // the word has a quoted part
	pendRedi int             // index in cur.Redirects waiting for its target, or -1
	heredocs []heredocRef

	inSub  bool    // reading the inside of $(…) or <(…): a ')' that closes no paren ends it
	parens []paren // open parentheses
	cases  int     // open case commands, whose patterns end in a ')' too
	plain  bool    // don't count cases: one was never closed
	closed bool    // the closing ')' was read
}

// paren is an open '(': how many commands and open cases came before it.
type paren struct{ cmds, cases int }

// sub uses a parser of its own, so quotes and heredocs inside the substitution
// are read as the shell reads them.
func (p *parser) sub(start int) string {
	s := &parser{src: p.src, i: start, pendRedi: -1, inSub: true, plain: p.plain}
	s.parse()
	if !s.closed && s.cases > 0 { // what looked like a case wasn't one
		s = &parser{src: p.src, i: start, pendRedi: -1, inSub: true, plain: true}
		s.parse()
	}
	p.out = append(p.out, subshell(s.out)...)
	end := min(s.i, len(p.src)) // an unclosed quote inside reads past the end
	p.i = end
	if s.closed {
		end--
	}
	return p.src[start:end]
}

// heredocRef's cmd is an index in out, or -1 for the command being read.
type heredocRef struct{ cmd, red int }

func (p *parser) parse() {
	for p.i < len(p.src) && !p.closed {
		p.step(p.src[p.i])
	}
	p.endWord()
	p.endCmd()
}

// step reads what starts at p.i, where the shell would see c.
func (p *parser) step(c byte) {
	switch {
	case c == ' ' || c == '\t':
		p.endWord()
		p.i++
	case c == '\n':
		p.endWord()
		p.endCmd()
		p.i++
		p.readHeredocs()
	case c == '#' && !p.inWord:
		for p.i < len(p.src) && p.src[p.i] != '\n' {
			p.i++
		}
	case c == ';' || c == '|' || c == '(' || c == ')':
		p.operator(c)
	case c == '&':
		p.ampersand()
	case c == '<' || c == '>':
		p.angle()
	case c == '\\':
		p.backslash()
	case c == '\'':
		p.singleQuoted()
	case c == '"':
		p.doubleQuoted()
	case c == '`':
		p.inWord, p.bare = true, true
		p.i++
		p.backquoted()
	case c == '$':
		p.inWord = true
		p.bare = p.bare || !p.dollarQuote()
		p.dollar()
	default:
		p.inWord = true
		p.add(p.src[p.i : p.i+1])
		p.i++
	}
}

// add is unquoted text, which the shell globs.
func (p *parser) add(s string) {
	p.word.WriteString(s)
	p.pat.WriteString(s)
}

// addQuoted is quoted text, whose glob characters match themselves.
func (p *parser) addQuoted(s string) {
	p.quoted = true
	p.word.WriteString(s)
	p.pat.WriteString(quoteMeta(s))
}

func (p *parser) operator(c byte) {
	p.endWord()
	p.endCmd()
	p.i++
	switch c {
	case '(':
		p.parens = append(p.parens, paren{len(p.out), p.cases})
	case ')':
		p.closeParen()
	}
	if c == '|' && p.i < len(p.src) && (p.src[p.i] == '|' || p.src[p.i] == '&') {
		p.i++
	}
}

// closeParen: a ')' ends a case pattern, a ( … ) or the substitution.
func (p *parser) closeParen() {
	n := len(p.parens)
	switch {
	case n == 0:
		p.closed = p.inSub && p.cases == 0
	case p.cases <= p.parens[n-1].cases:
		subshell(p.out[p.parens[n-1].cmds:])
		p.parens = p.parens[:n-1]
	}
}

func (p *parser) ampersand() {
	if p.i+1 < len(p.src) && p.src[p.i+1] == '>' { // &> and &>>
		p.endWord()
		p.redirect()
		return
	}
	p.endWord()
	p.endCmd()
	p.i++
	if p.i < len(p.src) && p.src[p.i] == '&' {
		p.i++
	}
}

func (p *parser) angle() {
	if p.inWord && (p.quoted || !allDigits(p.word.String())) {
		p.endWord()
	} else {
		p.word.Reset() // an fd number like 2>
		p.pat.Reset()
		p.inWord = false
	}
	if p.i+1 < len(p.src) && p.src[p.i+1] == '(' { // process substitution
		p.sub(p.i + 2)
		p.inWord = true
		p.add("<(…)")
		return
	}
	p.redirect()
}

func (p *parser) nested(body string) {
	p.out = append(p.out, subshell(ParseCommands(body))...)
}

// The redirect's target is the next word.
func (p *parser) redirect() {
	ops := []string{"&>>", "&>", "<<<", "<<-", "<<", "<>", "<&", "<", ">>", ">|", ">&", ">"}
	for _, op := range ops {
		if strings.HasPrefix(p.src[p.i:], op) {
			p.i += len(op)
			p.cur.Redirects = append(p.cur.Redirects, Redirect{Op: op})
			p.pendRedi = len(p.cur.Redirects) - 1
			if op == "<<" || op == "<<-" {
				p.heredocs = append(p.heredocs, heredocRef{cmd: -1, red: p.pendRedi})
			}
			return
		}
	}
	p.i++
}

func (p *parser) endWord() {
	if !p.inWord {
		return
	}
	w, pat := p.word.String(), p.pat.String()
	p.word.Reset()
	p.pat.Reset()
	bare, quoted := p.bare, p.quoted
	p.inWord, p.bare, p.quoted = false, false, false
	if p.pendRedi >= 0 {
		rd := &p.cur.Redirects[p.pendRedi]
		rd.Target, rd.Raw = w, quoted && strings.HasPrefix(rd.Op, "<<") && rd.Op != "<<<"
		p.pendRedi = -1
		return
	}
	p.cur.Words = append(p.cur.Words, w)
	// Keyed by the word, so 'a*' and a* in one command share the escaped
	// pattern; the guard also reads every word as a glob, so that only adds.
	if pat != w {
		if p.cur.Globs == nil {
			p.cur.Globs = map[string]string{}
		}
		p.cur.Globs[w] = pat
	}
	if bare {
		if p.cur.Bare == nil {
			p.cur.Bare = map[string]bool{}
		}
		p.cur.Bare[w] = true
	}
}

func (p *parser) endCmd() {
	p.countCases()
	if len(p.cur.Words) > 0 || len(p.cur.Redirects) > 0 {
		p.out = append(p.out, p.cur)
		for i := range p.heredocs {
			if p.heredocs[i].cmd < 0 {
				p.heredocs[i].cmd = len(p.out) - 1
			}
		}
	} else {
		p.heredocs = slices.DeleteFunc(p.heredocs, func(h heredocRef) bool { return h.cmd < 0 })
	}
	p.cur = Cmd{}
	p.pendRedi = -1
}

// countCases keeps track of case … esac inside a substitution.
func (p *parser) countCases() {
	w := p.cur.Words
	for len(w) > 0 && (reserved[w[0]] || w[0] == "time" || w[0] == "function") {
		if w[0] == "function" {
			w = w[min(1, len(w)-1):] // its name goes too
		}
		w = w[1:]
	}
	switch {
	case p.plain:
	case len(w) > 2 && w[0] == "case" && w[2] == "in" && (len(w) == 3 || w[3] != "esac"):
		p.cases++
	case len(w) > 0 && w[0] == "esac" && p.cases > 0:
		p.cases--
	}
}

// Heredoc bodies start after the newline that ended their command.
func (p *parser) readHeredocs() {
	for _, ref := range p.heredocs {
		h := &p.out[ref.cmd].Redirects[ref.red]
		var body strings.Builder
		for p.i < len(p.src) {
			end := strings.IndexByte(p.src[p.i:], '\n')
			line := p.src[p.i:]
			if end >= 0 {
				line = p.src[p.i : p.i+end]
				p.i += end + 1
			} else {
				p.i = len(p.src)
			}
			check := line
			if h.Op == "<<-" {
				check = strings.TrimLeft(line, "\t")
			}
			if check == h.Target {
				break
			}
			body.WriteString(line)
			body.WriteByte('\n')
		}
		h.Body = body.String()
		if !h.Raw {
			p.expansions(h.Body) // last: it moves p.out, which h points into
		}
	}
	p.heredocs = nil
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
