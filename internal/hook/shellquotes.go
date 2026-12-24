package hook

import "strings"

// The parser's readers of quoted, escaped and substituted text.

func (p *parser) backslash() {
	if p.i+1 >= len(p.src) {
		p.i++
		return
	}
	// Backslash-newline joins lines; it starts no word.
	if p.src[p.i+1] != '\n' {
		p.inWord = true
		p.addQuoted(p.src[p.i+1 : p.i+2])
	}
	p.i += 2
}

func (p *parser) singleQuoted() {
	p.inWord, p.quoted = true, true
	p.i++
	end := strings.IndexByte(p.src[p.i:], '\'')
	if end < 0 {
		end = len(p.src) - p.i
	}
	p.addQuoted(p.src[p.i : p.i+end])
	p.i = min(p.i+end+1, len(p.src))
}

// backquoteEscapes: the shell drops these backslashes before it reads what
// `…` holds, so \` opens a nested one.
var backquoteEscapes = strings.NewReplacer(`\\`, `\`, "\\`", "`", `\$`, `$`)

func (p *parser) backquoted() {
	body := p.until('`')
	p.nested(backquoteEscapes.Replace(body))
	p.add("`" + body + "`")
}

// dollarQuote: $'…' or $"…" starts here, outside double quotes.
func (p *parser) dollarQuote() bool {
	rest := p.src[p.i:]
	return strings.HasPrefix(rest, "$'") || strings.HasPrefix(rest, `$"`)
}

func (p *parser) dollar() {
	rest := p.src[p.i:]
	switch {
	case strings.HasPrefix(rest, "$'"):
		p.ansiC()
	case strings.HasPrefix(rest, `$"`): // "…", translated where a locale has it
		p.i++
		p.doubleQuoted()
	default:
		p.expansion()
	}
}

// expansion reads a $ that opens no quote.
func (p *parser) expansion() {
	rest := p.src[p.i:]
	switch {
	case strings.HasPrefix(rest, "$(("):
		p.i += 2
		body := p.balanced()
		if strings.HasSuffix(body, ")") {
			p.expansions(body)
		} else {
			p.nested(body) // $((a); b): a subshell, not arithmetic
		}
		p.add("$(" + body + ")")
	case strings.HasPrefix(rest, "$("):
		p.add("$(" + p.sub(p.i+2) + ")")
	case strings.HasPrefix(rest, "${"):
		p.i += 2
		p.add("${" + p.parameter() + "}")
	default:
		p.add("$")
		p.i++
	}
}

// expansions lists the commands substituted inside text that isn't a
// command itself: a heredoc, ${…} or arithmetic.
func (p *parser) expansions(text string) {
	in := &parser{src: text, pendRedi: -1, plain: p.plain}
	for in.i < len(text) {
		switch {
		case text[in.i] == '\\':
			in.i += 2
		case text[in.i] == '`':
			in.i++
			in.backquoted()
		case text[in.i] == '$' && !in.dollarQuote():
			in.expansion()
		default:
			in.i++
		}
	}
	p.out = append(p.out, in.out...)
}

// ansiC reads $'…' as bash does: a backslash hides the next character from
// the closing quote, then the escapes inside are decoded; a NUL ends the text.
func (p *parser) ansiC() {
	p.inWord = true
	p.i += 2
	start := p.i
	for p.i < len(p.src) && p.src[p.i] != '\'' {
		if p.src[p.i] == '\\' {
			p.i++
		}
		p.i++
	}
	body := p.src[start:min(p.i, len(p.src))]
	p.i = min(p.i+1, len(p.src)) // past the closing quote, if there is one
	for i := 0; i < len(body); {
		text, next := body[i:i+1], i+1
		if body[i] == '\\' && next < len(body) {
			text, next = ansiCEscape(body, next)
		}
		if nul := strings.IndexByte(text, 0); nul >= 0 {
			p.addQuoted(text[:nul])
			return
		}
		p.addQuoted(text)
		i = next
	}
}

func (p *parser) doubleQuoted() {
	p.inWord, p.quoted = true, true
	p.i++
	for p.i < len(p.src) {
		c := p.src[p.i]
		switch c {
		case '"':
			p.i++
			return
		case '\\':
			if p.i+1 < len(p.src) && strings.IndexByte("\"\\$`\n", p.src[p.i+1]) >= 0 {
				if p.src[p.i+1] != '\n' {
					p.addQuoted(p.src[p.i+1 : p.i+2])
				}
				p.i += 2
				continue
			}
			p.addQuoted(p.src[p.i : p.i+1])
			p.i++
		case '`':
			p.i++
			p.backquoted()
		case '$':
			if p.dollarQuote() { // not special inside "…"
				p.addQuoted("$")
				p.i++
				continue
			}
			p.expansion()
		default:
			p.addQuoted(p.src[p.i : p.i+1])
			p.i++
		}
	}
}

func (p *parser) until(b byte) string {
	start := p.i
	for p.i < len(p.src) && p.src[p.i] != b {
		if p.src[p.i] == '\\' {
			p.i++
		}
		p.i++
	}
	end := min(p.i, len(p.src))
	p.i = min(end+1, len(p.src))
	return p.src[start:end]
}

// parameter reads the rest of a ${…} and lists the commands substituted in
// it. It reads them as it goes: a } or ) inside one doesn't end the ${…}.
func (p *parser) parameter() string {
	start := p.i
	in := &parser{src: p.src, i: p.i, pendRedi: -1, plain: p.plain}
	for in.i < len(in.src) && in.src[in.i] != '}' {
		switch in.src[in.i] {
		case '\\':
			in.i += 2
		case '\'': // inside "…", the shell expands what these hold
			from := in.i + 1
			in.skipSingleQuoted()
			in.expansions(in.src[from:in.i])
		case '"':
			in.doubleQuoted()
		case '`':
			in.i++
			in.backquoted()
		case '$':
			in.dollar()
		default:
			in.i++
		}
	}
	p.out = append(p.out, in.out...)
	end := min(in.i, len(p.src))
	p.i = min(end+1, len(p.src))
	return p.src[start:end]
}

// balanced skips quoted text and nested pairs of parentheses, and the
// closing one.
func (p *parser) balanced() string {
	start, depth := p.i, 1
	for p.i < len(p.src) {
		switch p.src[p.i] {
		case '\\':
			p.i += 2
			continue
		case '\'':
			p.skipSingleQuoted()
			continue
		case '"':
			p.skipDoubleQuoted()
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				body := p.src[start:p.i]
				p.i++
				return body
			}
		}
		p.i++
	}
	end := min(p.i, len(p.src))
	p.i = end
	return p.src[start:end]
}

// skipSingleQuoted moves past the closing quote, or to the end without one.
func (p *parser) skipSingleQuoted() {
	if end := strings.IndexByte(p.src[p.i+1:], '\''); end >= 0 {
		p.i += end + 2
		return
	}
	p.i = len(p.src)
}

// skipDoubleQuoted stops on the closing quote.
func (p *parser) skipDoubleQuoted() {
	p.i++
	for p.i < len(p.src) && p.src[p.i] != '"' {
		if p.src[p.i] == '\\' {
			p.i++
		}
		p.i++
	}
}
