package gitx

import (
	"unicode"
	"unicode/utf8"
)

// Message is a commit message reeve writes, in either style a repo picks.
type Message struct {
	Type     string // feat, fix, chore, …
	Scope    string // optional
	Breaking bool
	Subject  string // imperative, lowercase, no trailing period
	Body     string // optional
}

// Text is the message as Conventional Commits (`type(scope)!: subject`), or
// else as a plain sentence-case subject.
func (m Message) Text(conventional bool) string {
	head := capitalize(m.Subject)
	if conventional {
		head = m.Type
		if m.Scope != "" {
			head += "(" + m.Scope + ")"
		}
		if m.Breaking {
			head += "!"
		}
		head += ": " + m.Subject
	}
	if m.Body != "" {
		return head + "\n\n" + m.Body
	}
	return head
}

func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError { // empty, or not UTF-8: leave it for git to judge
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}
