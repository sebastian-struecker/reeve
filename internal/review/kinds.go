package review

import "strings"

// Kind is a finding kind the brief offers the reviewers.
type Kind struct{ Slug, Means string }

// OtherKind is a finding that fits none of Kinds.
const OtherKind = "other"

// AgainstDecision is a finding only a fix or the human clears.
const AgainstDecision = "against-decision"

// Kinds is the closed list a reviewer picks from, so the same problem gets
// the same kind on every branch and the kinds can be counted.
var Kinds = []Kind{
	{"bug", "the code does the wrong thing"},
	{"race-condition", "an ordering or concurrency problem, such as one job running twice"},
	{"error-handling", "an error ignored, swallowed or treated as the wrong kind"},
	{"security", "a secret, injection, data exposure or weakened safeguard"},
	{"performance", "needless work, a slow query or a missing index"},
	{"resource-leak", "something opened, held or grown without a limit"},
	{"untested-behaviour", "new or changed behaviour no test would catch"},
	{"weak-test", "a test that would still pass with the bug, or a weakened or removed assertion"},
	{"missing-regression-test", "a fix without a test that fails before it"},
	{"flaky-test", "a test that depends on timing, order or the machine"},
	{"timing-hack", "a sleep, timeout, retry or animation-frame trick that hides an ordering problem"},
	{"workaround", "a workaround justified only by a comment, or a new copy of a deprecated pattern"},
	{"unclear-code", "code that is hard to follow"},
	{"comment-noise", "a comment that restates the code, narrates the change or speaks to the reviewer"},
	{"stale-doc", "a doc or comment that no longer matches the code"},
	{"convention", "goes against the repo's own conventions"},
	{"out-of-scope-change", "more than the task asks for"},
	{"spec-drift", "the change and the task, plan or spec disagree"},
	{AgainstDecision, "goes against an entry in the repo's decisions files, where the brief names them"},
	{"behaviour-change", "a chore that changes behaviour"},
	{"symptom-fix", "a fix for the symptom, not the cause"},
	{"new-dependency", "a dependency the change doesn't need, or one the repo already has"},
	{OtherKind, "none of the above"},
}

// kindAliases maps common variants reviewers give to the listed kind.
var kindAliases = map[string]string{
	"double-execution": "race-condition", "duplicate-execution": "race-condition", "shutdown-race": "race-condition",
	"missing-error-check": "error-handling", "swallowed-error": "error-handling",
	"pii-leak": "security", "security-regression": "security",
	"missing-index":  "performance",
	"missing-test":   "untested-behaviour",
	"weak-assertion": "weak-test", "weakened-test": "weak-test",
	"comment-justified-workaround": "workaround", "legacy-pattern": "workaround",
	"stale-docs": "stale-doc", "stale-comment": "stale-doc", "misleading-docs": "stale-doc",
	"plan-inconsistency": "spec-drift", "spec-inconsistency": "spec-drift", "contradictory-spec": "spec-drift",
	"convention-violation": "convention",
}

// kindOf gives the listed kind for a reviewer's slug: itself, its alias,
// or OtherKind.
func kindOf(s string) string {
	if to, ok := kindAliases[s]; ok {
		return to
	}
	for _, k := range Kinds {
		if k.Slug == s {
			return s
		}
	}
	return OtherKind
}

func kindList() string {
	var b strings.Builder
	for _, k := range Kinds {
		b.WriteString("- " + k.Slug + ": " + k.Means + "\n")
	}
	return b.String()
}
