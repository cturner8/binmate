# Agent Instructions for binmate

binmate is a cross-platform Go application for installing, updating, importing, and
switching command-line binaries from GitHub releases. It exposes both Cobra commands and
a Bubble Tea TUI over the same core and persistence layers.

## Workflow

- Use the GitHub MCP whenever available for GitHub related operations. 

## Build and validation commands

Run Go commands from the repository root. The required Go version is defined by `go.mod`.

```bash
# Development build/run; keep verification binaries outside the repository
go run . [args]
go build -o /tmp/binmate .

# Unit tests
go test ./...

# One named test in one package
go test ./internal/core/install -run '^TestInstallBinaryInstallsDownloadedArchive$'

# CI-equivalent race and coverage run
CGO_ENABLED=1 go test -v -race -coverprofile=coverage.out ./...
scripts/check-coverage.sh coverage.out
```

The coverage script defaults to a 90% overall minimum and reruns coverage for the
highest-risk provider, installation, version, and configuration packages. There is no
separate lint configuration; format changed Go files with `gofmt -w <files>`.

The release build uses GoReleaser with `CGO_ENABLED=0`; release metadata is linked into
`main.version`, `main.commit`, and `main.date`.

Documentation is a VitePress site managed by Bun:

```bash
cd docs
bun install --frozen-lockfile
bun run dev
bun run build
bun run preview
```

The end-to-end scripts exercise a published binmate release and require network access:
`./e2e-test.sh --version <version>` on Unix or
`.\e2e-test.ps1 -Version <version>` on Windows.

## Architecture and control flow

- `main.go` supplies build metadata and calls `cmd.Execute()`. `cmd/main.go` owns the
  Cobra root command, reads configuration, configures logging, initialises and migrates
  SQLite, and injects the resulting `config.Config` and `repository.Service` through the
  package-level variables used by each `internal/cli` command. Preserve this lifecycle:
  the database is opened in `PersistentPreRun` and closed in `PersistentPostRun`.
- The root command synchronises configuration and starts the TUI. Scriptable commands
  live under `internal/cli`; their command-level code parses flags, records operation
  logs where applicable, and delegates filesystem/provider work to `internal/core`.
- `internal/core` contains the shared application operations. In particular,
  `internal/core/binary` manages add/import/remove, `install.InstallBinary` owns the
  download/extract/install pipeline, and `core/version` manages active versions.
  Keep CLI and TUI behaviour on these shared paths instead of duplicating business logic.
- `internal/providers/github` is the only provider implementation. It resolves optional
  authentication, fetches a release, filters assets for the current OS/architecture,
  downloads through the GitHub API, and returns provider data to the core layer.
- `internal/database/repository.Service` groups one repository per persisted entity.
  Repository methods map `sql.ErrNoRows` to `database.ErrNotFound`; callers should test
  that sentinel rather than matching error text.
- The TUI follows Bubble Tea's Model/Update/View pattern. `model.go` owns view state,
  `messages.go` defines asynchronous result messages, `update.go` dispatches state and
  returns `tea.Cmd` values, and the `view_*.go` files render individual screens.
  Provider, database, and filesystem I/O should run in a `tea.Cmd` and return a typed
  message rather than block `Update`.

## State and installation invariants

- Configuration and SQLite serve different roles. Config entries are materialised into
  the `binaries` table, where `Source` is `config` or `manual`. A config sync updates
  changed config-managed rows and removes rows that disappeared from config; it must
  preserve manual/imported rows. Config defaults are merged before syncing, and a
  digest prevents unchanged database writes.
- User-facing binary identifiers are `database.Binary.UserID`. The numeric
  `database.Binary.ID` is the foreign-key key used by installations, versions,
  downloads, and repository queries. Do not interchange the two.
- A successful install coordinates three forms of state: the downloaded/extracted file,
  an `installations` row, and the active `versions` row plus symlink. The normal flow is:
  fetch release and asset, verify the supplied archive digest, extract to the versioned
  data directory, hash the extracted executable, create/update the active symlink, and
  persist installation/version metadata. Re-installing an existing version must still
  reactivate it. Switch and remove operations must keep filesystem and database state
  consistent.
- Supported binary formats are currently `.tar.gz`, `.zip`, and `raw`. Asset filtering
  otherwise depends on `GOOS`/`GOARCH` aliases and can be replaced by `assetRegex`.
  Download authentication uses the GitHub asset API rather than browser download URLs.
- SQLite migrations run automatically during initialisation. Schema-related changes must
  update `internal/database/schema.go` and the migration list, the model and repository
  scan/query columns, and migration tests together. All persisted timestamps are Unix
  seconds.

## Codebase-specific conventions

- Use UK English in documentation and user-facing text, including words such as
  "initialisation", "customisation", and "organisation".
- Format changed Go files and keep imports organised through `gofmt`.
- Adding a binary configuration field crosses several representations: the Viper struct
  in `internal/core/config`, `repository.ConfigBinary`, `database.Binary`, config merge/
  sync code, the digest calculation, repository SQL, the public JSON schema, and tests.
  Update all of these together.
- The public configuration schema is `docs/src/public/schema.json`, not a root-level
  schema file. Keep `config.json`, the schema, and the configuration reference docs
  aligned when changing configuration.
- Keep new public documentation under `docs/src`. Static assets and the published
  install scripts/schema belong under `docs/src/public`; do not edit generated
  `docs/.vitepress/dist` output.
- Core functions return wrapped errors to their callers. CLI commands add command
  context to those errors; TUI async commands return errors in their result messages.
- Tests must not depend on live GitHub credentials or a developer's filesystem. Use
  `internal/testutil.NewRepositoryService`, `t.TempDir`, and `t.Setenv` for isolated
  databases and platform directories. Use `testutil.RecordingTransport` or queued
  deterministic responses instead of live HTTP. Command tests set each package's
  injected `Config` and `DBService` globals explicitly.
- When changing install, extraction, switching, provider selection, config sync, or
  database state, cover both success and failure behaviour. The race-enabled suite and
  coverage gate are the primary CI checks for code changes.
