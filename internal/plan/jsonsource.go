package plan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/jightning/establish-ai/internal/render"
)

// A JSONPart is one module's contribution to a merged JSON document.
type JSONPart struct {
	Module string
	Value  map[string]any
}

// MergedJSONSource emits one JSON document merged from ordered contributions.
//
// This is the fourth Source. Settings cannot use the fragment mechanism because
// JSON objects do not concatenate, and a single conditional template in one
// module would mean every other module edits it to contribute.
type MergedJSONSource struct {
	Parts []JSONPart
}

// Content merges the parts and renders them with sorted keys, so re-running
// produces identical bytes and a diff always means a real change.
func (s MergedJSONSource) Content(render.Context) ([]byte, error) {
	merged, conflicts := MergeJSON(s.Parts)
	if len(conflicts) > 0 {
		return nil, fmt.Errorf("conflicting settings: %s", conflicts[0])
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(merged); err != nil {
		return nil, fmt.Errorf("encoding settings: %w", err)
	}
	return buf.Bytes(), nil
}

// MergeJSON combines contributions in order, reporting every irreconcilable
// collision rather than silently picking one.
//
// Objects merge recursively, arrays union while preserving first-seen order,
// and two identical scalars collapse. Two modules setting one key to different
// scalars is a conflict: resolving it by priority would make the answer depend
// on ordering a template author should not have to reason about.
func MergeJSON(parts []JSONPart) (map[string]any, []string) {
	out := map[string]any{}
	owners := map[string]string{}
	var conflicts []string

	for _, part := range parts {
		mergeObject(out, part.Value, part.Module, "", owners, &conflicts)
	}
	return out, conflicts
}

func mergeObject(dst, src map[string]any, module, prefix string, owners map[string]string, conflicts *[]string) {
	for _, key := range sortedKeys(src) {
		path := key
		if prefix != "" {
			path = prefix + "." + key
		}
		incoming := src[key]

		existing, present := dst[key]
		if !present {
			dst[key] = cloneValue(incoming)
			owners[path] = module
			continue
		}

		switch got := existing.(type) {
		case map[string]any:
			next, ok := incoming.(map[string]any)
			if !ok {
				*conflicts = append(*conflicts, describe(path, owners[path], module, "object", incoming))
				continue
			}
			mergeObject(got, next, module, path, owners, conflicts)

		case []any:
			next, ok := incoming.([]any)
			if !ok {
				*conflicts = append(*conflicts, describe(path, owners[path], module, "array", incoming))
				continue
			}
			dst[key] = unionArray(got, next)

		default:
			if !equalScalar(existing, incoming) {
				*conflicts = append(*conflicts, fmt.Sprintf(
					"%s: %q set to %v by %s and %v by %s",
					module, path, existing, owners[path], incoming, module))
			}
		}
	}
}

// unionArray appends values not already present, keeping first-seen order so
// the result is stable regardless of how many modules contribute.
func unionArray(base, extra []any) []any {
	out := append([]any(nil), base...)
	for _, v := range extra {
		if !containsValue(out, v) {
			out = append(out, cloneValue(v))
		}
	}
	return out
}

func containsValue(list []any, want any) bool {
	for _, v := range list {
		if equalScalar(v, want) {
			return true
		}
	}
	return false
}

// equalScalar compares by rendered form, which is exact for the scalar types
// YAML produces and avoids reflect for the nested cases.
func equalScalar(a, b any) bool {
	return fmt.Sprintf("%v|%T", a, a) == fmt.Sprintf("%v|%T", b, b)
}

func describe(path, owner, module, kind string, incoming any) string {
	return fmt.Sprintf("%s: %q is an %s set by %s, but %s contributes %T", module, path, kind, owner, module, incoming)
}

func cloneValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[k] = cloneValue(item)
		}
		return out
	case []any:
		out := make([]any, 0, len(t))
		for _, item := range t {
			out = append(out, cloneValue(item))
		}
		return out
	default:
		return v
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
