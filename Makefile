# Kure Makefile - A Go library for programmatically building Kubernetes resources for GitOps tools
# Provides standardized commands for building, testing, linting, and development workflows

# Go configuration
GO := go
GOROOT ?= $(shell go env GOROOT)
GOPATH ?= $(shell go env GOPATH)
GOOS ?= $(shell go env GOOS)
GOARCH ?= $(shell go env GOARCH)

# Ignore parent workspace files — Makefile targets test this module in isolation
export GOWORK ?= off

# Project configuration
MODULE := $(shell head -1 go.mod | awk '{print $$2}')
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME := $(shell date -u '+%Y-%m-%d_%H:%M:%S')
GIT_COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")

# Build configuration
BUILD_DIR := bin
OUTPUT_DIR := out
COVERAGE_DIR := coverage

# Test configuration
# go test -timeout is per test binary, so this must cover the slowest package,
# not a typical one. It has the same value as the -timeout of the test job in ci.yml.
TEST_TIMEOUT ?= 30m
TEST_PACKAGES := ./...

# Linting configuration
GOLANGCI_LINT_VERSION := v2.15.0

# Colors for output
COLOR_RESET := \033[0m
COLOR_BOLD := \033[1m
COLOR_GREEN := \033[32m
COLOR_YELLOW := \033[33m
COLOR_BLUE := \033[34m
COLOR_RED := \033[31m

.PHONY: help
help: ## Display this help message
	@echo "$(COLOR_BOLD)Kure Makefile Commands$(COLOR_RESET)"
	@echo "$(COLOR_BLUE)A Go library for programmatically building Kubernetes resources for GitOps tools$(COLOR_RESET)"
	@echo ""
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "$(COLOR_GREEN)%-20s$(COLOR_RESET) %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: info
info: ## Display project information
	@echo "$(COLOR_BOLD)Project Information$(COLOR_RESET)"
	@echo "Module:      $(MODULE)"
	@echo "Version:     $(VERSION)"
	@echo "Git Commit:  $(GIT_COMMIT)"
	@echo "Build Time:  $(BUILD_TIME)"
	@echo "Go Version:  $(shell $(GO) version)"
	@echo "GOOS:        $(GOOS)"
	@echo "GOARCH:      $(GOARCH)"

# =============================================================================
# Dependencies
# =============================================================================

.PHONY: deps
deps: ## Download and tidy Go modules
	@echo "$(COLOR_YELLOW)Downloading dependencies...$(COLOR_RESET)"
	$(GO) mod download
	$(GO) mod tidy
	@echo "$(COLOR_GREEN)Dependencies updated$(COLOR_RESET)"

.PHONY: outdated
outdated: ## List outdated Go dependencies
	@echo "$(COLOR_YELLOW)Checking for outdated dependencies...$(COLOR_RESET)"
	$(GO) list -m -u -json all 2>/dev/null | \
		python3 -c "import sys,json; [print(f\"{m['Path']}: {m['Version']} -> {m['Update']['Version']}\") for line in sys.stdin.read().split('}\n{') for m in [json.loads('{' + line.strip().strip('{}').strip() + '}')] if 'Update' in m]" 2>/dev/null || \
		$(GO) list -m -u all 2>/dev/null | grep '\[' || echo "All dependencies are up to date"
	@echo "$(COLOR_GREEN)Dependency check completed$(COLOR_RESET)"

.PHONY: deps-upgrade
deps-upgrade: ## Upgrade all dependencies to latest versions
	@echo "$(COLOR_YELLOW)Upgrading dependencies...$(COLOR_RESET)"
	$(GO) get -u ./...
	$(GO) mod tidy
	@echo "$(COLOR_GREEN)Dependencies upgraded$(COLOR_RESET)"

# =============================================================================
# Testing
# =============================================================================

.PHONY: test
test: $(COVERAGE_DIR) ## Run all tests, writing the coverage profile check-coverage reads
	@echo "$(COLOR_YELLOW)Running tests...$(COLOR_RESET)"
	$(GO) test -coverprofile=$(COVERAGE_DIR)/coverage.out -covermode=atomic -timeout $(TEST_TIMEOUT) $(TEST_PACKAGES)
	@echo "$(COLOR_GREEN)All tests passed$(COLOR_RESET)"

.PHONY: test-short
test-short: ## Run short tests only (quick feedback)
	@echo "$(COLOR_YELLOW)Running short tests...$(COLOR_RESET)"
	$(GO) test -short -timeout $(TEST_TIMEOUT) $(TEST_PACKAGES)
	@echo "$(COLOR_GREEN)Short tests passed$(COLOR_RESET)"

.PHONY: test-race
test-race: ## Run tests with race detection
	@echo "$(COLOR_YELLOW)Running tests with race detection...$(COLOR_RESET)"
	$(GO) test -race -timeout $(TEST_TIMEOUT) $(TEST_PACKAGES)
	@echo "$(COLOR_GREEN)All race tests passed$(COLOR_RESET)"

.PHONY: test-coverage
test-coverage: $(COVERAGE_DIR) ## Run tests with coverage report
	@echo "$(COLOR_YELLOW)Running tests with coverage...$(COLOR_RESET)"
	$(GO) test -coverprofile=$(COVERAGE_DIR)/coverage.out -covermode=atomic $(TEST_PACKAGES)
	$(GO) tool cover -html=$(COVERAGE_DIR)/coverage.out -o $(COVERAGE_DIR)/coverage.html
	$(GO) tool cover -func=$(COVERAGE_DIR)/coverage.out | tail -1
	@echo "$(COLOR_GREEN)Coverage report generated: $(COVERAGE_DIR)/coverage.html$(COLOR_RESET)"

# Reads the profile `make test` (or `make test-coverage`) wrote; it runs no test
# itself. `mise run check-coverage` runs `test` first. A narrowed TEST_PACKAGES is
# refused: that run's profile holds only part of the packages the gate is about.
.PHONY: check-coverage
check-coverage: ## Check the last test run's coverage profile against CI's thresholds
	@if [ "$(TEST_PACKAGES)" != "./..." ]; then \
		echo "check-coverage needs every package; TEST_PACKAGES is $(TEST_PACKAGES)"; \
		exit 1; \
	fi
	bash scripts/check-coverage-test.sh
	bash scripts/check-coverage.sh $(COVERAGE_DIR)/coverage.out

.PHONY: test-benchmark
test-benchmark: ## Run benchmark tests
	@echo "$(COLOR_YELLOW)Running benchmarks...$(COLOR_RESET)"
	$(GO) test -bench=. -benchmem -run=^$$ -timeout 5m $(TEST_PACKAGES)
	@echo "$(COLOR_GREEN)Benchmarks completed$(COLOR_RESET)"

.PHONY: test-integration
test-integration: ## Run integration tests
	@echo "$(COLOR_YELLOW)Running integration tests...$(COLOR_RESET)"
	$(GO) test -tags=integration -timeout 5m $(TEST_PACKAGES)

.PHONY: test-fuzz
test-fuzz: ## Run fuzz tests for patch parser
	@echo "$(COLOR_YELLOW)Running fuzz tests...$(COLOR_RESET)"
	$(GO) test -fuzz=Fuzz -fuzztime=30s ./pkg/patch/...
	@echo "$(COLOR_GREEN)Fuzz tests completed$(COLOR_RESET)"

$(COVERAGE_DIR):
	@mkdir -p $(COVERAGE_DIR)

# =============================================================================
# Code Quality
# =============================================================================

.PHONY: lint
lint: ## Run linters with golangci-lint
	@echo "$(COLOR_YELLOW)Running linting...$(COLOR_RESET)"
	@installed="$$(PATH="$$(go env GOPATH)/bin:$$PATH" golangci-lint --version 2>/dev/null | sed -n 's/.*version \([0-9.]*\).*/\1/p')"; \
	pinned="$(GOLANGCI_LINT_VERSION:v%=%)"; \
	if [ "$$installed" != "$$pinned" ]; then \
		echo "$(COLOR_RED)golangci-lint missing or version mismatch (found: $${installed:-none}, want: $$pinned). Installing $(GOLANGCI_LINT_VERSION)...$(COLOR_RESET)"; \
		tmp="$$(mktemp)"; \
		curl -sSfL https://golangci-lint.run/install.sh -o "$$tmp" && sh "$$tmp" -b $$(go env GOPATH)/bin $(GOLANGCI_LINT_VERSION); rc=$$?; rm -f "$$tmp"; \
		[ $$rc -eq 0 ] || { echo "$(COLOR_RED)golangci-lint install failed$(COLOR_RESET)"; exit 1; }; \
	fi
	@PATH="$$(go env GOPATH)/bin:$$PATH" golangci-lint --version
	@PATH="$$(go env GOPATH)/bin:$$PATH" golangci-lint run --timeout=10m $(LINT_FLAGS) ./...
	@echo "$(COLOR_GREEN)Linting passed$(COLOR_RESET)"

.PHONY: lint-fast
lint-fast: ## Run fast linters only (no type analysis)
	@echo "$(COLOR_YELLOW)Running fast linting...$(COLOR_RESET)"
	@PATH="$$PATH:$$(go env GOPATH)/bin" golangci-lint run --fast-only $(LINT_FLAGS) ./...
	@echo "$(COLOR_GREEN)Fast linting passed$(COLOR_RESET)"

.PHONY: fmt
fmt: ## Format Go code
	@echo "$(COLOR_YELLOW)Formatting Go code...$(COLOR_RESET)"
	$(GO) fmt ./...
	@if command -v goimports >/dev/null 2>&1; then \
		goimports -w .; \
	else \
		PATH="$$(go env GOPATH)/bin:$$PATH" goimports -w . || echo "$(COLOR_RED)goimports not found, run 'make tools' to install$(COLOR_RESET)"; \
	fi
	@echo "$(COLOR_GREEN)Code formatted$(COLOR_RESET)"

.PHONY: vet
vet: ## Run go vet
	@echo "$(COLOR_YELLOW)Running go vet...$(COLOR_RESET)"
	$(GO) vet ./...
	@echo "$(COLOR_GREEN)Go vet completed$(COLOR_RESET)"

.PHONY: tidy
tidy: ## Tidy up go modules
	@echo "$(COLOR_YELLOW)Tidying modules...$(COLOR_RESET)"
	$(GO) mod tidy
	@echo "$(COLOR_GREEN)Modules tidied$(COLOR_RESET)"

.PHONY: vuln
vuln: ## Run vulnerability check with govulncheck
	@echo "$(COLOR_YELLOW)Running vulnerability check...$(COLOR_RESET)"
	@if ! command -v govulncheck >/dev/null 2>&1; then \
		echo "$(COLOR_YELLOW)Installing govulncheck...$(COLOR_RESET)"; \
		$(GO) install golang.org/x/vuln/cmd/govulncheck@latest; \
	fi
	@PATH="$$(go env GOPATH)/bin:$$PATH" govulncheck ./...
	@echo "$(COLOR_GREEN)Vulnerability check completed$(COLOR_RESET)"

# =============================================================================
# Development Utilities
# =============================================================================

.PHONY: tools
tools: ## Install development tools
	@echo "$(COLOR_YELLOW)Installing development tools...$(COLOR_RESET)"
	@if ! command -v golangci-lint >/dev/null 2>&1; then \
		tmp="$$(mktemp)"; \
		curl -sSfL https://golangci-lint.run/install.sh -o "$$tmp" && sh "$$tmp" -b $$(go env GOPATH)/bin $(GOLANGCI_LINT_VERSION); rc=$$?; rm -f "$$tmp"; \
		[ $$rc -eq 0 ] || { echo "golangci-lint install failed"; exit 1; }; \
		echo "Installed golangci-lint $(GOLANGCI_LINT_VERSION)"; \
	fi
	@if ! command -v goimports >/dev/null 2>&1; then \
		$(GO) install golang.org/x/tools/cmd/goimports@latest; \
		echo "Installed goimports"; \
	fi
	@if ! command -v govulncheck >/dev/null 2>&1; then \
		$(GO) install golang.org/x/vuln/cmd/govulncheck@latest; \
		echo "Installed govulncheck"; \
	fi
	@echo "$(COLOR_GREEN)Development tools installed$(COLOR_RESET)"

.PHONY: sync-go-version
sync-go-version: ## Sync Go version from mise.toml to all files
	sh scripts/sync-go-version.sh
	./scripts/sync-versions.sh generate

.PHONY: check-go-version
check-go-version: ## Verify Go version consistency across all files
	@echo "$(COLOR_YELLOW)Checking Go version consistency...$(COLOR_RESET)"
	@if [ ! -f mise.toml ]; then \
		echo "$(COLOR_RED)Error: mise.toml not found$(COLOR_RESET)"; \
		exit 1; \
	fi
	@GO_VER=$$(grep '^go = ' mise.toml | cut -d'"' -f2); \
	if [ -z "$$GO_VER" ]; then \
		echo "$(COLOR_RED)Error: Could not extract Go version from mise.toml$(COLOR_RESET)"; \
		exit 1; \
	fi; \
	echo "Expected Go version: $$GO_VER"; \
	ERRORS=0; \
	for file in .github/workflows/*.yml .github/workflows/*.yaml; do \
		if [ -f "$$file" ]; then \
			if grep -qE '^\s*GO_VERSION:' "$$file"; then \
				FILE_VER=$$(grep -E '^\s*GO_VERSION:' "$$file" | head -1 | cut -d"'" -f2); \
				if [ "$$FILE_VER" != "$$GO_VER" ]; then \
					echo "$(COLOR_RED)✗ $$file has GO_VERSION: $$FILE_VER (expected $$GO_VER)$(COLOR_RESET)"; \
					ERRORS=$$((ERRORS + 1)); \
				else \
					echo "$(COLOR_GREEN)✓ $$file$(COLOR_RESET)"; \
				fi; \
			fi; \
			if grep -q "go-version:" "$$file"; then \
				FILE_VER=$$(grep "go-version:" "$$file" | grep -v "{{" | head -1 | sed "s/.*go-version: '\([^']*\)'.*/\1/"); \
				if [ -n "$$FILE_VER" ] && [ "$$FILE_VER" != "$$GO_VER" ]; then \
					echo "$(COLOR_RED)✗ $$file has go-version: $$FILE_VER (expected $$GO_VER)$(COLOR_RESET)"; \
					ERRORS=$$((ERRORS + 1)); \
				fi; \
			fi; \
		fi; \
	done; \
	GOMOD_VER=$$(sed -n '3p' go.mod | awk '{print $$2}'); \
	if [ "$$GOMOD_VER" != "$$GO_VER" ]; then \
		echo "$(COLOR_RED)✗ go.mod has go $$GOMOD_VER (expected $$GO_VER)$(COLOR_RESET)"; \
		ERRORS=$$((ERRORS + 1)); \
	else \
		echo "$(COLOR_GREEN)✓ go.mod$(COLOR_RESET)"; \
	fi; \
	if [ -f docs/github-workflows.md ]; then \
		DOC_VERS=$$(grep -o "Go Version: \`[^\`]*\`" docs/github-workflows.md | grep -o "[0-9][^\`]*" | sort -u); \
		for DOC_VER in $$DOC_VERS; do \
			if [ "$$DOC_VER" != "$$GO_VER" ]; then \
				echo "$(COLOR_RED)✗ docs/github-workflows.md has Go Version: $$DOC_VER (expected $$GO_VER)$(COLOR_RESET)"; \
				ERRORS=$$((ERRORS + 1)); \
				break; \
			fi; \
		done; \
		if [ $$ERRORS -eq 0 ] || [ -z "$$DOC_VERS" ]; then \
			echo "$(COLOR_GREEN)✓ docs/github-workflows.md$(COLOR_RESET)"; \
		fi; \
	fi; \
	if [ $$ERRORS -eq 0 ]; then \
		echo "$(COLOR_GREEN)All files have consistent Go version $$GO_VER$(COLOR_RESET)"; \
	else \
		echo "$(COLOR_RED)Found $$ERRORS version mismatches. Run 'make sync-go-version' to fix.$(COLOR_RESET)"; \
		exit 1; \
	fi

.PHONY: check-tool-versions
check-tool-versions: ## Verify golangci-lint pin parity (Makefile/ci.yml/docs) against mise.toml
	sh scripts/check-tool-versions.sh

.PHONY: check-consumer
check-consumer: ## Build a module that imports kure and check its graph (go-kure/kure#1316)
	sh scripts/check-consumer.sh

.PHONY: sync-tool-versions
sync-tool-versions: ## Sync golangci-lint pins (Makefile/ci.yml/docs) from mise.toml
	sh scripts/sync-tool-versions.sh

.PHONY: check-govulncheck-docs
check-govulncheck-docs: ## Verify govulncheck version parity (docs/github-workflows.md) against ci.yml
	sh scripts/check-govulncheck-docs.sh

.PHONY: sync-govulncheck-docs
sync-govulncheck-docs: ## Sync govulncheck doc mentions (docs/github-workflows.md) from ci.yml
	sh scripts/sync-govulncheck-docs.sh

.PHONY: gen-builders
gen-builders: ## Regenerate the per-kind constructor wrappers under pkg/kubernetes from the scheme
	./scripts/gen-builders.sh generate

.PHONY: check-builders
check-builders: ## Fail if the generated constructor wrappers under pkg/kubernetes are stale
	./scripts/gen-builders.sh check

.PHONY: check-docs
check-docs: ## Run the offline checks of CI's docs-build job (API references, site self-links, doc examples)
	bash scripts/check-doc-api-refs.sh --self-test
	bash scripts/check-doc-api-refs.sh
	bash scripts/check-site-self-links.sh --self-test
	bash scripts/check-site-self-links.sh
	bash scripts/gen-doc-examples.sh --self-test
	bash scripts/gen-doc-examples.sh --check

.PHONY: versions-test
versions-test: ## Run sync-versions.sh guard tests (hermetic, no network)
	@echo "$(COLOR_YELLOW)Running sync-versions.sh guard tests...$(COLOR_RESET)"
	@bash scripts/test/run-tests.sh
	@echo "$(COLOR_GREEN)Guard tests passed$(COLOR_RESET)"

# =============================================================================
# Development Environment
# =============================================================================

.PHONY: dev
dev: tools ## Set up development environment (mise, deps, git hooks)
	@echo "$(COLOR_YELLOW)Setting up mise...$(COLOR_RESET)"
	@if ! command -v mise >/dev/null 2>&1; then \
		echo "$(COLOR_RED)Warning: mise is not installed$(COLOR_RESET)"; \
		echo "Install mise from: https://mise.jdx.dev/getting-started.html"; \
	else \
		mise trust 2>/dev/null || true; \
		mise install; \
		echo "$(COLOR_GREEN)mise configured$(COLOR_RESET)"; \
	fi
	@$(MAKE) check-go-version
	@$(MAKE) deps
	@echo "$(COLOR_YELLOW)Installing pre-commit hook...$(COLOR_RESET)"
	@echo '#!/bin/bash' > .git/hooks/pre-commit
	@echo 'if command -v mise >/dev/null 2>&1; then' >> .git/hooks/pre-commit
	@echo '  mise exec -- make precommit' >> .git/hooks/pre-commit
	@echo 'else' >> .git/hooks/pre-commit
	@echo '  make precommit' >> .git/hooks/pre-commit
	@echo 'fi' >> .git/hooks/pre-commit
	@chmod +x .git/hooks/pre-commit
	@echo "$(COLOR_GREEN)Development environment ready$(COLOR_RESET)"

# =============================================================================
# CI/CD
# =============================================================================

.PHONY: check
check: lint vet test-short check-tool-versions check-govulncheck-docs check-builders ## Quick code quality check (lint, vet, short tests, tool pins, generated builders)

.PHONY: precommit
precommit: fmt tidy lint test check-tool-versions check-govulncheck-docs versions-test check-builders check-docs ## Run fast pre-commit checks (fmt, tidy, lint, test, tool pins, versions guard, generated builders, offline docs checks)

.PHONY: ci
ci: deps fmt tidy lint vet test test-race test-coverage test-integration vuln check-tool-versions check-govulncheck-docs versions-test check-builders check-docs ## Run comprehensive CI pipeline

# =============================================================================
# Cleanup
# =============================================================================

.PHONY: clean
clean: ## Clean build artifacts and caches
	@echo "$(COLOR_YELLOW)Cleaning build artifacts...$(COLOR_RESET)"
	rm -rf $(BUILD_DIR) $(OUTPUT_DIR) $(COVERAGE_DIR)
	$(GO) clean -cache -testcache -modcache
	@echo "$(COLOR_GREEN)Cleanup completed$(COLOR_RESET)"

# =============================================================================
# Changelog
# =============================================================================

# No target writes CHANGELOG.md: the shared Release workflow's release script
# prepends each release's section and published sections are never
# regenerated (go-kure/kure#774). Releasing: docs/releasing.md.
.PHONY: changelog-preview
changelog-preview: ## Preview unreleased changelog entries
	@echo "$(COLOR_YELLOW)Previewing unreleased changes...$(COLOR_RESET)"
	git cliff --unreleased

# =============================================================================
# Default target
# =============================================================================

.DEFAULT_GOAL := help