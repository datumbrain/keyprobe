# keyprobe: build, test and release targets.

BIN     := keyprobe
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION:v%=%)
GO      ?= go

# Arguments for make dev, e.g. make dev ARGS="--scan ."
ARGS ?= --help
# Port for make site; not 8000/8080, so it never clashes with other servers.
SITE_PORT ?= 8743

.DEFAULT_GOAL := help
.PHONY: help dev build install test check vet fmt svgs site release tap clean

## help: list the available targets
help:
	@echo "keyprobe $(VERSION)"
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/^## /  make /' | sed 's/: /\t/' | expand -t 20

## dev: clean, build and run ./keyprobe with ARGS (default --help)
dev: clean build
	./$(BIN) $(ARGS)

## build: build ./keyprobe for this machine
build:
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) .

## install: install keyprobe into your Go bin directory
install:
	$(GO) install -trimpath -ldflags "$(LDFLAGS)" .

## test: Go tests, with the race detector
test:
	$(GO) test -race -count=1 ./...

## check: gofmt, vet and tests (what a release runs first)
check:
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }
	$(GO) vet ./...
	$(GO) test -race -count=1 ./...

## vet: go vet
vet:
	$(GO) vet ./...

## fmt: gofmt everything
fmt:
	gofmt -w .

## svgs: regenerate the terminal images in docs/
svgs:
	python3 -I scripts/gen-readme-svgs.py docs

## site: serve the GitHub Pages site in docs/ locally (port SITE_PORT, default 8743)
site:
	@echo "  http://127.0.0.1:$(SITE_PORT)"
	cd docs && python3 -m http.server $(SITE_PORT) --bind 127.0.0.1

## release: tag, build and publish a GitHub release, then update the Homebrew tap
release:
	@scripts/release.sh

## tap: republish the Homebrew formula for the latest release (or TAG=v1.0.4.261217)
tap:
	@tag="$(TAG)"; \
	if [ -z "$$tag" ]; then \
		tag="$$(gh release view --repo datumbrain/keyprobe --json tagName --jq .tagName)" || exit 1; \
	fi; \
	echo "==> Updating tap for $$tag"; \
	scripts/update-tap.sh "$$tag"

## clean: remove build output
clean:
	rm -rf $(BIN) dist
