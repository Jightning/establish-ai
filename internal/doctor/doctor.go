// Package doctor compares a scaffolded project against the assistant settings
// already on this machine.
//
// It exists because the two are configured in different places by different
// people at different times. A plugin enabled for every project and a skill
// vendored into one are invisible to each other, and paying for both is easy to
// do and hard to notice.
package doctor

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/jightning/establish-ai/internal/skills"
)

// UserSettingsPath is where Claude Code keeps machine-wide settings.
func UserSettingsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

// A Finding is one plugin worth saying something about.
type Finding struct {
	Plugin string
	// Tokens is what it adds to every request, where the manifest knows.
	Tokens int
}

// A Report is what the comparison found.
type Report struct {
	// UserSettings is the file that was read, for the header.
	UserSettings string
	// Duplicated is enabled machine-wide and also present in the project.
	Duplicated []Finding
	// GlobalOnly is enabled machine-wide but not asked for by this project.
	GlobalOnly []Finding
	// DuplicatedTokens is what the overlap costs on every request.
	DuplicatedTokens int
}

// Inspect compares the project at target with this machine's settings.
func Inspect(manifest skills.Manifest, root fs.FS, target string) (Report, error) {
	var r Report

	path, err := UserSettingsPath()
	if err != nil {
		return r, err
	}
	r.UserSettings = path

	global, err := enabledPlugins(path)
	if err != nil {
		return r, err
	}

	project := projectPlugins(manifest, root, target)

	for _, name := range sortedKeys(global) {
		info := manifest.Plugins[name]
		f := Finding{Plugin: name, Tokens: info.ContextTokens}

		if project[name] {
			r.Duplicated = append(r.Duplicated, f)
			r.DuplicatedTokens += f.Tokens
			continue
		}
		// Servers and agents cost nothing until used, so leaving them on
		// machine-wide is not worth mentioning.
		if f.Tokens > 0 {
			r.GlobalOnly = append(r.GlobalOnly, f)
		}
	}
	return r, nil
}

// enabledPlugins reads the plugin names from a settings file. A missing file is
// not an error: plenty of machines have no user settings at all.
func enabledPlugins(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]bool{}, nil
	}
	if err != nil {
		return nil, err
	}

	var settings struct {
		EnabledPlugins map[string]bool `json:"enabledPlugins"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, err
	}

	out := map[string]bool{}
	for key, on := range settings.EnabledPlugins {
		if !on {
			continue
		}
		out[strip(key)] = true
	}
	return out, nil
}

// projectPlugins is everything the project supplies, whether copied as skill
// files or declared for Claude Code to fetch.
//
// Copied skills land under their own names rather than their plugin's, so
// superpowers arrives as a directory called brainstorming among others. They
// are mapped back through the manifest, or the overlap would be invisible.
func projectPlugins(manifest skills.Manifest, root fs.FS, target string) map[string]bool {
	out := map[string]bool{}

	if declared, err := enabledPlugins(filepath.Join(target, ".claude", "settings.json")); err == nil {
		for name := range declared {
			out[name] = true
		}
	}

	present := map[string]bool{}
	entries, err := os.ReadDir(filepath.Join(target, ".claude", "skills"))
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() {
			present[e.Name()] = true
		}
	}

	for name, info := range manifest.Plugins {
		if !info.Vendorable() || root == nil {
			continue
		}
		owned, err := fs.ReadDir(root, info.Path)
		if err != nil {
			continue
		}
		for _, e := range owned {
			if e.IsDir() && present[e.Name()] {
				out[name] = true
				break
			}
		}
	}
	return out
}

// strip turns "name@marketplace" into "name".
func strip(key string) string {
	for i := 0; i < len(key); i++ {
		if key[i] == '@' {
			return key[:i]
		}
	}
	return key
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
