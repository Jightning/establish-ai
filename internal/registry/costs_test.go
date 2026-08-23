package registry

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The catalogue quotes a cost for every plugin. Those numbers are generated
// from the manifest by tools/sync-docs.py, and this fails if they have drifted,
// which is what stops the document quietly becoming fiction.
func TestCatalogueCostsMatchTheManifest(t *testing.T) {
	data, err := os.ReadFile(cataloguePath)
	if err != nil {
		t.Fatalf("reading catalogue: %v", err)
	}
	doc := string(data)

	reg := loadShipped(t)
	for name, info := range reg.Skills.Plugins {
		want := "free until used"
		if info.ContextTokens > 0 {
			want = fmt.Sprintf("~%s tokens", thousandsForTest(info.ContextTokens))
		}
		row := fmt.Sprintf("| `%s` |", name)

		line := lineContaining(doc, row)
		if line == "" {
			t.Errorf("plugin %q has no cost row in the catalogue; run `make vendor-skills`", name)
			continue
		}
		if !strings.Contains(line, want) {
			t.Errorf("plugin %q: catalogue says %q, manifest says %s; run `make vendor-skills`",
				name, strings.TrimSpace(line), want)
		}
	}
}

func lineContaining(doc, needle string) string {
	for _, line := range strings.Split(doc, "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	return ""
}

func thousandsForTest(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}
