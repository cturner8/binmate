package testutil

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"

	"github.com/spf13/cobra"
)

// PlatformEnvironment contains isolated paths used by platform-dependent code.
type PlatformEnvironment struct {
	Root  string
	Home  string
	Data  string
	Cache string
}

// NewPlatformEnvironment isolates home, data, and cache locations for a test.
func NewPlatformEnvironment(t testing.TB) PlatformEnvironment {
	t.Helper()

	root := t.TempDir()
	environment := PlatformEnvironment{
		Root:  root,
		Home:  filepath.Join(root, "home"),
		Data:  filepath.Join(root, "data"),
		Cache: filepath.Join(root, "cache"),
	}
	for _, path := range []string{environment.Home, environment.Data, environment.Cache} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create test environment %q: %v", path, err)
		}
	}

	t.Setenv("HOME", environment.Home)
	t.Setenv("USERPROFILE", environment.Home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(environment.Home, ".config"))
	t.Setenv("XDG_DATA_HOME", environment.Data)
	t.Setenv("XDG_CACHE_HOME", environment.Cache)
	t.Setenv("LOCALAPPDATA", environment.Data)
	return environment
}

// ClearGitHubAuth removes all supported GitHub credential overrides.
func ClearGitHubAuth(t testing.TB) {
	t.Helper()

	for _, key := range []string{
		"BINMATE_GITHUB_ASKPASS",
		"GITHUB_ASKPASS",
		"BINMATE_GITHUB_TOKEN",
		"GITHUB_TOKEN",
	} {
		t.Setenv(key, "")
	}
}

// WriteFile writes a temporary file and returns its absolute path.
func WriteFile(t testing.TB, name string, content []byte, mode os.FileMode) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, mode); err != nil {
		t.Fatalf("write fixture %q: %v", path, err)
	}
	return path
}

// NewExecutable creates an executable temporary file.
func NewExecutable(t testing.TB, name string, content string) string {
	t.Helper()
	return WriteFile(t, name, []byte(content), 0o755)
}

// NewBinary creates a database binary with useful defaults and optional overrides.
func NewBinary(t testing.TB, service *repository.Service, configure func(*database.Binary)) *database.Binary {
	t.Helper()

	binary := &database.Binary{
		UserID:       "test-tool",
		Name:         "test-tool",
		Provider:     "github",
		ProviderPath: "owner/repo",
		Format:       ".tar.gz",
	}
	if configure != nil {
		configure(binary)
	}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary fixture: %v", err)
	}
	return binary
}

// NewInstallation creates an installation with useful defaults and optional overrides.
func NewInstallation(
	t testing.TB,
	service *repository.Service,
	binary *database.Binary,
	configure func(*database.Installation),
) *database.Installation {
	t.Helper()

	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1.0.0",
		InstalledPath:     NewExecutable(t, binary.Name, "#!/bin/sh\necho test\n"),
		SourceURL:         "file://fixture",
		ChecksumAlgorithm: "SHA256",
	}
	if configure != nil {
		configure(installation)
	}
	if err := service.Installations.Create(installation); err != nil {
		t.Fatalf("create installation fixture: %v", err)
	}
	return installation
}

// CommandResult contains the result of executing a Cobra command in isolation.
type CommandResult struct {
	Output []byte
	Err    error
}

// ExecuteCommand executes a Cobra command with captured stdout and stderr.
func ExecuteCommand(t testing.TB, command *cobra.Command, args ...string) CommandResult {
	t.Helper()

	var output bytes.Buffer
	command.SetArgs(args)
	command.SetOut(&output)
	command.SetErr(&output)
	err := command.Execute()
	return CommandResult{Output: append([]byte(nil), output.Bytes()...), Err: err}
}
