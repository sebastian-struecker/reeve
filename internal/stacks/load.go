package stacks

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/sebastian-struecker/reeve/internal/config"
	"go.yaml.in/yaml/v3"
)

const FileName = "stack.yaml"

// Stack is read from stacks/<id>/stack.yaml; stacks/README.md describes each
// key.
type Stack struct {
	ID      string `yaml:"-"`
	Name    string `yaml:"name"`
	Order   int    `yaml:"order"`
	Files   list   `yaml:"files"`
	Rebuilt list   `yaml:"rebuilt"`
	Tests   list   `yaml:"tests"`
	Detect  list   `yaml:"detect"`
}

// A plain string is a list of one.
type list []string

func (l *list) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*l = list{n.Value}
		return nil
	}
	var s []string
	err := n.Decode(&s)
	*l = s
	return err
}

func Load(fsys fs.FS) ([]Stack, error) {
	matches, err := fs.Glob(fsys, "*/"+FileName)
	if err != nil {
		return nil, err
	}
	var out []Stack
	var errs []error
	for _, m := range matches {
		id := path.Dir(m)
		data, err := fs.ReadFile(fsys, m)
		var s Stack
		if err == nil {
			s, err = parse(id, data)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("stack %s: %w", id, err))
			continue
		}
		if i := slices.IndexFunc(out, func(o Stack) bool { return o.Order == s.Order }); i >= 0 {
			errs = append(errs, fmt.Errorf("stack %s: order %d is also stack %s's", s.ID, s.Order, out[i].ID))
			continue
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Stack) int { return a.Order - b.Order })
	return out, errors.Join(errs...)
}

var stackID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func parse(id string, data []byte) (Stack, error) {
	var s Stack
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&s); err != nil {
		if errors.Is(err, io.EOF) {
			return s, errors.New("empty file")
		}
		return s, err
	}
	s.ID = id
	return s, s.validate()
}

func (s *Stack) validate() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	if !stackID.MatchString(s.ID) {
		bad("folder name %q: use lowercase letters, digits and -", s.ID)
	}
	if s.Name == "" {
		bad("name is missing")
	}
	if s.Order <= 0 {
		bad("order must be a positive number")
	}
	if len(s.Detect) == 0 && len(s.Tests) > 0 {
		bad("detect is missing: tests needs it")
	}
	for _, p := range s.Tests {
		if err := config.ValidateTestPattern(p); err != nil {
			bad("tests: %v", err)
		}
	}
	for _, f := range s.Rebuilt {
		if f == "" || f == "." || f == ".." || strings.ContainsAny(f, `/\*?[`) {
			bad("rebuilt: %q is not a folder name", f)
		}
	}
	return errors.Join(errs...)
}
