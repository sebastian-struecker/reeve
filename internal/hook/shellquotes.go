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
	p.inWord = true
	p.i++
	end := strings.IndexByte(p.src[p.i:], '\'')
	if end < 0 {
		end = len(p.src) - p.i
	}
	p.addQuoted(p.src[p.i : p.i+end])
	p.i = min(p.i+end+1, len(p.src))
}

func (p *parser) backquoted() {
	body := p.until('`')
	p.nested(body)
	p.add("`" + body + "`")
}

func (p *parser) dollar() {
	rest := p.src[p.i:]
	switch {
	case strings.HasPrefix(rest, "$'"):
		p.ansiC()
	case strings.HasPrefix(rest, "$(("): // arithmetic, not a command
		p.i += 2
		p.add("$(" + p.balanced(')') + ")")
	case strings.HasPrefix(rest, "$("):
		p.add("$(" + p.sub(p.i+2) + ")")
	case strings.HasPrefix(rest, "${"):
		p.i += 2
		p.add("${" + p.balanced('}') + "}")
	default:
		p.add("$")
		p.i++
	}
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
	p.inWord = true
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
			if strings.HasPrefix(p.src[p.i:], "$'") { // not special inside "…"
				p.addQuoted("$")
				p.i++
				continue
			}
			p.dollar()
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

// balanced skips quoted text and nested pairs, and the closer.
func (p *parser) balanced(closer byte) string {
	opener := byte('(')
	if closer == '}' {
		opener = '{'
	}
	start, depth := p.i, 1
	for p.i < len(p.src) {
		switch c := p.src[p.i]; {
		case c == '\\':
			p.i += 2
			continue
		case c == '\'':
			p.skipSingleQuoted()
			continue
		case c == '"':
			p.skipDoubleQuoted()
		case c == opener:
			depth++
		case c == closer:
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
