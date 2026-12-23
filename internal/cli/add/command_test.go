package add

import (
	"bytes"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

func setupTestEnv(t *testing.T) (*repository.Service, *config.Config) {
	dbService := testutil.NewRepositoryService(t)

	cfg := &config.Config{
		Version: 1,
		Binaries: []config.Binary{
			{
				Id:       "testbin",
				Name:     "testbin",
				Provider: "github",
				Path:     "owner/repo",
				Format:   ".tar.gz",
			},
		},
	}

	return dbService, cfg
}

func TestAddCommand_URL(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	cmd := NewCommand()

	// Test with URL flag
	cmd.SetArgs([]string{"--url", "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz"})

	// Capture output
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)

	err := cmd.Execute()
	if err != nil {
		t.Errorf("Command failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "added successfully") {
		t.Errorf("Expected success message, got: %s", output)
	}
}

func TestAddCommand_URLShorthand(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	cmd := NewCommand()

	// Test with -u shorthand
	cmd.SetArgs([]string{"-u", "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz"})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)

	err := cmd.Execute()
	if err != nil {
		t.Errorf("Command failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "added successfully") {
		t.Errorf("Expected success message, got: %s", output)
	}
}

func TestAddCommand_PositionalURL(t *testing.T) {
	dbService, cfg := setupTestEnv(t)
	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{
		"https://github.com/owner/repo/releases/download/v1.2.3/tool_linux_amd64.zip",
		"--authenticated",
	})
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute add command: %v", err)
	}
	if !strings.Contains(buf.String(), "Binary tool added successfully") {
		t.Errorf("output = %q, want positional URL success", buf.String())
	}
	binary, err := dbService.Binaries.GetByUserID("tool")
	if err != nil {
		t.Fatalf("get added binary: %v", err)
	}
	if !binary.Authenticated {
		t.Error("authenticated flag was not persisted")
	}
}

func TestAddCommand_ConfigBinary(t *testing.T) {
	dbService, cfg := setupTestEnv(t)
	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{"testbin"})
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)

	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute add from config: %v", err)
	}
	if !strings.Contains(buf.String(), "Binary testbin added from config") {
		t.Errorf("output = %q, want config success", buf.String())
	}
	binary, err := dbService.Binaries.GetByUserID("testbin")
	if err != nil {
		t.Fatalf("get config binary: %v", err)
	}
	if binary.Source != "config" {
		t.Errorf("binary source = %q, want config", binary.Source)
	}
}

func TestAddCommand_ConfigBinaryNotFound(t *testing.T) {
	dbService, cfg := setupTestEnv(t)
	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{"missing"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "failed to add binary from config") {
		t.Errorf("missing config binary error = %v", err)
	}
}

func TestAddCommand_PositionalInvalidURL(t *testing.T) {
	dbService, cfg := setupTestEnv(t)
	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{"https://example.com/tool.zip"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "failed to add binary from URL") {
		t.Errorf("invalid positional URL error = %v", err)
	}
}

func TestAddCommand_InvalidURL(t *testing.T) {
	dbService, cfg := setupTestEnv(t)

	Config = cfg
	DBService = dbService

	cmd := NewCommand()
	cmd.SetArgs([]string{"--url", "not-a-github-url"})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetErr(buf)

	err := cmd.Execute()
	if err == nil {
		t.Error("Expected error for invalid URL, got none")
	}
}

func TestAddCommand_NoArgs(t *testing.T) {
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
		t.Error("Expected error when no args provided, got none")
	}
}

func TestAddCommand_Help(t *testing.T) {
	cmd := NewCommand()
	cmd.SetArgs([]string{"--help"})

	buf := new(bytes.Buffer)
	cmd.SetOut(buf)

	err := cmd.Execute()
	if err != nil {
		t.Errorf("Help command failed: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "Add a new binary") {
		t.Error("Help output missing expected text")
	}
	if !strings.Contains(output, "-u, --url") {
		t.Error("Help output missing flag information")
	}
}
