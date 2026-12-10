# AGENTS.md

Guidance for AI coding agents working in this repository. Humans should also read
[README.md](README.md) and [CONTRIBUTING.md](CONTRIBUTING.md).

## Overview

Monaco (Dynatrace Configuration as Code) is a CLI to deploy, download, delete and manage
Dynatrace configuration across environments and accounts.

- Module: `github.com/dynatrace/dynatrace-configuration-as-code/v2`
- Entry point: `cmd/monaco/main.go`; the Go version is pinned in `go.mod`, do not change it unless asked.

## Repository Layout

```
cmd/monaco/          CLI commands (deploy, download, delete, purge, generate, account, ...)
pkg/api/             classic Config API definitions
pkg/client/          HTTP clients for Dynatrace APIs (clientset, dtclient, ...)
pkg/config/          configuration model and templating
pkg/deploy/          deployment logic
pkg/download/        download logic
pkg/delete/          delete logic
pkg/graph/           dependency graph between configurations
pkg/manifest/        manifest loading
pkg/project/         project loading
pkg/account/         account management
pkg/oauth2/          OAuth2 handling
internal/            internal helpers, not importable from outside the module
test/                integration and end-to-end tests (tag-gated)
tools/               format/license-header scripts used by `make lint`
```

## Common Commands

```sh
go build ./cmd/monaco                              # build the binary
make mocks                                         # generate mocks (go generate ./...)
make format                                        # gofmt -w .
make lint                                          # format and license header checks
go vet -tags '!unit' ./...                         # static checks
go test -tags=unit -race ./...                     # unit tests
make test-package pkg=<package>                    # tests for one package under pkg/
make compile                                       # compile all sources and tests for all tags
```

Mocks are generated, not committed: run `make mocks` after a fresh checkout or after changing
an interface that has a `//go:generate` directive. On Windows, `make` may be unavailable;
run the underlying `go` commands directly.

## Testing

Every test file begins with a build tag, so a plain `go test ./...` compiles but runs nothing.

- Always put the right `//go:build` tag on new test files.

| Tag                   | Use for                                                   |
|-----------------------|-----------------------------------------------------------|
| `unit`                | tests without external dependencies (default for new code) |
| `integration`         | tests against live Dynatrace environments (`test/`)       |
| `account_integration` | account management tests against a live account           |
| `download_restore`    | download/restore round-trip tests                         |
| `nightly`             | long-running nightly tests                                |

- Integration tests need real environments and credentials. Do not run them unless the user has
  provided credentials and asked for it. Run them with `-p 1`.
- Use `testify`: `require` for preconditions after which continuing makes no sense, `assert` for
  result checks.
- Keep tests OS-independent: build paths with `filepath.Join` or `os.PathSeparator`, never hardcode `/` or `\`.
- Prefer table-driven tests and small, focused test cases.

## Code Conventions

- Go, formatted with `gofmt`; keep imports grouped (stdlib, third party, module).
- Every Go file needs the license header; `make lint` checks it, `make add-license-headers` adds it.
- Follow the linters configured in `.golangci.yaml` (for example `errorlint`, `gocognit` with max complexity 25, `gosec`).
- Return errors instead of panicking; wrap them with `%w`.
- Use the existing logging in `internal/log`.
- Never log or print tokens or other secrets.
- Keep changes minimal and focused; do not refactor unrelated code.
- Do not add dependencies without a clear need; run `go mod tidy` after changing imports.

## Comments

- Comment the *why* (constraints, API quirks, non-obvious decisions), not what the code does.
- Do not add comments that restate the code, narrate a change, or reference a task or PR.
- Write comments in English, as full sentences; keep them short.
- Remove stale comments when changing the code they describe; never leave commented-out code.
- Do not add comments to generated files.

## Git and PR Guidelines

- Branch names: `feature/{description}` or `bugfix/{description}`; an issue reference is optional.
- Commits follow [Conventional Commits](https://www.conventionalcommits.org/)
  (`feat`, `fix`, `refactor`, `test`, `ci`, `chore`, `docs`) with a good message; keep commits atomic.
- Rebase onto `main`; no merge commits.
- Commit messages and PR descriptions must not mention the AI model or tool used. Do not add
  `Co-Authored-By` trailers or "Generated with ..." lines referring to any AI tool, even if the tooling suggests them.
- Do not commit credentials, tokens, `.env` files, or internal data (internal URLs, tickets, customer or environment details).
- Only commit fake UUIDs (in test data and examples); never real object IDs from a Dynatrace environment.
- Do not commit AI tool configuration (settings, skills, local config); only this agent file is allowed.
- Do not push or open PRs unless asked.
