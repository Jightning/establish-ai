package axis

import (
	"fmt"

	"github.com/jightning/establish-ai/internal/yamlstrict"
)

// SchemaVersion is the only axes.yaml version this binary understands.
const SchemaVersion = 1

type axesFile struct {
	Version int       `yaml:"version"`
	Axes    []rawAxis `yaml:"axes"`
}

type rawAxis struct {
	ID      string     `yaml:"id"`
	Label   string     `yaml:"label"`
	Help    string     `yaml:"help"`
	Default *int       `yaml:"default"`
	Levels  []rawLevel `yaml:"levels"`
}

type rawLevel struct {
	At    int    `yaml:"at"`
	Label string `yaml:"label"`
	Help  string `yaml:"help"`
}

// Parse reads an axes.yaml document.
//
// Decoding is strict: an unrecognised key is an error rather than a silently
// ignored line, so a typo in a hand-edited file is reported instead of
// producing a subtly wrong wizard.
func Parse(data []byte, origin string) ([]Axis, error) {
	var f axesFile
	if err := yamlstrict.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s: %w", origin, err)
	}
	if f.Version != SchemaVersion {
		return nil, fmt.Errorf("%s: unsupported version %d, expected %d", origin, f.Version, SchemaVersion)
	}
	if len(f.Axes) == 0 {
		return nil, fmt.Errorf("%s: declares no axes", origin)
	}

	seen := make(map[string]bool, len(f.Axes))
	axes := make([]Axis, 0, len(f.Axes))
	for i, raw := range f.Axes {
		a := Axis{ID: raw.ID, Label: raw.Label, Help: raw.Help, Default: DefaultValue}
		for _, l := range raw.Levels {
			if l.Label == "" {
				return nil, fmt.Errorf("%s: axes[%d]: level %d has no label", origin, i, l.At)
			}
			a.Levels = append(a.Levels, Level{At: l.At, Label: l.Label, Help: l.Help})
		}
		if raw.Default != nil {
			a.Default = *raw.Default
		}
		if err := a.Validate(); err != nil {
			return nil, fmt.Errorf("%s: axes[%d]: %w", origin, i, err)
		}
		if seen[a.ID] {
			return nil, fmt.Errorf("%s: duplicate axis id %q", origin, a.ID)
		}
		seen[a.ID] = true
		axes = append(axes, a)
	}
	return axes, nil
}
