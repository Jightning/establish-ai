package choice

import (
	"fmt"

	"github.com/jightning/establish-ai/internal/yamlstrict"

	"gopkg.in/yaml.v3"
)

// SchemaVersion is the only choices.yaml version this binary understands.
const SchemaVersion = 1

type choicesFile struct {
	Version int         `yaml:"version"`
	Choices []rawChoice `yaml:"choices"`
}

type rawChoice struct {
	ID      string     `yaml:"id"`
	Label   string     `yaml:"label"`
	Help    string     `yaml:"help"`
	Type    string     `yaml:"type"`
	Values  []rawValue `yaml:"values"`
	Default any        `yaml:"default"`
	Group   string     `yaml:"group"`
	Detect  *rawDetect `yaml:"detect"`
}

type rawDetect struct {
	AnyFileExists []string `yaml:"any_file_exists"`
}

// rawValue accepts either a bare string or a mapping, so a value needs a
// manifest entry only when it has something to explain.
type rawValue struct {
	ID    string `yaml:"id"`
	Label string `yaml:"label"`
	Help  string `yaml:"help"`
}

// UnmarshalYAML allows "values: [go, rust]" alongside the fuller form.
func (v *rawValue) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		return node.Decode(&v.ID)
	}
	type plain rawValue
	return node.Decode((*plain)(v))
}

// Parse reads a choices.yaml document.
//
// Decoding is strict, so a typo in a hand-edited file is reported rather than
// silently producing a wizard that asks the wrong question.
func Parse(data []byte, origin string) ([]Choice, error) {
	var f choicesFile
	if err := yamlstrict.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", origin, err)
	}
	if f.Version != SchemaVersion {
		return nil, fmt.Errorf("%s: unsupported version %d, expected %d", origin, f.Version, SchemaVersion)
	}

	seen := make(map[string]bool, len(f.Choices))
	out := make([]Choice, 0, len(f.Choices))
	for i, raw := range f.Choices {
		c, err := build(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: choices[%d]: %w", origin, i, err)
		}
		if seen[c.ID] {
			return nil, fmt.Errorf("%s: duplicate choice id %q", origin, c.ID)
		}
		seen[c.ID] = true
		out = append(out, c)
	}
	return out, nil
}

// build turns one decoded entry into a Choice, placing the default into the
// field that matches its type.
func build(raw rawChoice) (Choice, error) {
	c := Choice{
		ID:    raw.ID,
		Label: raw.Label,
		Help:  raw.Help,
		Kind:  Kind(raw.Type),
		Group: raw.Group,
	}
	for _, v := range raw.Values {
		if v.ID == "" {
			return Choice{}, fmt.Errorf("choice %q has a value with no id", raw.ID)
		}
		c.Values = append(c.Values, Value{ID: v.ID, Label: v.Label, Help: v.Help})
	}
	if raw.Detect != nil {
		c.Detect = &Detector{AnyFileExists: raw.Detect.AnyFileExists}
	}

	if raw.Default != nil {
		switch c.Kind {
		case KindBool:
			b, ok := raw.Default.(bool)
			if !ok {
				return Choice{}, fmt.Errorf("choice %q is a bool but its default is not true or false", c.ID)
			}
			c.Bool = b

		case KindEnum:
			s, ok := raw.Default.(string)
			if !ok {
				return Choice{}, fmt.Errorf("choice %q is an enum but its default is not a string", c.ID)
			}
			c.Enum = s

		case KindMulti:
			items, ok := toStrings(raw.Default)
			if !ok {
				return Choice{}, fmt.Errorf("choice %q is a multi but its default is not a list of strings", c.ID)
			}
			c.Multi = items
		}
	}

	if err := c.Validate(); err != nil {
		return Choice{}, err
	}
	return c, nil
}
