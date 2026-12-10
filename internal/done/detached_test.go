package done

import (
	"io"
	"testing"

	"github.com/sebastian-struecker/reeve/internal/testenv"
)

// Boundary: git, for a detached HEAD.
func TestDetachedHead(t *testing.T) {
	testenv.Integration(t)
	t.Parallel()
	dir := testenv.Repo(t, nil)
	testenv.Git(t, dir, "checkout", "-q", "--detach")
	for _, tc := range []struct {
		name string
		run  func() error
		want string
	}{
		{"approve", func() error { _, err := approveTarget(ApproveOptions{Dir: dir}); return err },
			"HEAD is detached; name the session branch: reeve approve <branch>"},
		{"answer", func() error { _, err := Answer(AnswerOptions{Dir: dir}); return err },
			"HEAD is detached; reeve answer runs on a session branch"},
		{"report", func() error { return PrintReport(dir, "", io.Discard) },
			"HEAD is detached; name the branch: reeve report <branch>"},
		{"done", func() error { return refuse(gatherSession(dir)) },
			"HEAD is detached; reeve done runs on a session branch"},
	} {
		if err := tc.run(); err == nil || err.Error() != tc.want {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}
