package propose

import (
	"bytes"
	"errors"

	"go.yaml.in/yaml/v3"

	"github.com/sebastian-struecker/reeve/internal/config"
)

// renderConfig is data with c's lines in commands:, its comments, other
// keys and format_check kept; it must still parse.
func renderConfig(data []byte, c config.Commands) ([]byte, error) {
	if _, err := config.ParseConfig(config.ConfigPath, data); err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New(config.ConfigPath + " is not a mapping")
	}
	if err := setCommands(doc.Content[0], c); err != nil {
		return nil, err
	}
	out, err := encode(&doc)
	if err != nil {
		return nil, err
	}
	_, err = config.ParseConfig(config.ConfigPath, out)
	return out, err
}

// setCommands sets each line slot inside commands:, so its comments and
// format_check stay; a slot the draft leaves empty goes.
func setCommands(top *yaml.Node, c config.Commands) error {
	m := valueOf(top, "commands")
	if m == nil || m.Kind != yaml.MappingNode {
		return setValue(top, "commands", c)
	}
	m.Style = 0 // a hand-written commands: {} becomes a block
	for _, sl := range config.LineSlots {
		lines := config.Lines(c.Of(sl))
		if len(lines) == 0 {
			deleteKey(m, sl)
			continue
		}
		if err := setValue(m, sl, lines); err != nil {
			return err
		}
	}
	return nil
}

// setValue replaces key's value in mapping m, or adds the key at its end;
// the key keeps its comments.
func setValue(m *yaml.Node, key string, v any) error {
	var val yaml.Node
	if err := val.Encode(v); err != nil {
		return err
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = &val
			return nil
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, &val)
	return nil
}

func valueOf(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func deleteKey(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

func encode(doc *yaml.Node) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return b.Bytes(), enc.Close()
}
