package stacks

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"reflect"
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
	ID         string             `yaml:"-"`
	Name       string             `yaml:"name"`
	Order      int                `yaml:"order"`
	Files      list               `yaml:"files"`
	Rebuilt    list               `yaml:"rebuilt"`
	Tests      list               `yaml:"tests"`
	Detect     list               `yaml:"detect"`
	Reads      string             `yaml:"reads"`
	Vars       map[string]Options `yaml:"vars"`
	Test       Options            `yaml:"test"`
	Lint       Options            `yaml:"lint"`
	Audit      Options            `yaml:"audit"`
	Analyze    Options            `yaml:"analyze"`
	Setup      Options            `yaml:"setup"`
	Workspace  Options            `yaml:"workspace"`
	Standalone bool               `yaml:"standalone"`
}

// Option gives a cmd or a value; all its conditions must hold.
type Option struct {
	Cmd   string  `yaml:"cmd"`
	Value *string `yaml:"value"`

	File     list   `yaml:"file"`
	Dir      list   `yaml:"dir"`
	AnyFile  list   `yaml:"any_file"`
	Target   list   `yaml:"target"`
	Contains string `yaml:"contains"`
	Matches  string `yaml:"matches"`
	Script   string `yaml:"script"`

	re *regexp.Regexp
}

// In a slot, a plain string is one option with only a cmd.
type Options []Option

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

// Node.Decode doesn't reject unknown keys, so UnmarshalYAML checks them.
var optionKeys = func() []string {
	var keys []string
	t := reflect.TypeFor[Option]()
	for i := range t.NumField() {
		if k, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ","); k != "" && k != "-" {
			keys = append(keys, k)
		}
	}
	return keys
}()

func (o *Options) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*o = Options{{Cmd: n.Value}}
		return nil
	}
	if n.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: want a list of options", n.Line)
	}
	for _, item := range n.Content {
		if item.Kind != yaml.MappingNode {
			return fmt.Errorf("line %d: an option is a map", item.Line)
		}
		for i := 0; i < len(item.Content); i += 2 {
			if k := item.Content[i]; !slices.Contains(optionKeys, k.Value) {
				return fmt.Errorf("line %d: unknown key %q", k.Line, k.Value)
			}
		}
		var opt Option
		if err := item.Decode(&opt); err != nil {
			return err
		}
		if opt.Matches != "" {
			var err error
			if opt.re, err = regexp.Compile(opt.Matches); err != nil {
				return fmt.Errorf("line %d: matches: %w", item.Line, err)
			}
		}
		*o = append(*o, opt)
	}
	return nil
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

var (
	stackID     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	varName     = regexp.MustCompile(`^[a-z][a-z_]*$`)
	placeholder = regexp.MustCompile(`\{([^{}]*)\}`)
)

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

type slot struct {
	name string
	opts Options
}

func (s *Stack) slots() []slot {
	return []slot{{"test", s.Test}, {"lint", s.Lint}, {"audit", s.Audit}, {Analyze, s.Analyze}}
}

func (s *Stack) validate() error {
	errs := s.validateHead()
	vars, varErrs := s.validateVarNames()
	errs = append(errs, varErrs...)
	errs = append(errs, s.validateOptions(vars)...)
	return errors.Join(errs...)
}

// validateHead checks the stack's own keys.
func (s *Stack) validateHead() []error {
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
	switch s.Reads {
	case "", "package-json", "makefile", "gradle-project":
	default:
		bad("reads: %q is not package-json, makefile or gradle-project", s.Reads)
	}
	hasOptions := len(s.Vars) > 0 || len(s.Setup)+len(s.Workspace) > 0 ||
		slices.ContainsFunc(s.slots(), func(sl slot) bool { return len(sl.opts) > 0 })
	if len(s.Detect) == 0 && (s.Reads != "" || s.Standalone || hasOptions) {
		bad("detect is missing: without it a stack has only files")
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
	return errs
}

// validateVarNames also returns the names, for the placeholders.
func (s *Stack) validateVarNames() ([]string, []error) {
	var vars []string
	var errs []error
	for name := range s.Vars {
		if !varName.MatchString(name) {
			errs = append(errs, fmt.Errorf("vars: %q is not a var name of its own (lowercase, _)", name))
		}
		vars = append(vars, name)
	}
	return vars, errs
}

func (s *Stack) validateOptions(vars []string) []error {
	var errs []error
	for name, opts := range s.Vars {
		for i, o := range opts {
			errs = append(errs, s.validateOption(fmt.Sprintf("vars.%s[%d]", name, i), o, []string{"value"})...)
		}
	}
	for _, sl := range append(s.slots(), slot{config.SetupSlot, s.Setup}) {
		for i, o := range sl.opts {
			errs = append(errs, s.validateOption(fmt.Sprintf("%s[%d]", sl.name, i), o, []string{"cmd"}, vars...)...)
		}
	}
	for i, o := range s.Workspace {
		errs = append(errs, s.validateOption(fmt.Sprintf("workspace[%d]", i), o, nil)...)
		if !o.hasCondition() {
			errs = append(errs, fmt.Errorf("workspace[%d]: no condition: it would hold in every repo", i))
		}
	}
	return errs
}

func (s *Stack) validateOption(where string, o Option, gives []string, names ...string) []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", where, fmt.Sprintf(format, a...)))
	}
	given := map[string]bool{"cmd": o.Cmd != "", "value": o.Value != nil}
	n := 0
	for k, ok := range given {
		switch {
		case ok && !slices.Contains(gives, k):
			bad("%s doesn't belong here; a plain string is a slot's command, elsewhere write a list of options", k)
		case ok:
			n++
		}
	}
	if len(gives) > 0 && n != 1 {
		bad("needs %s", strings.Join(gives, " or "))
	}
	if o.Script != "" && s.Reads != "package-json" {
		bad("script needs reads: package-json")
	}
	if len(o.Target) > 0 && s.Reads != "makefile" {
		bad("target needs reads: makefile")
	}
	for _, p := range o.placeholders() {
		if !slices.Contains(names, p) {
			bad("unknown placeholder {%s}", p)
		}
	}
	return errs
}

func (o Option) hasCondition() bool {
	return len(o.File)+len(o.Dir)+len(o.AnyFile)+len(o.Target) > 0 || o.Contains != "" || o.Matches != "" || o.Script != ""
}

// placeholders are the names in {…} in what the option gives.
func (o Option) placeholders() []string {
	text := o.Cmd
	if o.Value != nil {
		text += *o.Value
	}
	var out []string
	for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}
