package flow

import (
	"fmt"
	"os"
	"path/filepath"
)

// pathClash warns when the first reeve on PATH is not this reeve: the terminal and
// the plugin's hooks run that one.
func pathClash(exe string, lookPath func(string) (string, error)) string {
	if exe == "" {
		return ""
	}
	found, err := lookPath("reeve")
	if err != nil {
		return ""
	}
	return pathClashMsg(exe, found, sameFile(exe, found))
}

func pathClashMsg(exe, found string, same bool) string {
	if same {
		return ""
	}
	return fmt.Sprintf("warning: another reeve comes first on your PATH: %s (PATH entry %s).\n"+
		"  Your terminal and the reeve plugin's hooks run that one, not this reeve (%s).\n"+
		"  Put this reeve's folder before it on PATH; reeve leaves the other tool alone.\n", found, filepath.Dir(found), exe)
}

func sameFile(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return false
	}
	if ra == rb {
		return true
	}
	fa, errA := os.Stat(ra)
	fb, errB := os.Stat(rb)
	return errA == nil && errB == nil && os.SameFile(fa, fb)
}
