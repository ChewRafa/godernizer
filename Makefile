# SPDX-License-Identifier: GPL-3.0-or-later

SHELL := /bin/sh

BINARY    := godernizer
CMD       := ./cmd/godernizer
BIN_DIR   := bin
DIST_DIR  := dist
COVERAGE  := coverage.out
PREFIX    ?= /usr/local
DESTDIR   ?=
ARGS      ?=

GO        ?= go
GOFUMPT   ?= gofumpt
GOLANGCI  ?= golangci-lint
BUILDFLAGS := -trimpath

GOTESTSUM   := $(shell command -v gotestsum 2>/dev/null)
TEST_RUNNER := $(if $(GOTESTSUM),$(GOTESTSUM) --format testname --,$(GO) test)

.DEFAULT_GOAL := help

.PHONY: help all build install uninstall run test test-cover bench \
	fmt fmt-check lint lint-fix tidy tidy-check vet check clean

help: ## Show this help
	@awk 'BEGIN {FS = ":.*##"; printf "Usage: make <target>\n\nTargets:\n"} \
		/^[a-zA-Z0-9_-]+:.*##/ {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

all: build ## Build the binary

build: ## Build bin/godernizer
	@mkdir -p $(BIN_DIR)
	$(GO) build $(BUILDFLAGS) -o $(BIN_DIR)/$(BINARY) $(CMD)

install: build ## Install to PREFIX/bin (default: /usr/local)
	install -d $(DESTDIR)$(PREFIX)/bin
	install -m 0755 $(BIN_DIR)/$(BINARY) $(DESTDIR)$(PREFIX)/bin/$(BINARY)

uninstall: ## Remove the installed binary
	rm -f $(DESTDIR)$(PREFIX)/bin/$(BINARY)

run: ## Run the program; pass ARGS="--check"
	$(GO) run $(CMD) $(ARGS)

test: ## Run tests with the race detector
	$(TEST_RUNNER) -race -count=1 ./...

test-cover: ## Run tests and print coverage
	$(GO) test -race -count=1 -covermode=atomic -coverprofile=$(COVERAGE) ./...
	$(GO) tool cover -func=$(COVERAGE)

bench: ## Run benchmarks
	$(GO) test -run=^$$ -bench=. -benchmem ./...

fmt: ## Format Go sources
	$(GOFUMPT) -w .

fmt-check: ## Verify Go formatting
	@test -z "$$($(GOFUMPT) -l .)" || (echo "run: make fmt"; $(GOFUMPT) -l .; exit 1)

lint: ## Run golangci-lint
	$(GOLANGCI) run ./...

lint-fix: ## Run golangci-lint with automatic fixes
	$(GOLANGCI) run --fix ./...

tidy: ## Tidy go.mod/go.sum
	$(GO) mod tidy

tidy-check: ## Verify go.mod/go.sum are tidy
	@set -e; \
	trap 'rm -f go.mod.tidy go.sum.tidy' EXIT; \
	cp go.mod go.mod.tidy; \
	if [ -f go.sum ]; then cp go.sum go.sum.tidy; else : > go.sum.tidy; fi; \
	$(GO) mod tidy; \
	diff -u go.mod.tidy go.mod; \
	if [ -f go.sum ]; then diff -u go.sum.tidy go.sum; fi

vet: ## Run go vet
	$(GO) vet ./...

check: fmt-check tidy-check vet lint test build ## Run the full local/CI check
	@echo "OK"

clean: ## Remove build and coverage artifacts
	rm -rf $(BIN_DIR) $(DIST_DIR) $(COVERAGE)
