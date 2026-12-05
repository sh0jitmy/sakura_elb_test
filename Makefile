# Makefile for Sakura Cloud Enhanced Load Balancer (ProxyLB) API Test Project

.PHONY: help check install install-agents install-all self-eval fmt lint tidy vulncheck test testacc testacc-fake build run cleanup-elb release-check release-snapshot license-check license-add publish-pr ai-pr workflow-check clean

help:
	@echo "Available commands:"
	@echo "  Development & Testing:"
	@echo "    fmt              Format Go source files and auto-fix lint issues"
	@echo "    lint             Run golangci-lint static analysis"
	@echo "    tidy             Run go mod tidy"
	@echo "    vulncheck        Run govulncheck vulnerability scanner"
	@echo "    test             Run unit tests with race detector and coverage check (>=80%)"
	@echo "    testacc          Run real Sakura Cloud ELB API acceptance tests (requires TESTACC=1 & auth)"
	@echo "    testacc-fake     Smoke-test acceptance suite locally using sacloud-sdk-go fake driver"
	@echo "    build            Build CLI binary to bin/sakura-elb-test"
	@echo "    run              Run CLI ELB API test suite against real Sakura Cloud API"
	@echo "    cleanup-elb      Dry-run scan for leftover test ELB resources"
	@echo "  Release & Governance:"
	@echo "    release-check    Validate GoReleaser configuration"
	@echo "    release-snapshot Run GoReleaser snapshot build"
	@echo "    license-check    Verify license & author headers in Go files"
	@echo "    license-add      Automatically add license headers to Go files"
	@echo "    workflow-check   Validate GitHub Actions workflow YAML syntax"
	@echo "    publish-pr       Verify formatting/lints/tests, push to origin, and create GitHub PR"
	@echo "    ai-pr            Trigger AI agent to draft a GitHub PR in Japanese"
	@echo "  Custom Skills Management:"
	@echo "    check            Validate custom skill frontmatter and syntax"
	@echo "    install          Install custom skills globally to ~/.claude/skills/"
	@echo "    install-agents   Install/Sync custom skills to .agents/skills/ (Antigravity)"
	@echo "    install-all      Install custom skills to both Claude and Antigravity"
	@echo "    self-eval        Run requirements self-evaluation and update checklist"
	@echo "  General:"
	@echo "    clean            Clean up build artifacts and temporary files"

# --- Go Development & Testing ---

fmt:
	@echo "==> Formatting Go source files..."
	@go fmt ./...
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run --fix ./...; \
	fi

lint:
	@echo "==> Running golangci-lint..."
	@golangci-lint run ./...

tidy:
	@echo "==> Tidying Go modules..."
	@go mod tidy

vulncheck:
	@echo "==> Running govulncheck..."
	@go run golang.org/x/vuln/cmd/govulncheck@latest ./...

test:
	@bash scripts/check_coverage.sh

testacc:
	@echo "==> Running Sakura Cloud Enhanced Load Balancer real API acceptance tests..."
	@TESTACC=1 go test -v -race -timeout 15m ./tests/acceptance/...

testacc-fake:
	@echo "==> Running acceptance test suite against sacloud-sdk-go fake driver..."
	@TESTACC=1 ELB_TEST_USE_FAKE=1 go test -v -race ./tests/acceptance/...

build:
	@echo "==> Building sakura-elb-test binary..."
	@mkdir -p bin
	@go build -v -o bin/sakura-elb-test ./cmd/sakura-elb-test

run: build
	@echo "==> Running Sakura Cloud ELB API test suite via CLI..."
	@./bin/sakura-elb-test run

cleanup-elb: build
	@echo "==> Scanning leftover test ELB resources (dry-run)..."
	@./bin/sakura-elb-test cleanup

# --- Release & Governance ---

release-check:
	@echo "==> Validating GoReleaser configuration..."
	@if command -v goreleaser >/dev/null 2>&1; then \
		goreleaser check; \
	else \
		go run github.com/goreleaser/goreleaser/v2@latest check; \
	fi

release-snapshot:
	@echo "==> Building GoReleaser snapshot..."
	@if command -v goreleaser >/dev/null 2>&1; then \
		goreleaser release --snapshot --clean; \
	else \
		go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --clean; \
	fi

license-check:
	@echo "==> Checking Go source files license headers..."
	@python3 scripts/check_license.py --check

license-add:
	@echo "==> Adding license headers to Go source files..."
	@python3 scripts/check_license.py --add

publish-pr:
	@bash scripts/publish_pr.sh

ai-pr:
	@claude "github-pr-creator スキルを使用して、現在のブランチの変更とコミットログを分析し、pull_request_template.md に従って日本語のプルリクエストをドラフト（下書き）で作成してください。"

workflow-check:
	@echo "==> Validating GitHub Actions workflow files..."
	@if command -v actionlint >/dev/null 2>&1; then \
		actionlint; \
	else \
		echo "actionlint is not installed. Install with: brew install actionlint"; \
		echo "Falling back to YAML syntax check..."; \
		for f in .github/workflows/*.yml; do \
			python3 -c "import yaml; yaml.safe_load(open('$$f'))" && echo "  OK $$f" || echo "  NG $$f"; \
		done; \
	fi

# --- Custom Skills Management ---

check:
	@echo "==> Validating skill files format..."
	@python3 scripts/check_skills.py

install:
	@echo "==> Installing custom skills globally to ~/.claude/skills/..."
	@mkdir -p ~/.claude/skills/
	@cp -R .claude/skills/* ~/.claude/skills/
	@echo "Claude skills successfully installed!"

install-agents:
	@echo "==> Syncing custom skills to .agents/skills/ (Antigravity)..."
	@mkdir -p .agents/skills/
	@cp -R .claude/skills/* .agents/skills/
	@echo "Antigravity skills successfully synced!"

install-all: install install-agents
	@echo "All custom skills successfully installed for Claude and Antigravity!"

self-eval:
	@echo "==> Running self-evaluation..."
	@python3 scripts/self_eval.py

# --- General ---

clean:
	@echo "==> Cleaning up build artifacts..."
	@rm -rf bin/ dist/ coverage.out
	@go clean -testcache
