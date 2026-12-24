package list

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

func TestListCommand_Empty(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)

	err := cmd.Execute()
	if err != nil {
		t.Errorf("Command failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "No binaries") {
		t.Errorf("Expected 'No binaries' message, got: %s", output)
	}
}

func TestListCommand_WithBinaries(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	// Add a test binary
	binary := &database.Binary{
		UserID:       "testbin",
		Name:         "testbin",
		Provider:     "github",
		ProviderPath: "owner/repo",
		Format:       ".tar.gz",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	cmd := NewCommand()
	cmd.SetArgs([]string{})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)

	err := cmd.Execute()
	if err != nil {
		t.Errorf("Command failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "testbin") {
		t.Errorf("Expected binary name in output, got: %s", output)
	}
	if !strings.Contains(output, "Binary") && !strings.Contains(output, "Active Version") {
		t.Errorf("Expected table headers in output, got: %s", output)
	}
}

func TestListCommand_LsAlias(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	cmd := NewCommand()

	// Check if ls alias exists
	found := false
	for _, alias := range cmd.Aliases {
		if alias == "ls" {
			found = true
			break
		}
	}

	if !found {
		t.Error("Expected 'ls' alias to be present")
	}
}

func TestListCommand_Help(t *testing.T) {
	cmd := NewCommand()
	cmd.SetArgs([]string{"--help"})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)

	err := cmd.Execute()
	if err != nil {
		t.Errorf("Help command failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "List") {
		t.Error("Help output missing expected text")
	}
}

func TestListCommandReportsDatabaseFailure(t *testing.T) {
	service, cfg := setupTestEnv(t)
	DBService = service
	Config = cfg
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}

	result := testutil.ExecuteCommand(t, NewCommand())
	if result.Err == nil || !strings.Contains(result.Err.Error(), "failed to list binaries") {
		t.Errorf("list error = %v", result.Err)
	}
}
