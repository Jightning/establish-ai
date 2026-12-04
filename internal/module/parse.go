package module

import (
	"fmt"
	"io/fs"
	"strings"

	"github.com/jightning/establish-ai/internal/expr"
	"github.com/jightning/establish-ai/internal/safepath"
	"github.com/jightning/establish-ai/internal/yamlstrict"
)

// ManifestName is the file that marks a directory as a template module.
const ManifestName = "module.yaml"

type manifest struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	When        string `yaml:"when"`
	Priority    int    `yaml:"priority"`

	Requires  []string `yaml:"requires"`
	Conflicts []string `yaml:"conflicts"`

	Copy         []rawCopy      `yaml:"copy"`
	Render       []rawRender    `yaml:"render"`
	Fragments    []rawFragment  `yaml:"fragments"`
	Settings     map[string]any `yaml:"settings"`
	Enables      []string       `yaml:"enables"`
	SkillsTarget string         `yaml:"skills_target"`
	Effort       string         `yaml:"effort"`
	Mirror       []rawMirror    `yaml:"mirror"`
	Keep         []string       `yaml:"keep"`
}

type rawMirror struct {
	Source string `yaml:"source"`
	Target string `yaml:"target"`
}

type rawCopy struct {
	Source string `yaml:"source"`
	Target string `yaml:"target"`
}

type rawRender struct {
	Source string `yaml:"source"`
	Target string `yaml:"target"`
}

type rawFragment struct {
	Target  string `yaml:"target"`
	Source  string `yaml:"source"`
	Order   int    `yaml:"order"`
	Section string `yaml:"section"`
	Mode    string `yaml:"mode"`
}

// Parse reads a module.yaml and binds it to the payload filesystem rooted at
// the module's own directory.
//
// Every target path is validated here, at load time. A manifest that would
// write outside the project is rejected before any plan can reference it.
func Parse(data []byte, root fs.FS, origin string) (Module, error) {
	var mf manifest
	if err := yamlstrict.Unmarshal(data, &mf); err != nil {
		return Module{}, fmt.Errorf("%s: %w", origin, err)
	}

	m := Module{
		ID:          strings.TrimSpace(mf.ID),
		Name:        strings.TrimSpace(mf.Name),
		Description: strings.TrimSpace(mf.Description),
		WhenSource:  strings.TrimSpace(mf.When),
		Priority:    mf.Priority,
		Requires:    mf.Requires,
		Conflicts:   mf.Conflicts,
		Root:        root,
		Origin:      origin,
	}
	if m.ID == "" {
		return Module{}, fmt.Errorf("%s: manifest has no id", origin)
	}
	if !validID(m.ID) {
		return Module{}, fmt.Errorf("%s: id %q must contain only letters, digits, '-' and '_'", origin, m.ID)
	}
	if m.Name == "" {
		m.Name = m.ID
	}

	when, err := expr.Parse(m.WhenSource)
	if err != nil {
		return Module{}, fmt.Errorf("%s: invalid `when` condition: %w", origin, err)
	}
	m.When = when

	for _, k := range mf.Keep {
		k = strings.TrimSpace(k)
		if k == "" {
			return Module{}, fmt.Errorf("%s: keep lists an empty path", origin)
		}
		m.Keep = append(m.Keep, k)
	}

	for i, r := range mf.Mirror {
		rule, err := parseRule(r.Source, r.Target)
		if err != nil {
			return Module{}, fmt.Errorf("%s: mirror[%d]: %w", origin, i, err)
		}
		m.Mirror = append(m.Mirror, MirrorRule{Source: rule.Source, Target: rule.Target})
	}

	switch strings.TrimSpace(mf.Effort) {
	case "", "typical":
	case "light":
		m.Effort = -1
	case "heavy":
		m.Effort = 1
	default:
		return Module{}, fmt.Errorf("%s: effort %q must be light, typical, or heavy", origin, mf.Effort)
	}

	if len(mf.Settings) > 0 {
		m.Settings = append(m.Settings, SettingsRule{Value: mf.Settings})
	}
	for _, name := range mf.Enables {
		name = strings.TrimSpace(name)
		if name == "" {
			return Module{}, fmt.Errorf("%s: enables lists an empty plugin name", origin)
		}
		m.Enables = append(m.Enables, name)
	}
	if mf.SkillsTarget != "" {
		if mf.SkillsTarget != ".agents/skills" || len(m.Enables) == 0 {
			return Module{}, fmt.Errorf("%s: skills_target must be .agents/skills and requires an enables entry", origin)
		}
		m.SkillsTarget = mf.SkillsTarget
	}

	for i, r := range mf.Copy {
		rule, err := parseRule(r.Source, r.Target)
		if err != nil {
			return Module{}, fmt.Errorf("%s: copy[%d]: %w", origin, i, err)
		}
		m.Copy = append(m.Copy, CopyRule(rule))
	}
	for i, r := range mf.Render {
		rule, err := parseRule(r.Source, r.Target)
		if err != nil {
			return Module{}, fmt.Errorf("%s: render[%d]: %w", origin, i, err)
		}
		m.Render = append(m.Render, RenderRule(rule))
	}
	for i, r := range mf.Fragments {
		rule, err := parseRule(r.Source, r.Target)
		if err != nil {
			return Module{}, fmt.Errorf("%s: fragments[%d]: %w", origin, i, err)
		}
		mode := strings.TrimSpace(r.Mode)
		if mode != "" && mode != "append" && mode != "replace" {
			return Module{}, fmt.Errorf("%s: fragments[%d]: mode %q must be \"append\" or \"replace\"", origin, i, mode)
		}
		section := strings.TrimSpace(r.Section)
		if mode == "replace" && section == "" {
			return Module{}, fmt.Errorf("%s: fragments[%d]: mode \"replace\" needs a section to replace", origin, i)
		}
		m.Fragments = append(m.Fragments, FragmentRule{
			Source:  rule.Source,
			Target:  rule.Target,
			Order:   r.Order,
			Section: section,
			Replace: mode == "replace",
		})
	}

	if len(m.Copy) == 0 && len(m.Render) == 0 && len(m.Fragments) == 0 &&
		len(m.Settings) == 0 && len(m.Enables) == 0 && len(m.Mirror) == 0 &&
		len(m.Keep) == 0 {
		return Module{}, fmt.Errorf("%s: module %q contributes nothing", origin, m.ID)
	}
	return m, nil
}

// rule is the shared shape of every manifest verb: a payload source and a
// project-relative target.
type rule struct {
	Source string
	Target string
}

func parseRule(source, target string) (rule, error) {
	src, err := payloadPath(source)
	if err != nil {
		return rule{}, fmt.Errorf("source: %w", err)
	}
	tgt, err := safepath.Rel(target)
	if err != nil {
		return rule{}, fmt.Errorf("target: %w", err)
	}
	return rule{Source: src, Target: tgt}, nil
}

// payloadPath validates a path into the module's own directory. It uses the
// same containment rules as project targets: a module may not read outside
// itself.
func payloadPath(p string) (string, error) {
	clean, err := safepath.Rel(p)
	if err != nil {
		return "", err
	}
	if !fs.ValidPath(clean) {
		return "", fmt.Errorf("%q is not a valid module-relative path", p)
	}
	return clean, nil
}

func validID(s string) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}
