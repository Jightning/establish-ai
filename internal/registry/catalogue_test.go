package registry

import (
	"os"
	"strings"
	"testing"
)

// cataloguePath is the document describing everything the templates can install.
const cataloguePath = "../../docs/whats-included.md"

// The catalogue is the answer to "why is this in my project". A plugin that is
// installed but undocumented, or documented but no longer installed, makes it
// untrustworthy, and an untrustworthy catalogue is worse than none.
func TestCatalogueMatchesWhatIsShipped(t *testing.T) {
	data, err := os.ReadFile(cataloguePath)
	if err != nil {
		t.Fatalf("reading catalogue: %v", err)
	}
	doc := string(data)

	reg := loadShipped(t)
	for name := range reg.Skills.Plugins {
		if !strings.Contains(doc, name) {
			t.Errorf("plugin %q is installable but not described in %s", name, cataloguePath)
		}
	}
}

// Every axis and choice the wizard asks about should be explained somewhere the
// user can read at their own pace.
func TestCatalogueCoversEveryQuestion(t *testing.T) {
	data, err := os.ReadFile(cataloguePath)
	if err != nil {
		t.Fatalf("reading catalogue: %v", err)
	}
	doc := strings.ToLower(string(data))

	reg := loadShipped(t)
	for _, a := range reg.Axes {
		if !strings.Contains(doc, strings.ToLower(a.ID)) {
			t.Errorf("axis %q is not mentioned in %s", a.ID, cataloguePath)
		}
	}
	for _, c := range reg.Choices {
		if !strings.Contains(doc, strings.ToLower(c.ID)) &&
			!strings.Contains(doc, strings.ToLower(c.Label)) {
			t.Errorf("choice %q is not mentioned in %s", c.ID, cataloguePath)
		}
	}
}
