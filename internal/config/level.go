package config

// Guards, lint, tests, review and the approvals for weakening a check or
// deleting a test file main has are on at every level,
// so they have no switch here (`approvals: off` turns those approvals into
// notes).

// BreakerLens reports whether the breaker reviews too, besides the reviewers.
func (l Level) BreakerLens() bool { return l == Strict }

// DeclineApproval reports whether declining a high-severity finding needs
// the human's approval on the terminal.
func (l Level) DeclineApproval() bool { return l == Strict }

// RequiredCommands are needed at every level; a missing one is drift, never a block.
func RequiredCommands() []string { return []string{"test", "lint"} }
