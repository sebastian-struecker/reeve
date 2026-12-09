package done

import (
	"fmt"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/gitx"
	"github.com/sebastian-struecker/reeve/internal/runx"
	"github.com/sebastian-struecker/reeve/internal/secrets"
	"github.com/sebastian-struecker/reeve/internal/textx"
)

// scanFile is a file a branch adds or changes: its size and, when small
// enough to scan, its content. A size below zero is not a regular file.
type scanFile struct {
	path string
	size int64
	data []byte
}

// addedOrChanged are the paths of files that are there after the change.
func addedOrChanged(files []gitx.FileStatus) []string {
	var out []string
	for _, f := range files {
		if f.Status != 'D' {
			out = append(out, f.Path)
		}
	}
	return out
}

// sortScan splits files into text to scan and files noted as not scanned,
// by their content, whatever .gitattributes says.
func sortScan(files []scanFile) (text []scanFile, unscanned []secrets.Unscanned) {
	for _, f := range files {
		var kind string
		switch {
		case f.size < 0:
			kind = "not a regular file"
		case f.size > secrets.MaxSize:
			kind = secrets.TooLarge
		default:
			kind = secrets.Unscannable(f.data)
		}
		if kind != "" {
			unscanned = append(unscanned, secrets.Unscanned{Path: f.path, Kind: kind})
		} else {
			text = append(text, f)
		}
	}
	return text, unscanned
}

func scanPaths(files []scanFile) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.path)
	}
	return out
}

// branchScanFiles reads the added and changed files at HEAD: their sizes
// first, then the content of those small enough, each with one git process.
func (r *run) branchScanFiles() ([]scanFile, error) {
	paths := addedOrChanged(r.files)
	specs := make([]string, len(paths))
	for i, p := range paths {
		specs[i] = "HEAD:" + p
	}
	sizes, err := gitx.ObjectSizes(r.root, specs...)
	if err != nil {
		return nil, err
	}
	var read []string
	files := make([]scanFile, len(paths))
	for i, sz := range sizes {
		files[i] = scanFile{path: paths[i], size: sz.Size}
		if sz.Type != "blob" {
			files[i].size = -1
		} else if sz.Size <= secrets.MaxSize {
			read = append(read, specs[i])
		}
	}
	objs, err := gitx.Objects(r.root, read...)
	if err != nil {
		return nil, err
	}
	return withContent(files, objs), nil
}

// withContent hands objs, read for the small blobs in order, to those files.
func withContent(files []scanFile, objs []gitx.Object) []scanFile {
	k := 0
	for i := range files {
		if files[i].size >= 0 && files[i].size <= secrets.MaxSize && k < len(objs) {
			files[i].data = objs[k].Data
			k++
		}
	}
	return files
}

// secretsScan checks the lines the branch adds in every file it adds or
// changes, before any reviewer sees them.
func (r *run) secretsScan(s *Step) {
	files, err := r.branchScanFiles()
	if err != nil {
		s.Status, s.Note, s.Output = Failed, "can't read the changed files", err.Error()
		return
	}
	text, unscanned := sortScan(files)
	var hits []secrets.Hit
	if len(text) > 0 {
		var diff []byte
		if diff, err = gitx.TextDiff(r.root, r.mainSHA, "HEAD", 0, scanPaths(text)...); err == nil {
			hits, err = secrets.ScanDiff(diff)
		}
		if err != nil {
			s.Status, s.Note = Failed, err.Error()
			return
		}
	}
	r.secretHits = hits
	s.Status, s.Note, s.Output = secretsVerdict(len(text), unscanned, hits)
	if len(hits) > 0 {
		s.Output += "\n" + doneSecretsAdvice
	}
}

const doneSecretsAdvice = "Redact them and commit again. If one is a false positive, stop and ask the human to run reeve done on a terminal, where they can pass it for that run."

// secretsVerdict fails on a hit; files it couldn't scan are noted, and a
// pass leaves the status empty.
func secretsVerdict(nText int, unscanned []secrets.Unscanned, hits []secrets.Hit) (status Status, note, output string) {
	lines := secrets.Findings{Hits: hits, Unscanned: unscanned}.Lines()
	output = strings.Join(lines, "\n")
	if len(hits) > 0 {
		return Failed, fmt.Sprintf("%d possible %s to redact", len(hits), textx.Plural(len(hits), "secret", "secrets")), output
	}
	if nText == 0 && len(unscanned) == 0 {
		return "", "no file added or changed", ""
	}
	note = fmt.Sprintf("%d %s clean", nText, textx.Plural(nText, "file", "files"))
	if n := len(unscanned); n > 0 {
		note += fmt.Sprintf(", %d not scanned", n)
	}
	return "", note, output
}

// secretsStep runs the scan alone, first: a hit stops the run before a
// reviewer's model sees it. On a terminal the human may pass the hits for
// this run; nothing is stored, so the next run asks again.
func (r *run) secretsStep() bool {
	s := r.d.step("secrets scan", r.secretsScan)
	if s.Status == Failed && len(r.secretHits) > 0 && r.o.TTY {
		s = r.passFalsePositives(s)
	}
	r.record(s)
	return s.Status != Failed
}

func (r *run) passFalsePositives(s Step) Step {
	hits := secrets.Findings{Hits: r.secretHits}.Lines()
	fmt.Fprintln(r.o.Stdout, "Possible secrets this branch adds:")
	for _, h := range hits {
		fmt.Fprintf(r.o.Stdout, "  %s\n", printable(h))
	}
	prompt := fmt.Sprintf("Pass %s as false %s for this run? [y/N] ", textx.Plural(len(hits), "it", fmt.Sprintf("these %d", len(hits))), textx.Plural(len(hits), "positive", "positives"))
	s, record := falsePositives(s, runx.Ask(r.stdin(), r.o.Stdout, prompt), hits, r.d.now().Format("2006-01-02 15:04"))
	if record != "" {
		r.approvals = append(r.approvals, record)
	}
	return s
}

// falsePositives is the scan's step after the human's answer, and for a yes
// the report's line for it.
func falsePositives(s Step, answer string, hits []string, when string) (Step, string) {
	if !runx.Yes(answer) {
		return s, ""
	}
	s.Status, s.Note, s.Output = OK, fmt.Sprintf("%d passed by you", len(hits)), strings.Join(hits, "\n")
	return s, fmt.Sprintf("%d possible %s passed as false positives on the terminal at %s: %s",
		len(hits), textx.Plural(len(hits), "secret", "secrets"), when, strings.Join(hits, ", "))
}
