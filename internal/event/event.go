// Package event is one hook call and reeve's answer, independent of the agent
// tool; providers translate their payloads to and from it.
package event

const (
	PreToolUse   = "PreToolUse"
	PostToolUse  = "PostToolUse"
	SessionStart = "SessionStart"
)

type Kind int

const (
	Other Kind = iota
	Read
	Write
	Search // a file or folder
	Shell
)

type Call struct {
	Provider string // the provider ID whose plugin sent it, set by reeve hook
	Event    string // one of the events above
	Session  string
	Cwd      string // the agent's; "" means reeve's own
	Kind     Kind
	Path     string
	Command  string
}

// The zero Result says nothing.
type Result struct {
	Deny    string // PreToolUse: block the call, telling the agent why
	Block   string // PostToolUse: the call ran; tell the agent this beside its result
	Context string
	Message string // shown to the user
}
