PKG := github.com/git-l10n/git-po-helper
TARGET := git-po-helper
PYTHON ?= python3
RUFF ?= ruff
PY_TARGETS := py-fmt py-lint py-ut py-test
GO_GOALS := $(filter-out help $(PY_TARGETS),$(MAKECMDGOALS))
export CGO_ENABLED ?= 0

ifneq ($(GO_GOALS),)
ifeq ($(shell go env GOOS),darwin)
    # The Go internal linker selects its own minimum. This is for clang
    # when a caller explicitly enables cgo and external linking.
    export MACOSX_DEPLOYMENT_TARGET ?= 13.0
endif
endif

VENDOR_EXISTS=$(shell test -d vendor && echo 1 || echo 0)
ifeq ($(VENDOR_EXISTS), 1)
    GOBUILD := GO111MODULE=on go build -mod=vendor
    GOTEST := GO111MODULE=on go test -mod=vendor
else
    GOBUILD := GO111MODULE=on go build
    GOTEST := GO111MODULE=on go test
endif

ifeq ($(shell uname), Darwin)
    CC := clang
endif

# Include untracked Go files and support builds outside a Git checkout.
FOUND_SOURCE_FILES := $(shell find . \
    \( -name .git -o -name node_modules -o -path ./test -o -path ./contrib \) -prune \
    -o -type f -name '*.go' -print | sed 's|^\./||' | LC_ALL=C sort)
FOUND_SOURCE_FILES += go.mod go.sum $(wildcard config/prompts/*.txt config/prompts/*.md)

# Returns a list of all non-vendored (local packages)
LOCAL_PACKAGES = $(shell go list ./... | grep -v -e '^$(PKG)/vendor/')

define message
	@echo "### $(1)"
endef

.DEFAULT_GOAL := help
.PHONY: help all build

help: ## Show available targets
	@echo "Available targets:"
	@awk -F ':.*## ' '/^[a-zA-Z0-9_-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' Makefile

build: $(TARGET) ## Build git-po-helper (RELEASE=1 strips debug info and trims paths)
all: build ## Alias for build

VERSION-FILE: FORCE
	$(call message,Generate version file)
	@/bin/sh ./VERSION-GEN
# Help and Python checks need no generated Go version.
ifneq ($(GO_GOALS),)
-include VERSION-FILE
endif

# Define linker flags after loading VERSION-FILE.
LDFLAGS := -X $(PKG)/version.Version=$(VERSION)
ifeq ($(RELEASE),1)
    GOBUILD += -trimpath
    LDFLAGS += -s -w
endif

# Compare flags directly: a mode switch can share the binary's timestamp.
# Only call go build for newer inputs or changes to flags or the file list.
git-po-helper: $(FOUND_SOURCE_FILES) data/iso-3166.go data/iso-639.go FORCE | VERSION-FILE
	@set -e; tmp="BUILD-FLAGS.$$$$"; trap 'rm -f "$$tmp"' EXIT; \
	{ \
		printf '%s\n' "$(GOBUILD)" "$(LDFLAGS)" "$$MACOSX_DEPLOYMENT_TARGET"; \
		go env -json GOVERSION GOOS GOARCH GOAMD64 GOARM64 CGO_ENABLED GOFLAGS; \
		printf '%s\n' '$(subst ','\'',$(FOUND_SOURCE_FILES))'; \
	} >"$$tmp"; \
	if test -f "$@" && test -z "$(if $(filter-out FORCE,$?),newer)" && cmp -s "$$tmp" BUILD-FLAGS; then \
		exit 0; \
	fi; \
	echo "### Building $@"; \
	$(GOBUILD) -ldflags "$(LDFLAGS)" -o $@; \
	cmp -s "$$tmp" BUILD-FLAGS || mv -f "$$tmp" BUILD-FLAGS

data/iso-3166.go: data/iso-3166.csv data/iso-3166.t
	$(call message,Generate code for iso-3166 and iso-639)
	go generate github.com/git-l10n/git-po-helper/data/...

data/iso-639.go: data/iso-639.csv data/iso-639.t
	$(call message,Generate code for iso-639 and iso-3166)
	go generate github.com/git-l10n/git-po-helper/data/...

.PHONY: golint lint
golint: lint ## Alias for lint
lint: ## Run static analysis
	$(call message,Testing using static analysis tools for better coding style)
	go vet ./...
	staticcheck -checks all ./...

.PHONY: $(PY_TARGETS)
py-fmt: ## Fix lint issues and format Python scripts
	$(RUFF) check --fix scripts
	$(RUFF) format scripts

py-lint: ## Check Python scripts and formatting without editing files
	$(RUFF) check scripts
	$(RUFF) format --check scripts

py-ut: ## Run offline Python unit tests
	$(PYTHON) -m unittest discover -s scripts

py-test: py-lint py-ut ## Run all Python checks

test: $(TARGET) lint ut it ## Run lint, unit and integration tests

# Variables set for github-test (simulate a GitHub-hosted runner; see flag.GitHubActionEvent,
# checkCommitDate slack, ReportTypos defaults, checkPoFilterContent skip, etc.).
GITHUB_TEST_ENV = GITHUB_ACTIONS=true CI=true

ut: $(TARGET) ## Run unit tests
	$(call message,Testing git-po-helper for unit tests)
	$(GOTEST) $(PKG)/...

it: $(TARGET) ## Run integration tests
	$(call message,Testing git-po-helper for integration tests)
	@make -C test GIT_TEST_OPTS="--debug --verbose-log -x" prove

# Unit tests with GITHUB_ACTIONS/CI set (see flag.GitHubActionEvent, ReportTypos defaults, etc.).
gh-ut: $(TARGET) ## Run unit tests with GitHub Actions defaults
	$(call message,Unit tests with GitHub Actions-like environment)
	env $(GITHUB_TEST_ENV) $(GOTEST) $(PKG)/...

# Integration tests with the same GitHub Actions-like environment (lighter GIT_TEST_OPTS than "it").
gh-it: $(TARGET) ## Run integration tests with GitHub Actions defaults
	$(call message,Integration tests with GitHub Actions-like environment)
	env $(GITHUB_TEST_ENV) $(MAKE) -C test GIT_TEST_OPTS="--debug --verbose-log -x" DEFAULT_TEST_TARGET=prove

# Same coverage as "make test" (lint + unit + integration) under GITHUB_ACTIONS=true and CI=true.
# GITHUB_EVENT_NAME is left unset so GitHubActionEvent() uses the GITHUB_ACTIONS fallback ("workflow").
github-test: $(TARGET) lint gh-ut gh-it ## Run lint and both GitHub Actions test suites

clean: ## Remove build artifacts
	$(call message,Cleaning $(TARGET))
	@rm -f $(TARGET)
	@rm -f VERSION-FILE BUILD-FLAGS

.PHONY: test clean
.PHONY: go-gen
.PHONY: FORCE
.PHONY: ut it gh-ut gh-it github-test
