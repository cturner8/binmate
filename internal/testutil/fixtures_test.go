package testutil

import (
	"os"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"

	"github.com/spf13/cobra"
)

func TestNewDatabaseAndRepositoryService(t *testing.T) {
	db := NewDatabase(t)
	if err := db.Ping(); err != nil {
		t.Fatalf("fixture database ping: %v", err)
	}

	service := NewRepositoryService(t)
	binary := NewBinary(t, service, func(binary *database.Binary) {
		binary.UserID = "fixture-tool"
	})
	installation := NewInstallation(t, service, binary, func(installation *database.Installation) {
		installation.Version = "v2.0.0"
	})

	if installation.BinaryID != binary.ID || installation.Version != "v2.0.0" {
		t.Errorf("installation fixture = %+v", installation)
	}
}

func TestNewPlatformEnvironment(t *testing.T) {
	environment := NewPlatformEnvironment(t)

	for key, want := range map[string]string{
		"HOME":           environment.Home,
		"USERPROFILE":    environment.Home,
		"XDG_DATA_HOME":  environment.Data,
		"XDG_CACHE_HOME": environment.Cache,
		"LOCALAPPDATA":   environment.Data,
	} {
		if got := os.Getenv(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for _, path := range []string{environment.Home, environment.Data, environment.Cache} {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			t.Errorf("environment path %q: info=%v err=%v", path, info, err)
		}
	}
}

func TestClearGitHubAuthAndFileFixtures(t *testing.T) {
	for _, key := range []string{
		"BINMATE_GITHUB_ASKPASS",
		"GITHUB_ASKPASS",
		"BINMATE_GITHUB_TOKEN",
		"GITHUB_TOKEN",
	} {
		t.Setenv(key, "configured")
	}
	ClearGitHubAuth(t)
	for _, key := range []string{
		"BINMATE_GITHUB_ASKPASS",
		"GITHUB_ASKPASS",
		"BINMATE_GITHUB_TOKEN",
		"GITHUB_TOKEN",
	} {
		if value := os.Getenv(key); value != "" {
			t.Errorf("%s = %q, want empty", key, value)
		}
	}

	path := NewExecutable(t, "tool", "#!/bin/sh\necho test\n")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read executable fixture: %v", err)
	}
	if string(content) != "#!/bin/sh\necho test\n" {
		t.Errorf("fixture content = %q", content)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat executable fixture: %v", err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Errorf("fixture mode = %v, want executable", info.Mode().Perm())
	}
}

func TestExecuteCommand(t *testing.T) {
	command := &cobra.Command{
		Use: "fixture",
		RunE: func(command *cobra.Command, args []string) error {
			_, _ = command.OutOrStdout().Write([]byte(strings.Join(args, ",")))
			return nil
		},
	}

	result := ExecuteCommand(t, command, "one", "two")
	if result.Err != nil {
		t.Fatalf("ExecuteCommand: %v", result.Err)
	}
	if string(result.Output) != "one,two" {
		t.Errorf("output = %q", result.Output)
	}
}
