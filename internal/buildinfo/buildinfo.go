// Package buildinfo carries the binary's identity.
package buildinfo

// Version is the release version. It is overridable at link time with
// -ldflags "-X github.com/jightning/establish-ai/internal/buildinfo.Version=..."
var Version = "0.1.0"

// Name is the command name, used in help text and generated file headers.
const Name = "establish-ai"
