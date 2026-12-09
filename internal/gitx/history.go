package gitx

import (
	"strconv"
)

// Diff is the patch from one commit to another.
func Diff(dir, from, to string) ([]byte, error) {
	return run(dir, "diff", from, to)
}

// TextDiff shows the bytes as they are: .gitattributes can't mark a file
// binary, and no textconv, external diff, colour or prefix setting applies.
// Paths are literal; context is diff's -U, or -1 for git's default.
func TextDiff(dir, from, to string, context int, paths ...string) ([]byte, error) {
	return run(dir, textDiffArgs([]string{from, to}, context, paths)...)
}

// WorktreeTextDiff is TextDiff from base to the working tree; an untracked
// file isn't in it.
func WorktreeTextDiff(dir, base string, context int, paths ...string) ([]byte, error) {
	return run(dir, textDiffArgs([]string{base}, context, paths)...)
}

// IndexTextDiff is TextDiff from base to the index: what a commit would hold.
func IndexTextDiff(dir, base string, context int, paths ...string) ([]byte, error) {
	return run(dir, textDiffArgs([]string{"--cached", base}, context, paths)...)
}

func textDiffArgs(revs []string, context int, paths []string) []string {
	args := []string{"--literal-pathspecs", "diff", "--text", "--no-textconv", "--no-ext-diff", "--no-color",
		"--no-renames", "--src-prefix=a/", "--dst-prefix=b/"}
	if context >= 0 {
		args = append(args, "-U"+strconv.Itoa(context))
	}
	return append(append(append(args, revs...), "--"), paths...)
}

// Messages are the full messages of the commits in from..to, newest first.
func Messages(dir, from, to string) (string, error) {
	out, err := run(dir, "log", "--format=%B", from+".."+to)
	return string(out), err
}
