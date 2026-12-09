package gitx

import "testing"

func TestMessageText(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                string
		m                   Message
		conventional, plain string
	}{
		{"a scope", Message{Type: "chore", Scope: "reeve", Subject: "drop removed stacks go"},
			"chore(reeve): drop removed stacks go", "Drop removed stacks go"},
		{"no scope", Message{Type: "feat", Subject: "add x"}, "feat: add x", "Add x"},
		{"breaking, with a body", Message{Type: "refactor", Scope: "gitx", Breaking: true, Subject: "unexport run", Body: "Why."},
			"refactor(gitx)!: unexport run\n\nWhy.", "Unexport run\n\nWhy."},
		{"a non-ASCII first letter", Message{Type: "fix", Subject: "ätzend"}, "fix: ätzend", "Ätzend"},
		{"an empty subject", Message{Type: "fix", Subject: ""}, "fix: ", ""},
		{"invalid UTF-8 is left for git", Message{Type: "fix", Subject: "\xffab"}, "fix: \xffab", "\xffab"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := c.m.Text(true); got != c.conventional {
				t.Errorf("conventional: %q, want %q", got, c.conventional)
			}
			if got := c.m.Text(false); got != c.plain {
				t.Errorf("plain: %q, want %q", got, c.plain)
			}
		})
	}
}
