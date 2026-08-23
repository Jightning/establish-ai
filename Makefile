# Falls back to a user-local toolchain, so `make build` works without editing
# your shell profile. Override with `make build GO=/path/to/go`.
GO      ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/go/bin/go)
BIN     := establish-ai
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X github.com/jightning/establish-ai/internal/buildinfo.Version=$(VERSION)

.PHONY: build install test check fmt vet vendor vendor-skills screens clean

# build: compile the binary into ./bin
build:
	$(GO) build -mod=vendor -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BIN) ./cmd/establish-ai

# install: install the binary into GOBIN (or ~/go/bin)
install:
	$(GO) install -mod=vendor -trimpath -ldflags "$(LDFLAGS)" ./cmd/establish-ai

# test: run the test suite
test:
	$(GO) test -mod=vendor ./...

# check: everything CI would run
check: fmt vet test
	$(GO) build -mod=vendor ./...

fmt:
	@test -z "$$(gofmt -l . | grep -v '^vendor/')" || { echo "unformatted files:"; gofmt -l . | grep -v '^vendor/'; exit 1; }

vet:
	$(GO) vet -mod=vendor ./...

# vendor: refresh the vendored dependency tree
vendor:
	$(GO) mod tidy
	$(GO) mod vendor

clean:
	rm -rf bin

# vendor-skills: pull skill files for the plugins templates enable
#
# Uses the network. The binary never does. Review the diff before committing:
# that review is the whole reason skills are vendored rather than fetched.
vendor-skills:
	python3 tools/vendor-skills.py

# screens: print the wizard's screens as text, without a terminal
screens:
	$(GO) test -mod=vendor ./internal/tui/ -run TestPrintScreens -v
