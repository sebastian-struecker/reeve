package gitx

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Object is one answer of Objects; Type is "" when the object is missing.
type Object struct {
	Type string
	Data []byte
}

// ListFiles lists every file at ref, with one git process.
func ListFiles(dir, ref string) ([]string, error) {
	out, err := run(dir, "ls-tree", "-r", "-z", "--name-only", "--full-tree", ref, "--")
	if err != nil {
		return nil, err
	}
	return splitNUL(out), nil
}

// Objects looks up every spec with one `git cat-file --batch`, so the hook
// pays for one process. A spec with a newline is missing without asking git.
func Objects(dir string, specs ...string) ([]Object, error) {
	ask, in := batchInput(specs)
	if len(ask) == 0 {
		return make([]Object, len(specs)), nil
	}
	out, err := runInput(dir, bytes.NewReader(in), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	return parseBatch(out, ask, len(specs))
}

// MainFiles are files as the default branch has them, in one git call; a
// file main hasn't is an Object with no Type.
func MainFiles(dir string, files []string) ([]Object, error) {
	specs := make([]string, len(files))
	for i, f := range files {
		specs[i] = BranchRef(DefaultBranch) + ":" + f
	}
	return Objects(dir, specs...)
}

// batchInput is the specs git is asked about, one per line, and their
// indexes in specs.
func batchInput(specs []string) (ask []int, in []byte) {
	for i, s := range specs {
		if strings.ContainsAny(s, "\n\r") {
			continue
		}
		ask = append(ask, i)
		in = append(append(in, s...), '\n')
	}
	return ask, in
}

// parseBatch reads one answer for each index in ask into a list of n.
func parseBatch(out []byte, ask []int, n int) ([]Object, error) {
	objs := make([]Object, n)
	r := bufio.NewReader(bytes.NewReader(out))
	for _, i := range ask {
		obj, err := readBatchEntry(r)
		if err != nil {
			return nil, err
		}
		objs[i] = obj
	}
	return objs, nil
}

// readBatchEntry reads "<oid> <type> <size>\n<content>\n", or a
// "<spec> missing" or "<spec> ambiguous" line, whose spec may hold spaces.
func readBatchEntry(r *bufio.Reader) (Object, error) {
	header, err := r.ReadString('\n')
	if err != nil {
		return Object{}, fmt.Errorf("git cat-file --batch: short output: %w", err)
	}
	f := strings.Fields(header)
	if len(f) < 3 || f[len(f)-1] == "missing" || f[len(f)-1] == "ambiguous" {
		return Object{}, nil
	}
	size, err := strconv.Atoi(f[2])
	if err != nil {
		return Object{}, fmt.Errorf("git cat-file --batch: bad header %q", header)
	}
	data := make([]byte, size+1) // content plus a newline
	if _, err := io.ReadFull(r, data); err != nil {
		return Object{}, fmt.Errorf("git cat-file --batch: short object: %w", err)
	}
	return Object{Type: f[1], Data: data[:size]}, nil
}

// ObjectSize is one answer of ObjectSizes; Type is "" when the object is missing.
type ObjectSize struct {
	Type string
	Size int64
}

// ObjectSizes looks up every spec's type and size with one
// `git cat-file --batch-check`, reading no content.
func ObjectSizes(dir string, specs ...string) ([]ObjectSize, error) {
	ask, in := batchInput(specs)
	out := make([]ObjectSize, len(specs))
	if len(ask) == 0 {
		return out, nil
	}
	got, err := runInput(dir, bytes.NewReader(in), "cat-file", "--batch-check")
	if err != nil {
		return nil, err
	}
	return out, parseBatchCheck(got, ask, out)
}

// parseBatchCheck reads "<oid> <type> <size>" lines, or a missing or
// ambiguous one, into out at the indexes in ask.
func parseBatchCheck(got []byte, ask []int, out []ObjectSize) error {
	lines := strings.Split(strings.TrimSuffix(string(got), "\n"), "\n")
	if len(lines) != len(ask) {
		return fmt.Errorf("git cat-file --batch-check: %d answers for %d objects", len(lines), len(ask))
	}
	for k, i := range ask {
		f := strings.Fields(lines[k])
		if len(f) < 3 || f[len(f)-1] == "missing" || f[len(f)-1] == "ambiguous" {
			continue
		}
		size, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil {
			return fmt.Errorf("git cat-file --batch-check: bad line %q", lines[k])
		}
		out[i] = ObjectSize{Type: f[1], Size: size}
	}
	return nil
}
