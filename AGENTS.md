# AGENTS.md - Antigravity Agent Guidelines

This document provides behavioral constraints, architectural conventions, and execution workflows for Google Antigravity and other AI coding agents working in `sakura_elb_test`.

## Repository Overview

`sakura_elb_test` (`github.com/sh0jitmy/sakura_elb_test`) is a Go API test suite and CLI runner for **Sakura Cloud Enhanced Load Balancer (ProxyLB)** built with `github.com/sacloud/sacloud-sdk-go`:
1. **Comprehensive ProxyLB API Test Runner (`internal/service`)**: Verifies CRUD + `ChangePlan`, detailed `UpdateSettings` (BindPorts, Servers, Rules, HealthCheck, SorryServer, StickySession, Gzip, BackendHttpKeepAlive, ProxyProtocol, Syslog, Timeout, OriginGuard, StrictRule), SSL certificate management (`SetCertificates`, `GetCertificates`, `DeleteCertificates`, optional `RenewLetsEncryptCert`), and status/monitoring APIs (`HealthStatus`, `MonitorConnection`).
2. **CLI & Orphan Resource Governance (`cmd/sakura-elb-test`)**: Provides `run`, `list`, `inspect`, and safe dry-run-by-default `cleanup` commands with structured JSON logging and sensitive-field redaction.
3. **Real API Acceptance Suite & Offline CI Tests (`tests/acceptance`, `internal/...`)**: Real Sakura Cloud API tests gated by `TESTACC=1` (`make testacc`), plus deterministic unit tests (`make test`, >=80% business logic coverage, `-race`, `goleak`) and fake-driver acceptance smoke tests (`make testacc-fake`).
4. **SSOT Version Management & Governance**: Version centrally defined in `internal/version/version.go`, Go version unified across GitHub Actions and `go.mod` via `go-version-file: 'go.mod'`, release automation via GoReleaser v2, zero-lint tolerance with `depguard`, and continuous documentation sync.

---

## Agent Behavioral Rules

1. **Custom Skills First**:
   - Relevant skills are located in `.agents/skills/` and `.claude/skills/` (38 skills, kept in sync via `make install-agents`).
   - Adhere to `golang-lint-governance`, `golang-e2e-testing`, `golang-modernize`, `golang-security-supplychain`, `architecture-fitness`, `docs-sync`, and `architecture-decision-review`.
2. **License Header Integrity**:
   - Every Go source file must contain the standard Apache-2.0 and `Author:` header.
   - Always verify with `make license-check` before concluding tasks.
3. **SSOT Principle**:
   - Never hardcode Go versions in GitHub Actions workflows; always use `go-version-file: 'go.mod'`.
   - Version injection must go through `internal/version.Version`.
4. **Security & Test Isolation**:
   - Never log or commit Sakura Cloud credentials (`SAKURA_ACCESS_TOKEN`, `SAKURA_ACCESS_TOKEN_SECRET`, `SAKURA_PRIVATE_KEY`) or TLS private keys.
   - Keep unit tests parallel-safe (`t.Parallel()`) and leak-free (`goleak.VerifyTestMain`).
5. **Requirements Compliance**:
   - After updating features or configurations, execute `make self-eval` and ensure 100% compliance in `REQUIREMENTS.md`.
6. **Continuous Documentation Sync (`docs-sync`)**:
   - Before concluding any code, configuration, Makefile, CI, or skill change, inspect `git status -s` / `git diff --name-only` and synchronize all affected docs (`README.md`, `docs/architecture.md`, `AGENTS.md`, `CLAUDE.md`, `REQUIREMENTS.md`).

---

## Standard Development & Testing Commands

```bash
# Formatting & Static Analysis
make fmt
make lint
make vulncheck

# Verification & Testing
make test            # Unit tests with -race and >=80% coverage check
make testacc-fake    # Acceptance suite smoke test using sacloud-sdk-go fake driver
make testacc         # Real Sakura Cloud ELB API acceptance tests (TESTACC=1 + auth)

# Build & CLI Execution
make build           # Build bin/sakura-elb-test
make run             # Run CLI ELB API test suite against Sakura Cloud
make cleanup-elb     # Dry-run scan for leftover test ELB resources

# Release & Governance
make release-check   # Validate GoReleaser v2 configuration
make license-check   # Verify license headers
make check           # Validate skill frontmatter
make workflow-check  # Validate GitHub Actions workflows
make self-eval       # Update REQUIREMENTS.md checklist & compliance score
```
