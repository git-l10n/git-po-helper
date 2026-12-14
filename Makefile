PKG := github.com/git-l10n/git-po-helper
TARGET := git-po-helper
export CGO_ENABLED ?= 0

ifeq ($(shell go env GOOS),darwin)
    # The Go internal linker selects its own minimum. This is for clang
    # when a caller explicitly enables cgo and external linking.
    export MACOSX_DEPLOYMENT_TARGET ?= 13.0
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

## Exhaustive lists of our source files, either dynamically generated,
## or hardcoded.
SOURCES_CMD = ( \
        git ls-files \
                '*.go' \
                ':!test' \
                ':!contrib' \
                2>/dev/null || \
        $(FIND) . \
                \( -name .git -type d -prune \) \
                -o \( -name test -type d -prune \) \
                -o \( -name contrib -type d -prune \) \
                -o \( -name '*.go' -type f -print \) \
                | sed -e 's|^\./||' \
        )
FOUND_SOURCE_FILES := $(shell $(SOURCES_CMD))
FOUND_SOURCE_FILES += $(wildcard config/prompts/*.txt)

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

build: $(TARGET) ## Build git-po-helper
all: build ## Alias for build

VERSION-FILE: FORCE
	$(call message,Generate version file)
	@/bin/sh ./VERSION-GEN
# Help needs no generated version, even in a fresh checkout.
ifneq ($(strip $(filter-out help,$(MAKECMDGOALS))),)
-include VERSION-FILE
endif

# Define LDFLAGS after include of REPO-VERSION-FILE
LDFLAGS := -ldflags "-X $(PKG)/version.Version=$(VERSION)"

git-po-helper: $(FOUND_SOURCE_FILES) data/iso-3166.go data/iso-639.go | VERSION-FILE
	$(call message,Building $@)
	$(GOBUILD) $(LDFLAGS) -o $@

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
	@rm -f VERSION-FILE

.PHONY: test clean
.PHONY: go-gen
.PHONY: FORCE
.PHONY: ut it gh-ut gh-it github-test
