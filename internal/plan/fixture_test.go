package plan

import "github.com/jightning/establish-ai/internal/render"

func ctxFixture() render.Context {
	return render.NewContext("demo", "/tmp/demo", "test", map[string]int{}, nil)
}
