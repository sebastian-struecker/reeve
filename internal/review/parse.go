package review

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// rawFinding's line may be a string.
type rawFinding struct {
	Severity string `json:"severity"`
	Kind     string `json:"kind"`
	File     string `json:"file"`
	Line     any    `json:"line"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Again    string `json:"again"`
}

// UnreadableKind marks a finding carrying output with no findings array.
const UnreadableKind = "unreadable-review"

const maxRaw = 4000

// Parse ignores a code fence or prose around the findings array. Output with
// no array becomes one finding carrying the raw text, so nothing is lost.
func Parse(reviewer, out string) []Finding {
	raws, ok := findArray(out)
	if !ok {
		return []Finding{unreadable(reviewer, out)}
	}
	fs := make([]Finding, 0, len(raws))
	seen := map[string]int{}
	for _, r := range raws {
		f := fromRaw(reviewer, r)
		// Two findings with one title in one file stay two: -2, -3, ….
		if seen[f.ID]++; seen[f.ID] > 1 {
			f.ID = fmt.Sprintf("%s-%d", f.ID, seen[f.ID])
		}
		fs = append(fs, f)
	}
	return fs
}

func unreadable(reviewer, out string) Finding {
	raw := strings.TrimSpace(out)
	if len(raw) > maxRaw {
		raw = raw[:maxRaw] + "…"
	}
	if raw == "" {
		raw = "(no output)"
	}
	title := "the review output isn't a JSON array of findings"
	return Finding{
		ID: NewID(reviewer, "", title), Reviewer: reviewer, Severity: "medium",
		Kind: UnreadableKind, Title: title, Detail: raw,
	}
}

func fromRaw(reviewer string, r rawFinding) Finding {
	f := Finding{
		Reviewer: reviewer,
		Severity: strings.ToLower(strings.TrimSpace(r.Severity)),
		Kind:     slug(r.Kind),
		File:     strings.TrimSpace(r.File),
		Line:     lineOf(r.Line),
		Title:    strings.TrimSpace(r.Title),
		Detail:   strings.TrimSpace(r.Detail),
		Again:    strings.TrimSpace(r.Again),
	}
	if f.Severity == "" {
		f.Severity = "medium"
	}
	if f.Title == "" {
		f.Title = firstLine(f.Detail)
	}
	f.ID = NewID(reviewer, f.File, f.Title)
	return f
}

// findArray tries the whole output, a code fence's inside, then the first [ to the last ].
func findArray(out string) ([]rawFinding, bool) {
	s := strings.TrimSpace(out)
	candidates := []string{s}
	if i := strings.Index(s, "```"); i >= 0 {
		inner := s[i+3:]
		if nl := strings.IndexByte(inner, '\n'); nl >= 0 {
			inner = inner[nl+1:]
		}
		if j := strings.Index(inner, "```"); j >= 0 {
			candidates = append(candidates, strings.TrimSpace(inner[:j]))
		}
	}
	if i, j := strings.IndexByte(s, '['), strings.LastIndexByte(s, ']'); i >= 0 && j > i {
		candidates = append(candidates, s[i:j+1])
	}
	for _, c := range candidates {
		var raws []rawFinding
		if json.Unmarshal([]byte(c), &raws) == nil {
			return raws, true
		}
	}
	return nil, false
}

// maxKind caps a kind's length: a kind is printed in every finding's line,
// so a reviewer can't fill it with an essay.
const maxKind = 40

// slug cuts at a dash where there is one; empty becomes "unspecified".
func slug(kind string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(strings.TrimSpace(kind)) {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
	}
	s := b.String()
	if len(s) > maxKind {
		s = s[:maxKind+1]
		if i := strings.LastIndexByte(s, '-'); i > 0 {
			s = s[:i]
		} else {
			s = s[:maxKind]
		}
	}
	s = strings.TrimSuffix(s, "-")
	if s == "" {
		return "unspecified"
	}
	return s
}

func lineOf(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		return n
	}
	return 0
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

func (f Finding) String() string {
	at := place(f)
	if at != "" {
		at += " "
	}
	return fmt.Sprintf("%s %s %s %s%s (%s)", f.ID, f.Severity, f.Kind, at, f.Title, f.Reviewer)
}
