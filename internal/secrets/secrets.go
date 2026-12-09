// Package secrets finds tokens and private keys in text and in the added
// lines of a diff, by their documented shapes.
package secrets

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type Hit struct {
	File    string
	Line    int
	Pattern string
	// Sum is the line's SHA-256, so an approval of a false positive holds
	// for that line wherever it moves, and for no other.
	Sum string
}

func lineSum(line string) string {
	h := sha256.Sum256([]byte(line))
	return hex.EncodeToString(h[:])
}

func (h Hit) String() string { return fmt.Sprintf("%s:%d: %s", h.File, h.Line, h.Pattern) }

type secretPattern struct {
	name string
	re   *regexp.Regexp
}

// Tokens by their documented prefixes only: a short list with few false
// alarms, since a hit fails the commit and reeve done.
var secretPatterns = []secretPattern{
	{name: "private-key", re: regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----`)},
	{name: "aws-access-key", re: regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{name: "github-token", re: regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{22,})`)},
	{name: "slack-token", re: regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`)},
	{name: "anthropic-key", re: regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{20,}`)},
	{name: "openai-key", re: regexp.MustCompile(`\bsk-(?:proj-|svcacct-|admin-)?[A-Za-z0-9]{20,}`)},
	{name: "jwt", re: regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)},
}

func ScanLine(line string) []string {
	var out []string
	for _, p := range secretPatterns {
		if p.re.MatchString(line) {
			out = append(out, p.name)
		}
	}
	return out
}

// MaxSize is the largest file scanned; a larger one is noted, not read.
const MaxSize = 8 << 20

// TooLarge is the Kind of a file over MaxSize.
const TooLarge = "over 8 MiB"

// Unscanned is a file the patterns don't read; it is noted, not failed.
type Unscanned struct {
	Path, Kind string // Kind: "binary file", "Git LFS file", "not a regular file", TooLarge
}

func (u Unscanned) String() string { return u.Path + ": " + u.Kind + ", not scanned" }

const lfsPointer = "version https://git-lfs.github.com/spec/v1"

// Unscannable returns "" for text. A NUL in the first 8000 bytes means
// binary (git's own rule); an LFS pointer stands for content reeve can't see.
func Unscannable(content []byte) string {
	switch {
	case len(content) > MaxSize:
		return TooLarge
	case bytes.IndexByte(content[:min(len(content), 8000)], 0) >= 0:
		return "binary file"
	case bytes.HasPrefix(content, []byte(lfsPointer)):
		return "Git LFS file"
	}
	return ""
}

type Findings struct {
	Hits      []Hit
	Unscanned []Unscanned
}

func (f Findings) Lines() []string {
	var out []string
	for _, h := range f.Hits {
		out = append(out, h.String())
	}
	for _, u := range f.Unscanned {
		out = append(out, u.String())
	}
	return out
}

// lines holds a line up to twice MaxSize, so a scanned file never overflows it.
func lines(data []byte) *bufio.Scanner {
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 2*MaxSize)
	return sc
}

func ScanText(file string, data []byte) ([]Hit, error) {
	var hits []Hit
	sc := lines(data)
	for line := 1; sc.Scan(); line++ {
		for _, p := range ScanLine(sc.Text()) {
			hits = append(hits, Hit{File: file, Line: line, Pattern: p, Sum: lineSum(sc.Text())})
		}
	}
	return hits, sc.Err()
}

var hunkHeader = regexp.MustCompile(`^@@ -[0-9,]+ \+([0-9]+)`)

// ScanDiff scans the added lines of a unified diff made with -U0. A file's
// header runs from its "diff --git" line to its first hunk, so an added line
// that starts with "++ " is never taken for one.
func ScanDiff(diff []byte) ([]Hit, error) {
	var hits []Hit
	file, line, inHeader := "", 0, false
	sc := lines(diff)
	for sc.Scan() {
		t := sc.Text()
		switch {
		case strings.HasPrefix(t, "diff --git "):
			inHeader = true
		case inHeader && strings.HasPrefix(t, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(t, "+++ "), "b/")
		case strings.HasPrefix(t, "@@"):
			inHeader = false
			if m := hunkHeader.FindStringSubmatch(t); m != nil {
				line, _ = strconv.Atoi(m[1])
			}
		case strings.HasPrefix(t, "+"):
			for _, p := range ScanLine(t[1:]) {
				hits = append(hits, Hit{File: file, Line: line, Pattern: p, Sum: lineSum(t[1:])})
			}
			line++
		}
	}
	return hits, sc.Err()
}
