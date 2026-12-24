package update

import (
	"bytes"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

func setupTestEnv(t *testing.T) (*repository.Service, *config.Config) {
	dbService := testutil.NewRepositoryService(t)
	cfg := &config.Config{
		Version:  1,
		Binaries: []config.Binary{},
	}
	return dbService, cfg
}

func TestUpdateCommand_NonExistent(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{"--binary", "nonexistent"})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)

	err := cmd.Execute()
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestUpdateCommand_MissingBinaryFlag(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)

	err := cmd.Execute()
	if err == nil {
		t.Error("Expected error when binary flag missing, got none")
	}
}

func TestUpdateCommand_Shorthand(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{"-b", "testbin"})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)

	// This will error because testbin doesn't exist, but it validates flag parsing
	err := cmd.Execute()
	if err == nil {
		t.Error("Expected error (binary not found), got none")
	}
}

func TestUpdateCommand_Help(t *testing.T) {
	cmd := NewCommand()
	cmd.SetArgs([]string{"--help"})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)

	err := cmd.Execute()
	if err != nil {
		t.Errorf("Help command failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "Update") {
		t.Error("Help output missing expected text")
	}
	if !strings.Contains(output, "-b, --binary") {
		t.Error("Help output missing binary flag")
	}
}

func TestUpdateCommandAllEmpty(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	buffer := new(bytes.Buffer)
	command := NewCommand()
	command.SetArgs([]string{"--all"})
	command.SetOut(buffer)
	command.SetErr(buffer)
	if err := command.Execute(); err != nil {
		t.Fatalf("execute update all: %v", err)
	}
	if !strings.Contains(buffer.String(), "No binaries to update") {
		t.Errorf("output = %q, want empty message", buffer.String())
	}
}

func TestUpdateCommandAllReportsUnsupportedProvider(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService
	binary := &database.Binary{
		UserID:   "local",
		Name:     "Local",
		Provider: "local",
		Format:   "binary",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}

	buffer := new(bytes.Buffer)
	command := NewCommand()
	command.SetArgs([]string{"--all"})
	command.SetOut(buffer)
	command.SetErr(buffer)
	if err := command.Execute(); err != nil {
		t.Fatalf("execute update all: %v", err)
	}
	for _, value := range []string{
		"Failed to update Local",
		"Updated 0/1 binaries",
	} {
		if !strings.Contains(buffer.String(), value) {
			t.Errorf("output is missing %q: %s", value, buffer.String())
		}
	}
}

func TestUpdateCommandSelectionIsMutuallyExclusive(t *testing.T) {
	command := NewCommand()
	command.SetArgs([]string{"--binary", "tool", "--all"})
	if err := command.Execute(); err == nil {
		t.Fatal("binary and all flags should be mutually exclusive")
	}
}

func TestUpdateCommandAllReportsListFailure(t *testing.T) {
	service, cfg := setupTestEnv(t)
	Config = cfg
	DBService = service
	t.Cleanup(func() {
		Config = nil
		DBService = nil
	})
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	result := testutil.ExecuteCommand(t, NewCommand(), "--all")
	if result.Err == nil || !strings.Contains(result.Err.Error(), "failed to list binaries") {
		t.Errorf("update all error = %v", result.Err)
	}
}
