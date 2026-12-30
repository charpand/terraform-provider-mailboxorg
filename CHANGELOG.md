# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.3.0] - 2026-12-30

### Added
- `mailboxorg_domain_spf` data source that compares the SPF record of a domain with the one mailbox.org expects ([#54](https://github.com/charpand/terraform-provider-mailboxorg/issues/54))
- API method reference inventory and verification gaps (`design/api-research.md`, [#48](https://github.com/charpand/terraform-provider-mailboxorg/issues/48))
- Reads are retried after temporary failures, with exponential backoff and `Retry-After` support; `max_retries` and `max_retry_wait` set the limits. Changes are never retried ([#52](https://github.com/charpand/terraform-provider-mailboxorg/issues/52))
- Debug log line per API request, without parameters or credentials
- Error 218 names the DNS TXT record to create
- Provider and client: API key authentication with `api_key` or `MAILBOXORG_API_KEY`, needed for accounts with two-factor authentication ([#51](https://github.com/charpand/terraform-provider-mailboxorg/issues/51))
- Terraform and OpenTofu compatibility: CI runs the tests on Terraform 1.10, 1.11, 1.16 and 1.17 and OpenTofu 1.10 to 1.13; `./scripts/test-compat` does the same for one version, and OpenTofu is pinned in `mise.toml`
- The write-only design for passwords (`design/write-only-secrets.md`), with tests of the state and saved plan files ([#49](https://github.com/charpand/terraform-provider-mailboxorg/issues/49))
- `./scripts/setup-hooks` installs a pre-commit hook (`scripts/pre-commit`) that formats, tidies `go.mod`, lints and scans the staged changes for secrets with `gitleaks`, so a leaked secret is caught before the push rather than by CI
- `.github/copilot-instructions.md` and `.github/agents/coding-agent.md` point GitHub Copilot and other coding agents to `CLAUDE.md`, as in `terraform-provider-openprovider`
- `CLAUDE.md` requires English for everything in the repository, including issues and pull requests
- Guides for authentication, secrets and state, and for API behaviour and limitations ([#62](https://github.com/charpand/terraform-provider-mailboxorg/issues/62))
- Guides for the architecture and for Terraform and OpenTofu compatibility ([#62](https://github.com/charpand/terraform-provider-mailboxorg/issues/62))

### Removed
- Snyk is no longer used for scanning; `govulncheck`, `trivy`, `grype` and CodeQL remain ([#69](https://github.com/charpand/terraform-provider-mailboxorg/issues/69))

### Fixed
- Client: HTTP redirects are no longer followed; they would send the credentials again and could replay a mutation
- Provider: a `timeout` attribute of zero or less is now rejected instead of replaced by the default
- Docs: the provider index page described the OpenProvider provider; it now describes mailbox.org and its authentication ([#50](https://github.com/charpand/terraform-provider-mailboxorg/issues/50))
- Client: a mutation that was sent but got no usable answer (non-JSON body, HTTP error status without a JSON-RPC error, neither result nor error, result of an unexpected type) now reports an unknown outcome instead of a plain transport or decode error ([#36](https://github.com/charpand/terraform-provider-mailboxorg/issues/36))
- Client: a mutation that fails with an invalid session (error 253) drops that session, so the next call logs in again; the mutation is still not resent ([#37](https://github.com/charpand/terraform-provider-mailboxorg/issues/37))
- Docs tooling: `goldmark` is upgraded to 1.7.17 for GO-2026-5320; it is used to generate the documentation ([#69](https://github.com/charpand/terraform-provider-mailboxorg/issues/69))

### Changed
- CONTRIBUTING: the title names this provider and the code of conduct is linked ([#62](https://github.com/charpand/terraform-provider-mailboxorg/issues/62))
- README: the status line no longer names 0.1.0 as the only release and links to the changelog instead
- Renovate: `renovate.json` now extends `config:best-practices` (digest pinning) and automerges minor and patch updates for GitHub Actions, Go modules, Terraform and mise, grouped by ecosystem; it was an empty config before, and it requests reviews from the `maintainers` team. The rules match `terraform-provider-openprovider`

## [0.2.2] - 2026-11-17

### Fixed
- Release: `SHA256SUMS` lists only the archives and the registry manifest, not the SBOMs. In v0.2.1 it listed the `.cdx.json` files too, and the Terraform Registry rejected the release with `missing files in request body`; the SBOMs are still attached to the release

## [0.2.1] - 2026-11-02

### Added
- CI: a `Security` workflow (`security.yml`) for the scanning, on pushes, pull requests and daily; it runs `zizmor` (static analysis of the workflows), `govulncheck` (reachable Go vulnerabilities), CodeQL (Go and workflows), `gitleaks` (secrets in the full history; pinned in `mise.toml`) and, on pull requests, dependency review
- CI: `harden-runner` in audit mode records the network egress of the `ci.yml` and `security.yml` jobs, and the lint job runs `go mod verify`
- Releases attest signed SLSA build provenance for every archive (`gh attestation verify`); `SECURITY.md` documents how to verify a release and offers private vulnerability reporting on GitHub
- CI: OpenSSF Scorecard (`scorecard.yml`), weekly and on pushes to `main`, with a badge in the README

### Changed
- CI installs Go, golangci-lint, Terraform and Node through `jdx/mise-action` at the versions in `mise.toml` and `mise.lock`, so CI uses the same tools as a local checkout; before, the lint job had no golangci-lint and `./scripts/lint` fell back to `go vet`
- CI: `jdx/mise-action` no longer caches, so a cache written by an earlier run cannot influence a release build
- CI: the SBOM scans (`sbom`, `trivy`, `grype`) moved from `ci.yml` to `security.yml`, so they also run daily
- CI: the release job runs in the `release` environment
- CI checks that `go.mod` and `go.sum` are tidy (`go mod tidy -diff`) and that `./scripts/docs` leaves no new or changed files in `docs/` or `templates/`; the test job no longer runs `go mod tidy`
- CI uses one concurrency group per ref: a newer push cancels a pull request's older run, while runs on `main` and on tags always complete; checkouts do not keep the token, and GoReleaser stays on v2

### Removed
- The `snyk` CI job; Snyk scans pull requests and `main` through the Snyk GitHub App (`security/snyk` and `code/snyk` statuses), so `SNYK_TOKEN` is no longer used

## [0.2.0] - 2026-10-17

### Added
- `mailboxorg_domains` data source backed by `domain.list`
- `mailboxorg_mail` data source backed by `mail.get` (password and postal address data are not exposed)
- `mailboxorg_mails` data source backed by `mail.list`, reading every page
- Documented that `mailboxorg_mails` `query` is scoped to the login (empty for a reseller login)
- API error messages now include the API's detail text when it sends one

## [0.1.0] - 2026-10-17

### Added
- Provider configuration through `username`, `password`, `base_url` and `timeout`, or the matching `MAILBOXORG_*` environment variables
- `mailboxorg_domain` data source backed by `domain.get`
- JSON-RPC client with a lazily created, shared session that is renewed once when the API reports it invalid, for read calls only

### Changed
- `mailboxorg_domain` reports API error 8 as "Domain not found or not manageable", since the API does not distinguish a missing domain from one the account may not manage
- Documented that `mailboxorg_domain` requires an API user that manages the domain
- Documented using several logins in one state with provider aliases
