// Package profile persists the ratings from a run so it can be replayed.
package profile

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jightning/establish-ai/internal/axis"
	"github.com/jightning/establish-ai/internal/buildinfo"
	"github.com/jightning/establish-ai/internal/yamlstrict"

	"gopkg.in/yaml.v3"
)

// FileName is written into every scaffolded project.
const FileName = ".establish-ai.yaml"

// SchemaVersion is the only profile version this binary understands.
// SchemaVersion is the version this binary writes. Version 1 files are still
// read, with every choice left at its default, so profiles saved before choices
// existed keep working.
const SchemaVersion = 2

// minSchemaVersion is the oldest profile this binary can read.
const minSchemaVersion = 1

// A Profile records the inputs of a run.
type Profile struct {
	Version     int            `yaml:"version"`
	ProjectName string         `yaml:"project_name"`
	Ratings     map[string]int `yaml:"ratings"`
	Choices     map[string]any `yaml:"choices,omitempty"`
	Modules     []string       `yaml:"modules,omitempty"`
	GeneratedAt string         `yaml:"generated_at,omitempty"`
	GeneratedBy string         `yaml:"generated_by,omitempty"`
}

// New builds a profile from a completed run.
func New(projectName string, ratings axis.Ratings, choices map[string]any, modules []string) Profile {
	return Profile{
		Version:     SchemaVersion,
		ProjectName: projectName,
		Ratings:     map[string]int(ratings),
		Choices:     choices,
		Modules:     modules,
		GeneratedAt: time.Now().Format(time.RFC3339),
		GeneratedBy: buildinfo.Name + " " + buildinfo.Version,
	}
}

// Load reads a profile from disk.
func Load(path string) (Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, fmt.Errorf("reading profile %s: %w", path, err)
	}
	var p Profile
	if err := yamlstrict.Unmarshal(data, &p); err != nil {
		return Profile{}, fmt.Errorf("%s: %w", path, err)
	}
	if p.Version < minSchemaVersion || p.Version > SchemaVersion {
		return Profile{}, fmt.Errorf("%s: unsupported profile version %d, expected %d..%d", path, p.Version, minSchemaVersion, SchemaVersion)
	}
	if len(p.Ratings) == 0 {
		return Profile{}, fmt.Errorf("%s: profile records no ratings", path)
	}
	return p, nil
}

// Save writes a profile, creating parent directories as needed.
func Save(path string, p Profile) error {
	data, err := yaml.Marshal(p)
	if err != nil {
		return fmt.Errorf("encoding profile: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("creating directory for %s: %w", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing profile %s: %w", path, err)
	}
	return nil
}

// NamedPath resolves a saved profile name to a file path.
//
// The name is restricted to a plain identifier so that `--profile ../../etc/x`
// cannot reach outside the profile directory.
func NamedPath(name string) (string, error) {
	if !validName(name) {
		return "", fmt.Errorf("profile name %q must contain only letters, digits, '-' and '_'", name)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locating config directory: %w", err)
	}
	return filepath.Join(base, buildinfo.Name, "profiles", name+".yaml"), nil
}

// List returns the names of saved profiles, for error messages and help.
func List() []string {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(base, buildinfo.Name, "profiles"))
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".yaml") {
			names = append(names, strings.TrimSuffix(e.Name(), ".yaml"))
		}
	}
	return names
}

func validName(s string) bool {
	if s == "" {
		return false
	}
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
