package hook

import "strings"

// envSplitter reads an env -S value by GNU env's rules, not the shell's:
// redirects and substitutions are plain text, \c ends the value, and
// single quotes keep the escapes \\ and \'.
type envSplitter struct {
	words  []string
	word   strings.Builder
	inWord bool
	quote  byte
}

// envSplit splits an env -S value into words; ok is false where env refuses
// the value and runs nothing. ${VAR} stays as written, as $VAR does in the shell.
func envSplit(s string) (words []string, ok bool) {
	var e envSplitter
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case e.quote == '\'':
			i = e.singleQuoted(s, i)
		case c == '\\':
			if i+1 == len(s) {
				return nil, false
			}
			i++
			stop, ok := e.escape(s[i])
			if !ok {
				return nil, false
			}
			if stop {
				return e.end(), true
			}
		case e.quote == 0 && (c == '\'' || c == '"'), e.quote == c:
			e.quote ^= c
			e.inWord = true
		case e.quote == 0 && strings.IndexByte(" \t\n\r\v\f", c) >= 0:
			e.flush()
		case e.quote == 0 && c == '#' && !e.inWord:
			return e.end(), true
		case c == '$' && !strings.HasPrefix(s[i:], "${"):
			return nil, false
		default:
			e.add(c)
		}
	}
	if e.quote != 0 {
		return nil, false
	}
	return e.end(), true
}

// singleQuoted reads s[i] inside single quotes and returns the index read up to.
func (e *envSplitter) singleQuoted(s string, i int) int {
	switch {
	case s[i] == '\'':
		e.quote = 0
	case s[i] == '\\' && i+1 < len(s) && (s[i+1] == '\\' || s[i+1] == '\''):
		e.add(s[i+1])
		return i + 1
	default:
		e.add(s[i])
	}
	return i
}

// escape reads the character after a backslash outside single quotes: stop
// for \c, which ends the value; !ok for one env refuses.
func (e *envSplitter) escape(c byte) (stop, ok bool) {
	switch c {
	case 'c':
		return true, e.quote == 0
	case '_':
		if e.quote == 0 {
			e.flush()
		} else {
			e.add(' ')
		}
	case 'f', 'n', 'r', 't', 'v':
		e.add(map[byte]byte{'f': '\f', 'n': '\n', 'r': '\r', 't': '\t', 'v': '\v'}[c])
	case '"', '\'', '#', '$', '\\':
		e.add(c)
	default:
		return false, false
	}
	return false, true
}

func (e *envSplitter) add(c byte) {
	e.word.WriteByte(c)
	e.inWord = true
}

func (e *envSplitter) flush() {
	if e.inWord {
		e.words = append(e.words, e.word.String())
	}
	e.word.Reset()
	e.inWord = false
}

func (e *envSplitter) end() []string {
	e.flush()
	return e.words
}
