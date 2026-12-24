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

# Run one tier per invocation. Each tier selects its own checks, and
# independent integration runs would overwrite the same test directories.
TEST_TIERS := test-l1 test-l2 test-l3
CI_CHECKS := lint ut py-test gh-it
TEST_GOALS := $(TEST_TIERS) test-bench test test-typo-eval $(CI_CHECKS) it gh-ut py-lint py-ut
ifneq ($(filter $(TEST_TIERS) test-bench,$(MAKECMDGOALS)),)
ifneq ($(words $(filter $(TEST_GOALS),$(MAKECMDGOALS))),1)
$(error Run one test tier at a time without additional test targets)
endif
ifneq ($(findstring command line,$(origin T) $(origin RUN)),)
$(error T and RUN are for individual checks; use COMMIT_TESTS to select L2 scripts)
endif
endif
ifneq ($(filter it test,$(MAKECMDGOALS)),)
ifneq ($(filter gh-it,$(MAKECMDGOALS)),)
$(error Run local and Actions integration tests separately)
endif
endif

.PHONY: test $(TEST_TIERS) test-typo-eval test-bench
test-l1: test-typo-eval ## Quick development checks (target 30s)
	$(GOTEST) ./util -run '^Test($(REPORT_TESTS)|$(PO_TESTS)|$(COMMIT_UNIT_TESTS))'

test-l2: ## Pre-commit checks with selected integration tests (target 60s)
	$(if $(strip $(COMMIT_TESTS)),,$(error COMMIT_TESTS must select at least one script))
	$(MAKE) -j$(TEST_JOBS) $(CI_CHECKS) T="$(COMMIT_TESTS)"

test-l3: ## Full push and pull request checks (target 120s)
	$(MAKE) -j$(TEST_JOBS) $(CI_CHECKS)

test: lint ut it ## Local regression with local policy defaults

.PHONY: lint ut it gh-ut gh-it
lint: ## Run static analysis
	$(call message,Testing using static analysis tools for better coding style)
	go vet ./...
	staticcheck -checks all ./...

.PHONY: $(PY_TARGETS)
py-fmt: ## Fix lint issues and format Python scripts
	$(RUFF) check --fix scripts
	$(RUFF) format scripts

py-lint:
	$(RUFF) check scripts
	$(RUFF) format --check scripts

py-ut:
	$(PYTHON) -m unittest discover -s scripts

py-test: py-lint py-ut ## Run all Python checks

# ut and both integration runners share the binary prerequisite.
TEST_JOBS ?= 4
COMMIT_TESTS ?= t0030-check-po.sh t0039-typo-eval.sh \
	t0041-check-commits-with-typos.sh t0045-report-visibility.sh

# An Intel Go installation on Apple Silicon otherwise starts hundreds
# of translated helper processes. Keep explicit GOARCH choices intact.
ifneq ($(filter $(TEST_TIERS),$(MAKECMDGOALS)),)
ifeq ($(shell uname -sm),Darwin arm64)
export GOARCH ?= arm64
export GIT_PROVE_OPTS ?= --timer --jobs 7
endif
endif

REPORT_TESTS = .*Report|RangeWarning|Preview|SharedPatternFix|CommitDiagnostic
PO_TESTS = .*Typo|HeaderReport|CommandPath|DefaultCommandPath|FindMismatched
COMMIT_UNIT_TESTS = Commit|PRRange|RangeReport

test-typo-eval:
	$(PYTHON) -B -m unittest discover -s test/typo-eval

test-bench:
	@set -e; for tier in $(TEST_TIERS); do \
		echo "### Timing $$tier"; \
		/usr/bin/time -p $(MAKE) "$$tier" GOFLAGS="$(GOFLAGS) -count=1"; \
	done

# Clear the host event so only tests that select an event use its policy.
GITHUB_TEST_ENV = -u GITHUB_EVENT_NAME GITHUB_ACTIONS=true CI=true

# Pass the regex as a single shell argument, preserving anchors and quotes.
ifeq ($(origin RUN),command line)
ifneq ($(filter test,$(MAKECMDGOALS)),)
$(error Use make ut RUN=... to filter unit tests)
endif
export GO_TEST_PATTERN := $(value RUN)
UT_FLAGS := -run "$$GO_TEST_PATTERN"
endif

ut: $(TARGET) ## Run Go unit tests (RUN=<regexp>)
	$(call message,Testing git-po-helper for unit tests)
	$(GOTEST) $(PKG)/... $(UT_FLAGS)

it: $(TARGET) ## Run local integration tests (T=<scripts>)
	$(call message,Testing git-po-helper for integration tests)
	@$(MAKE) -C test GIT_TEST_OPTS="--debug --verbose-log -x" prove

# Unit tests with GITHUB_ACTIONS/CI set (see flag.GitHubActionEvent, ReportTypos defaults, etc.).
gh-ut: $(TARGET)
	$(call message,Unit tests with GitHub Actions-like environment)
	env $(GITHUB_TEST_ENV) $(GOTEST) $(PKG)/...

# Integration tests with the same GitHub Actions-like environment.
gh-it: $(TARGET)
	$(call message,Integration tests with GitHub Actions-like environment)
	env $(GITHUB_TEST_ENV) $(MAKE) -C test GIT_TEST_OPTS="--debug --verbose-log -x" DEFAULT_TEST_TARGET=prove

clean: ## Remove build artifacts
	$(call message,Cleaning $(TARGET))
	@rm -f $(TARGET)
	@rm -f VERSION-FILE BUILD-FLAGS

.PHONY: clean
.PHONY: go-gen
.PHONY: FORCE
