.PHONY: build test cover vet fmt check gate hooks dist

GO     ?= go
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
DIRTY  := $(shell git diff --quiet HEAD 2>/dev/null || echo .dirty)

# A local build says it is local, so it is never mistaken for a release.
VERSION ?= 0.0.0-dev+$(COMMIT)$(DIRTY)

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "-X github.com/aguinelo/dcode/internal/version.Version=$(VERSION)" -o bin/dcode ./cmd/dcode

test:
	$(GO) test -race -coverprofile=coverage.out ./...

# Holds the 90% floor on the profile the tests just wrote.
cover: test
	@sh scripts/coverage.sh coverage.out

vet:
	$(GO) vet ./...

# Reports unformatted files and fails; it never rewrites them. It uses the gofmt
# of the pinned toolchain, not the one in PATH.
fmt:
	@out=$$("$$($(GO) env GOROOT)/bin/gofmt" -l cmd internal scripts) || exit 1; \
	if [ -n "$$out" ]; then echo "gofmt: unformatted files:"; echo "$$out"; exit 1; fi

check: fmt vet cover build

# Every check of the last commit, on macOS and on Linux. A push runs it too.
gate:
	@sh scripts/gate.sh

# Once in each clone: makes a push wait for the gate.
hooks:
	git config core.hooksPath .githooks

# The archives of a release: make dist TAG=v1.2.3
dist:
	@sh scripts/dist.sh "$(TAG)"
