package registry

import (
	"testing"

	establish "github.com/jightning/establish-ai"
)

// loadShipped loads the real embedded registry, so the tests above check what
// users actually get rather than a fixture.
func loadShipped(t *testing.T) *Registry {
	t.Helper()
	reg, err := Load(establish.Templates(), "")
	if err != nil {
		t.Fatalf("loading shipped registry: %v", err)
	}
	return reg
}
