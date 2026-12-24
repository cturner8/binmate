# Testing

binmate uses standard Go tests for unit coverage and GitHub Actions for race detection and
coverage reporting.

## Running tests

Run the complete suite from the repository root:

```bash
go test ./...
```

Run the race-enabled coverage command used by continuous integration:

```bash
go test -race -coverprofile=coverage.out ./...
```

Check the overall coverage floor and report the key package results:

```bash
bash scripts/check-coverage.sh coverage.out
```

## Test isolation

Tests must remain deterministic and must not use live credentials or a developer's real
filesystem locations.

- Use `t.TempDir()` for files and databases.
- Use `t.Setenv()` to isolate `HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME`, and
  `LOCALAPPDATA`.
- Use `internal/testutil` for reusable database, entity, platform environment, command,
  archive, file, and HTTP fixtures.
- Return errors and explicit Bubble Tea messages from fake service boundaries.
- Do not make live GitHub API requests from unit tests.

## Coverage approach

Coverage is prioritised by risk rather than by testing trivial helpers. Changes that affect
providers, downloads, extraction, installation, version switching, configuration, or
database state should include success and failure cases. The current reporting command uses
a 90% overall minimum and also displays coverage for the highest-risk packages. New
shared setup should be added to `internal/testutil` when the same fixture concept is
used by multiple packages; package-specific state and assertions should remain with
the tests that use them.
