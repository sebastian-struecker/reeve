package state

import (
	"bytes"
	"fmt"
	"os"
)

// AppendLine drops the file's older half (whole lines) once it is past limit,
// rewriting the rest with mode 0600. Errors are dropped.
//
// Concurrent writers rely on O_APPEND: on a local file system each line,
// written in one call, lands whole. Lines another process appends between
// the read and the rewrite are lost.
func AppendLine(path, line string, limit int) {
	if st, err := os.Stat(path); err == nil && st.Size()+int64(len(line))+1 > int64(limit) {
		if b, err := os.ReadFile(path); err == nil {
			writeFileAtomic(path, b[halfCut(b, limit):], 0o600)
		}
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, line)
}

// halfCut is where b's newest limit/2 bytes start, moved on to the next
// line; 0 when b fits in them.
func halfCut(b []byte, limit int) int {
	cut := len(b) - min(len(b), limit/2)
	if i := bytes.IndexByte(b[cut:], '\n'); i >= 0 && cut > 0 {
		cut += i + 1
	}
	return cut
}
