package done

// Skips are the human-only skip flags: the PreToolUse hook blocks them in agent
// sessions, and the report logs every use. --skip-checks skips lint
// and audit and the secrets scan; --skip-tests reeve test;
// --skip-review the reviewers; --force pushes with unanswered findings. An
// approval is never skipped.
type Skips struct {
	Review, Checks, Tests, Force bool
}

// flags names the skip flags given, in a fixed order.
func (s Skips) flags() []string {
	var out []string
	for _, f := range []struct {
		on   bool
		name string
	}{{s.Review, "--skip-review"}, {s.Checks, "--skip-checks"}, {s.Tests, "--skip-tests"}, {s.Force, "--force"}} {
		if f.on {
			out = append(out, f.name)
		}
	}
	return out
}

func (s Skips) lines() []string {
	var out []string
	for _, f := range s.flags() {
		out = append(out, f+" (human-only)")
	}
	return out
}

func skipped(name, flag string) Step {
	return Step{Name: name, Status: Skipped, Note: "skipped by " + flag}
}
