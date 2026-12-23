package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestInstallCommand_BinaryInDatabase(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)

	// Create a binary directly in the database (simulating 'add' command from URL)
	testBinary := &database.Binary{
		UserID:       "test-binary",
		Name:         "testbin",
		Provider:     "github",
		ProviderPath: "test/test-binary",
		Format:       ".tar.gz",
	}

	err := dbService.Binaries.Create(testBinary)
	if err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Setup command environment
	DBService = dbService
	Config = &config.Config{
		Binaries: []config.Binary{}, // Empty config - binary only in DB
		Version:  1,
	}

	// Create command
	cmd := NewCommand()
	cmd.SetArgs([]string{"--binary", "test-binary", "--version", "v1.0.0"})

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)

	// Parse flags first
	if err := cmd.ParseFlags([]string{"--binary", "test-binary", "--version", "v1.0.0"}); err != nil {
		t.Fatalf("Failed to parse flags: %v", err)
	}

	// Execute PreRunE only (we don't want to actually install)
	err = cmd.PreRunE(cmd, []string{})
	if err != nil {
		t.Errorf("PreRunE failed for binary in database: %v\nOutput: %s", err, buf.String())
	}

	// Verify binary still exists in database
	binary, err := dbService.Binaries.GetByUserID("test-binary")
	if err != nil {
		t.Errorf("Binary should exist in database after PreRunE: %v", err)
		return
	}
	if binary.UserID != "test-binary" {
		t.Errorf("Expected binary ID 'test-binary', got '%s'", binary.UserID)
	}
}

func TestInstallCommand_BinaryInConfig(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)

	// Setup command environment with binary in config but NOT in database
	DBService = dbService
	Config = &config.Config{
		Binaries: []config.Binary{
			{
				Id:       "config-binary",
				Name:     "configbin",
				Provider: "github",
				Path:     "test/config-binary",
				Format:   ".tar.gz",
			},
		},
		Version: 1,
	}

	// Create command
	cmd := NewCommand()
	cmd.SetArgs([]string{"--binary", "config-binary", "--version", "v1.0.0"})

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)

	// Parse flags first
	if err := cmd.ParseFlags([]string{"--binary", "config-binary", "--version", "v1.0.0"}); err != nil {
		t.Fatalf("Failed to parse flags: %v", err)
	}

	// Execute PreRunE
	err := cmd.PreRunE(cmd, []string{})
	if err != nil {
		t.Errorf("PreRunE failed for binary in config: %v\nOutput: %s", err, buf.String())
	}

	// Verify binary was synced to database
	binary, err := dbService.Binaries.GetByUserID("config-binary")
	if err != nil {
		t.Errorf("Binary should be synced to database: %v", err)
		return
	}
	if binary.UserID != "config-binary" {
		t.Errorf("Expected binary ID 'config-binary', got '%s'", binary.UserID)
	}
}

func TestInstallCommand_ManualBinaryNotSyncedFromConfig(t *testing.T) {
	// Test that manually added binaries (source='manual') are NOT overwritten
	// by config sync in the PreRunE hook, even if they exist in config.
	// See bug bm-64q for context.

	dbService := testutil.NewRepositoryService(t)

	// Create a manually added binary in the database
	manualBinary := &database.Binary{
		UserID:        "test-binary",
		Name:          "testbin",
		Provider:      "github",
		ProviderPath:  "test/test-binary",
		Format:        ".tar.gz",
		Source:        "manual",
		ConfigVersion: 0,
	}

	err := dbService.Binaries.Create(manualBinary)
	if err != nil {
		t.Fatalf("Failed to create manual binary: %v", err)
	}

	// Setup config that also has this binary (but with different settings)
	DBService = dbService
	Config = &config.Config{
		Binaries: []config.Binary{
			{
				Id:       "test-binary",
				Name:     "different-name", // Different from manual binary
				Provider: "github",
				Path:     "test/test-binary",
				Format:   ".tar.gz",
			},
		},
		Version: 1,
	}

	cmd := NewCommand()
	cmd.SetArgs([]string{"--binary", "test-binary", "--version", "v1.0.0"})

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)

	if err := cmd.ParseFlags([]string{"--binary", "test-binary", "--version", "v1.0.0"}); err != nil {
		t.Fatalf("Failed to parse flags: %v", err)
	}

	// Execute PreRunE
	err = cmd.PreRunE(cmd, []string{})
	if err != nil {
		t.Errorf("PreRunE failed for manual binary: %v\nOutput: %s", err, buf.String())
	}

	// Verify binary still has source='manual' and original name
	binary, err := dbService.Binaries.GetByUserID("test-binary")
	if err != nil {
		t.Errorf("Binary should still exist: %v", err)
		return
	}

	if binary.Source != "manual" {
		t.Errorf("Expected source='manual', got '%s'", binary.Source)
	}

	if binary.Name != "testbin" {
		t.Errorf("Binary should NOT be overwritten by config. Expected name 'testbin', got '%s'", binary.Name)
	}
}

func TestInstallCommand_ConfigBinaryReSyncedFromConfig(t *testing.T) {
	// Test that config-managed binaries ARE re-synced from config during PreRun
	// This ensures config changes are picked up even if binary exists in DB
	dbService := testutil.NewRepositoryService(t)

	// Create a config-managed binary in the database with old name
	configBinary := &database.Binary{
		UserID:        "config-binary",
		Name:          "oldname",
		Provider:      "github",
		ProviderPath:  "test/config-binary",
		Format:        ".tar.gz",
		Source:        "config",
		ConfigVersion: 1,
	}

	err := dbService.Binaries.Create(configBinary)
	if err != nil {
		t.Fatalf("Failed to create config binary: %v", err)
	}

	// Setup config with updated binary name
	DBService = dbService
	Config = &config.Config{
		Binaries: []config.Binary{
			{
				Id:       "config-binary",
				Name:     "newname", // Updated name in config
				Provider: "github",
				Path:     "test/config-binary",
				Format:   ".tar.gz",
			},
		},
		Version: 2,
	}

	cmd := NewCommand()
	cmd.SetArgs([]string{"--binary", "config-binary", "--version", "v1.0.0"})

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)

	if err := cmd.ParseFlags([]string{"--binary", "config-binary", "--version", "v1.0.0"}); err != nil {
		t.Fatalf("Failed to parse flags: %v", err)
	}

	// Execute PreRunE
	err = cmd.PreRunE(cmd, []string{})
	if err != nil {
		t.Errorf("PreRunE failed for config binary: %v\nOutput: %s", err, buf.String())
	}

	// Verify binary was updated from config
	binary, err := dbService.Binaries.GetByUserID("config-binary")
	if err != nil {
		t.Errorf("Binary should still exist: %v", err)
		return
	}

	if binary.Source != "config" {
		t.Errorf("Expected source='config', got '%s'", binary.Source)
	}

	if binary.Name != "newname" {
		t.Errorf("Binary should be updated from config. Expected name 'newname', got '%s'", binary.Name)
	}

	if binary.ConfigVersion != 2 {
		t.Errorf("Expected ConfigVersion=2, got %d", binary.ConfigVersion)
	}
}

func TestInstallCommand_BinaryNotFound(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)

	// Setup command environment with empty config and database
	DBService = dbService
	Config = &config.Config{
		Binaries: []config.Binary{},
		Version:  1,
	}

	// Create command
	cmd := NewCommand()
	cmd.SetArgs([]string{"--binary", "nonexistent", "--version", "v1.0.0"})

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)

	// Parse flags first
	if err := cmd.ParseFlags([]string{"--binary", "nonexistent", "--version", "v1.0.0"}); err != nil {
		t.Fatalf("Failed to parse flags: %v", err)
	}

	// Execute PreRunE - should fail
	err := cmd.PreRunE(cmd, []string{})
	if err == nil {
		t.Error("PreRunE should fail for nonexistent binary")
	}

	// Check error message mentions the binary name
	if err != nil {
		errMsg := err.Error()
		if errMsg == "" {
			t.Error("Error message should not be empty")
		}
	}
}

func TestInstallCommand_RequiresBinaryFlag(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)

	DBService = dbService
	Config = &config.Config{Version: 1}

	cmd := NewCommand()
	// Don't set --binary flag
	cmd.SetArgs([]string{"--version", "v1.0.0"})

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)

	// Should fail during flag parsing or execution
	err := cmd.Execute()
	if err == nil {
		t.Error("Command should fail when --binary flag is missing")
	}
}

func TestInstallCommand_InstallsAndLogsSuccess(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)
	root := t.TempDir()
	home := filepath.Join(root, "home")
	data := filepath.Join(root, "data")
	cache := filepath.Join(root, "cache")
	for _, path := range []string{home, data, cache} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create install environment: %v", err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)

	installPath := filepath.Join(root, "bin")
	alias := "tool"
	binary := &database.Binary{
		UserID:       "tool",
		Name:         "tool",
		Alias:        &alias,
		Provider:     "github",
		ProviderPath: "owner/repo",
		Format:       ".tar.gz",
		InstallPath:  &installPath,
		Source:       "manual",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}

	archivePath := testutil.NewTarGz(t, testutil.ArchiveEntry{
		Name: "bin/tool",
		Body: []byte("#!/bin/sh\necho tool"),
		Mode: 0o755,
	})
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	digest := sha256.Sum256(archive)
	assetName := fmt.Sprintf("tool_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	release := []byte(fmt.Sprintf(
		`{"tag_name":"v2.0.0","assets":[{"id":42,"name":%q,"digest":%q}]}`,
		assetName,
		"sha256:"+hex.EncodeToString(digest[:]),
	))
	transport := testutil.NewRecordingTransport(
		testutil.HTTPResponse{
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   release,
		},
		testutil.HTTPResponse{Body: archive},
	)
	testutil.UseDefaultTransport(t, transport)

	DBService = dbService
	Config = &config.Config{}
	cmd := NewCommand()
	cmd.SetArgs([]string{"--binary", "tool", "--version", "v2.0.0"})
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute install command: %v\n%s", err, output.String())
	}
	for _, want := range []string{"Installing tool version v2.0.0", "Successfully installed tool version v2.0.0"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("install output missing %q: %s", want, output.String())
		}
	}
	logs, err := dbService.Logs.GetRecent(1)
	if err != nil {
		t.Fatalf("get install log: %v", err)
	}
	if len(logs) != 1 || logs[0].OperationStatus != "success" {
		t.Errorf("install logs = %+v, want one success", logs)
	}
}

func TestInstallCommand_LogsFailure(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)
	binary := &database.Binary{
		UserID:   "local",
		Name:     "local",
		Provider: "local",
		Format:   "binary",
		Source:   "manual",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	DBService = dbService
	Config = &config.Config{}

	cmd := NewCommand()
	cmd.SetArgs([]string{"--binary", "local"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "installation failed") {
		t.Errorf("install failure = %v", err)
	}
	logs, err := dbService.Logs.GetRecent(1)
	if err != nil {
		t.Fatalf("get failure log: %v", err)
	}
	if len(logs) != 1 || logs[0].OperationStatus != "failed" ||
		logs[0].ErrorDetails == nil || *logs[0].ErrorDetails != "installation failed" {
		t.Errorf("failure log = %+v", logs)
	}
}

func TestInstallCommand_LogStartFailure(t *testing.T) {
	dbService := testutil.NewRepositoryService(t)
	if err := dbService.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}
	DBService = dbService
	Config = &config.Config{}

	cmd := NewCommand()
	if err := cmd.ParseFlags([]string{"--binary", "tool"}); err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	err := cmd.RunE(cmd, nil)
	if err == nil || !strings.Contains(err.Error(), "sync start error") {
		t.Errorf("log start failure = %v", err)
	}
}

// TestMain sets up and tears down test environment
func TestMain(m *testing.M) {
	code := m.Run()
	os.Exit(code)
}
