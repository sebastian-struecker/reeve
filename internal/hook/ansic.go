package hook

import (
	"strings"
	"unicode/utf8"
)

var ansiCChars = map[byte]string{
	'a': "\a", 'b': "\b", 'e': "\x1b", 'E': "\x1b", 'f': "\f", 'n': "\n", 'r': "\r",
	't': "\t", 'v': "\v", '\\': "\\", '\'': "'", '"': "\"", '?': "?",
}

// ansiCEscape decodes the escape whose letter is s[i], inside $'…', as bash
// does: `$'\x70ush'` is push. It returns the text and the index after it; an
// escape bash doesn't know keeps its backslash.
func ansiCEscape(s string, i int) (string, int) {
	c := s[i]
	if t, ok := ansiCChars[c]; ok {
		return t, i + 1
	}
	switch {
	case c >= '0' && c <= '7':
		v, end := ansiCNumber(s, i, 3, 8)
		return string([]byte{byte(v)}), end
	case c == 'x' || c == 'u' || c == 'U':
		digits := map[byte]int{'x': 2, 'u': 4, 'U': 8}[c]
		v, end := ansiCNumber(s, i+1, digits, 16)
		if end == i+1 {
			break
		}
		if c == 'x' {
			return string([]byte{byte(v)}), end
		}
		return string(utf8.AppendRune(nil, rune(v))), end
	case c == 'c' && i+1 < len(s):
		end := i + 2
		if s[i+1] == '\\' && end < len(s) && s[end] == '\\' {
			end++ // \c\\ is control-backslash
		}
		return string([]byte{s[i+1] & 0x1f}), end
	}
	return "\\" + string(s[i:i+1]), i + 1
}

// ansiCNumber reads up to n digits in base from s[i:].
func ansiCNumber(s string, i, n, base int) (uint64, int) {
	var v uint64
	end := i
	for ; end < len(s) && end-i < n; end++ {
		c := s[end]
		if c >= 'A' && c <= 'F' {
			c += 'a' - 'A'
		}
		d := strings.IndexByte("0123456789abcdef", c)
		if d < 0 || d >= base {
			break
		}
		v = v*uint64(base) + uint64(d)
	}
	return v, end
}
