# CLI Commands

This page documents the binmate command-line interface. Running binmate with no
arguments launches the [interactive TUI](/guide/interface).

## Global options

| Flag                | Description                                              |
| ------------------- | -------------------------------------------------------- |
| `--config`, `-c`    | Use a specific configuration file for this invocation.   |
| `--log-level`, `-l` | Control application logging verbosity.                   |
| `--version`, `-v`   | Show the binmate version when used without a subcommand. |

The persistent `--config` and `--log-level` options can be used with subcommands.

## `binmate add`

Register a binary from a GitHub release URL or from the configuration.

Adding a binary does not install it.

```bash
# Add from URL
binmate add https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz

# Add from a URL flag
binmate add --url https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz

# Add from config
binmate add gh
```

| Flag                    | Description                                                          |
| ----------------------- | -------------------------------------------------------------------- |
| `--url`, `-u`           | GitHub release URL for the binary.                                   |
| `--authenticated`, `-a` | Use GitHub token authentication, including for private repositories. |

## `binmate check`

Check for a newer release without installing it. Specify exactly one of `--binary` or
`--all`.

```bash
# Check one binary
binmate check --binary gh

# Check all registered binaries
binmate check --all
```

| Flag             | Description                    |
| ---------------- | ------------------------------ |
| `--binary`, `-b` | Binary ID to check.            |
| `--all`, `-a`    | Check every registered binary. |

## `binmate config`

Display the current configuration.

```bash
# Human-readable output
binmate config

# JSON output
binmate config --json
```

| Flag     | Description                        |
| -------- | ---------------------------------- |
| `--json` | Display the configuration as JSON. |

## `binmate import`

Import an existing binary from the filesystem. The command copies the binary to a
managed location unless `--keep-location` is supplied. Provide either `--name` or
`--url`.

```bash
# Import a local binary
binmate import /usr/local/bin/gh --name gh

# Keep the binary in its original location
binmate import /usr/local/bin/gh --name gh --keep-location

# Associate the binary with a GitHub release
binmate import /usr/local/bin/gh \
  --url https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz
```

| Flag                    | Description                                                    |
| ----------------------- | -------------------------------------------------------------- |
| `--name`, `-n`          | Name for the imported binary.                                  |
| `--version`, `-v`       | Version string; otherwise extracted from the URL or generated. |
| `--url`, `-u`           | GitHub release URL used to enable future installs and updates. |
| `--authenticated`, `-a` | Use GitHub token authentication for private repositories.      |
| `--keep-location`, `-k` | Keep the binary at its original path instead of copying it.    |

## `binmate list`

**Alias**: `ls`

List all registered binaries.

```bash
binmate list

# Equivalent alias
binmate ls
```

## `binmate install`

**Alias**: `i`

Install a version of a binary.

```bash
# Install a specific version
binmate install --binary gh --version v2.30.0

# Install the latest version
binmate install --binary gh
```

| Flag              | Description                               |
| ----------------- | ----------------------------------------- |
| `--binary`, `-b`  | Binary ID to install. **Required**.       |
| `--version`, `-v` | Version to install. Defaults to `latest`. |

## `binmate remove`

**Aliases**: `rm` and `delete`

Remove a binary and its database records. By default, physical files and symlinks are left in place.

```bash
# Remove database records only
binmate remove --binary gh

# Also remove physical files and symlinks
binmate remove --binary gh --files
```

| Flag             | Description                                        |
| ---------------- | -------------------------------------------------- |
| `--binary`, `-b` | Binary ID to remove. **Required**.                 |
| `--files`, `-f`  | Remove physical binary files and symlinks as well. |

## `binmate switch`

Switch the active symlink to an already installed version. Both flags are required.

```bash
binmate switch --binary gh --version v2.29.0
```

| Flag              | Description                                  |
| ----------------- | -------------------------------------------- |
| `--binary`, `-b`  | Binary ID. **Required**.                     |
| `--version`, `-v` | Installed version to activate. **Required**. |

## `binmate sync`

Sync configured binaries with the database.

```bash
binmate sync
```

## `binmate update`

Install the latest version of one binary or every registered binary. Specify exactly
one of `--binary` or `--all`.

```bash
# Update one binary
binmate update --binary gh

# Install or update every registered binary
binmate update --all
```

Despite its name, `update` can be used as a shorthand for installing the latest version for any registered binary, even if there is no existing installation.

| Flag             | Description                                |
| ---------------- | ------------------------------------------ |
| `--binary`, `-b` | Binary ID to update.                       |
| `--all`, `-a`    | Install or update every registered binary. |

## `binmate versions`

List every installed version of a binary. Also highlights the active version.

```bash
binmate versions --binary gh
```

| Flag             | Description                         |
| ---------------- | ----------------------------------- |
| `--binary`, `-b` | Binary ID to inspect. **Required**. |

## `binmate version`

**Alias**: `v`

Show version and build information.

```bash
# Show the current version
binmate --version
binmate version

# Show detailed build metadata
binmate version --verbose
```

| Flag              | Description                   |
| ----------------- | ----------------------------- |
| `--verbose`, `-V` | Show detailed build metadata. |
