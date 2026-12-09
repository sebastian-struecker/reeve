package slots

import (
	"slices"

	"github.com/sebastian-struecker/reeve/internal/config"
	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/stacks"
)

type PlanInput struct {
	Settings *config.Settings // main's
	// Branch is the branch's config, nil for none: the lines it adds run too.
	// Adding a line can't loosen main's checks, so it needn't wait for the merge.
	Branch *config.Config
	// Gone says a folder of main's lines is deleted on the branch; nil for none.
	Gone func(dir string) bool
	// With ChangedUnknown (the diff failed) a dependency file counts as changed.
	Changed        []string
	ChangedUnknown bool
}

// Plan lists slot's steps before any runs. An audit's failure blocks only
// when the branch changed a dependency file, or at strict: advisories
// change outside the repo, so they shouldn't stop an unrelated branch.
func Plan(in PlanInput, slot string) []Step {
	steps := Steps(in.Settings, slot)
	if in.Branch != nil {
		if added, waits := in.Settings.Commands.AddedIn(in.Branch.Commands, slot, in.Gone); !waits {
			for _, line := range added {
				steps = append(steps, Step{Slot: slot, Line: line, Added: true})
			}
		}
	}
	if slot != "audit" {
		return steps
	}
	blocks := in.Settings.Level == config.Strict || in.ChangedUnknown || depsChanged(in.Changed)
	for i := range steps {
		steps[i].NotBlocking = !blocks
	}
	return steps
}

func depsChanged(changed []string) bool {
	return slices.ContainsFunc(changed, stacks.IsDependencyFile)
}

// ChangedPaths includes both sides of a rename.
func ChangedPaths(files []gitx.FileStatus) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = f.Path
	}
	return out
}

const NotBlockingWhy = "the branch didn't change a dependency file"
