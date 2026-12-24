package binary

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/version"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

func setupTestDB(t *testing.T) *repository.Service {
	return testutil.NewRepositoryService(t)
}

func TestAddBinaryFromURL(t *testing.T) {
	dbService := setupTestDB(t)

	tests := []struct {
		name        string
		url         string
		expectError bool
	}{
		{
			name:        "valid GitHub release URL",
			url:         "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz",
			expectError: false,
		},
		{
			name:        "invalid URL",
			url:         "not-a-url",
			expectError: true,
		},
		{
			name:        "non-GitHub URL",
			url:         "https://example.com/file.tar.gz",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			binary, err := AddBinaryFromURL(tt.url, false, dbService)
			if tt.expectError {
				if err == nil {
					t.Error("Expected error but got none")
				}
			} else {
				if err != nil {
					t.Errorf("Unexpected error: %v", err)
				}
				if binary == nil {
					t.Error("Expected binary but got nil")
				}
				if binary != nil {
					if binary.Provider != "github" {
						t.Errorf("Expected provider 'github', got %q", binary.Provider)
					}
					if binary.ConfigVersion != 0 {
						t.Errorf("Expected ConfigVersion 0, got %d", binary.ConfigVersion)
					}
				}
			}
		})
	}
}

func TestAddBinaryFromURL_Duplicate(t *testing.T) {
	dbService := setupTestDB(t)

	url := "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz"

	// Add binary first time
	binary1, err := AddBinaryFromURL(url, false, dbService)
	if err != nil {
		t.Fatalf("First add failed: %v", err)
	}

	// Add same binary again - should return existing one
	binary2, err := AddBinaryFromURL(url, false, dbService)
	if err != nil {
		t.Fatalf("Second add failed: %v", err)
	}

	if binary1.ID != binary2.ID {
		t.Errorf("Expected same binary ID, got %d and %d", binary1.ID, binary2.ID)
	}
}

func TestRemoveBinary(t *testing.T) {
	dbService := setupTestDB(t)

	// Add a binary first
	url := "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz"
	binary, err := AddBinaryFromURL(url, false, dbService)
	if err != nil {
		t.Fatalf("Failed to add binary: %v", err)
	}

	// Remove it
	err = RemoveBinary(binary.UserID, dbService, false)
	if err != nil {
		t.Errorf("Failed to remove binary: %v", err)
	}

	// Verify it's gone
	_, err = dbService.Binaries.GetByUserID(binary.UserID)
	if err == nil {
		t.Error("Expected error when getting removed binary, got none")
	}
}

func TestRemoveBinary_NotFound(t *testing.T) {
	dbService := setupTestDB(t)

	err := RemoveBinary("nonexistent", dbService, false)
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestListBinariesWithDetails(t *testing.T) {
	dbService := setupTestDB(t)

	// Initially should be empty
	binaries, err := ListBinariesWithDetails(dbService)
	if err != nil {
		t.Fatalf("Failed to list binaries: %v", err)
	}
	if len(binaries) != 0 {
		t.Errorf("Expected 0 binaries, got %d", len(binaries))
	}

	// Add a binary
	url := "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz"
	_, err = AddBinaryFromURL(url, false, dbService)
	if err != nil {
		t.Fatalf("Failed to add binary: %v", err)
	}

	// Now should have 1
	binaries, err = ListBinariesWithDetails(dbService)
	if err != nil {
		t.Fatalf("Failed to list binaries after add: %v", err)
	}
	if len(binaries) != 1 {
		t.Errorf("Expected 1 binary, got %d", len(binaries))
	}
}

func TestGetBinaryByID(t *testing.T) {
	dbService := setupTestDB(t)

	// Add a binary
	url := "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz"
	added, err := AddBinaryFromURL(url, false, dbService)
	if err != nil {
		t.Fatalf("Failed to add binary: %v", err)
	}

	// Get it by ID
	retrieved, err := GetBinaryByID(added.UserID, dbService)
	if err != nil {
		t.Errorf("Failed to get binary by ID: %v", err)
	}
	if retrieved == nil {
		t.Fatal("Expected binary but got nil")
	}
	if retrieved.ID != added.ID {
		t.Errorf("Expected ID %d, got %d", added.ID, retrieved.ID)
	}
}

func TestGetBinaryByID_NotFound(t *testing.T) {
	dbService := setupTestDB(t)

	_, err := GetBinaryByID("nonexistent", dbService)
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestImportBinary(t *testing.T) {
	dbService := setupTestDB(t)

	// Create a test binary file
	tmpDir := t.TempDir()
	testBinaryPath := filepath.Join(tmpDir, "testbinary")
	err := os.WriteFile(testBinaryPath, []byte("#!/bin/sh\necho test"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Import the binary
	binary, err := ImportBinary(testBinaryPath, "testbinary", dbService)
	if err != nil {
		t.Fatalf("Failed to import binary: %v", err)
	}

	if binary == nil {
		t.Fatal("Expected binary but got nil")
	}

	if binary.Provider != "local" {
		t.Errorf("Expected provider 'local', got %q", binary.Provider)
	}

	if binary.Source != "manual" {
		t.Errorf("Expected source 'manual', got %q", binary.Source)
	}

	// Verify installation was created
	installations, err := dbService.Installations.ListByBinary(binary.ID)
	if err != nil {
		t.Fatalf("Failed to list installations: %v", err)
	}

	if len(installations) != 1 {
		t.Errorf("Expected 1 installation, got %d", len(installations))
	}

	// Verify version was set
	version, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatalf("Failed to get version: %v", err)
	}

	if version.SymlinkPath == "" {
		t.Error("Expected symlink path to be set")
	}
}

func TestImportBinaryPreservesInPlaceInstallation(t *testing.T) {
	dbService := setupTestDB(t)
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	installPath := t.TempDir()
	binary := &database.Binary{UserID: "tool", Name: "tool", Provider: "local", Format: "binary", InstallPath: &installPath}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}
	inPlacePath := filepath.Join(installPath, "tool")
	source := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(inPlacePath, []byte("version one"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("version two"), 0o755); err != nil {
		t.Fatal(err)
	}
	inPlace := &database.Installation{BinaryID: binary.ID, Version: "v1", InstalledPath: inPlacePath}
	if err := dbService.Installations.Create(inPlace); err != nil {
		t.Fatal(err)
	}
	if err := dbService.Versions.Set(binary.ID, inPlace.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportBinaryWithOptions(source, "tool", "", "v2", false, false, dbService); err == nil || !strings.Contains(err.Error(), "overwrite in-place") {
		t.Fatalf("import error = %v", err)
	}
	if content, err := os.ReadFile(inPlacePath); err != nil || string(content) != "version one" {
		t.Fatalf("in-place content = %q, error = %v", content, err)
	}
	active, err := dbService.Versions.Get(binary.ID)
	if err != nil || active.InstallationID != inPlace.ID {
		t.Fatalf("active version = %+v, error = %v", active, err)
	}
	if _, err := dbService.Installations.Get(binary.ID, "v2"); err != database.ErrNotFound {
		t.Fatalf("new installation error = %v", err)
	}
}

func TestImportBinaryCleansManagedPayloadAfterActivationFailure(t *testing.T) {
	dbService := setupTestDB(t)
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	installPath := t.TempDir()
	binary := &database.Binary{
		UserID:      "tool",
		Name:        "tool",
		Provider:    "local",
		Format:      "binary",
		InstallPath: &installPath,
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}
	inPlacePath := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(inPlacePath, []byte("in-place"), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := &database.Installation{BinaryID: binary.ID, Version: "v1", InstalledPath: inPlacePath}
	if err := dbService.Installations.Create(previous); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(source, []byte("managed"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := ImportBinaryWithOptions(source, "tool", "", "v2", false, false, dbService)
	if err == nil || !strings.Contains(err.Error(), "overwrite in-place") {
		t.Fatalf("ImportBinaryWithOptions error = %v", err)
	}
	managedDir, err := getManagedPath(binary.UserID, "v2")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(managedDir); !os.IsNotExist(err) {
		t.Fatalf("managed payload directory remains: %v", err)
	}
}

func TestImportBinaryPreservesManagedPayloadWhenRollbackFails(t *testing.T) {
	dbService := setupTestDB(t)
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	installPath := t.TempDir()
	binary := &database.Binary{
		UserID:      "tool",
		Name:        "tool",
		Provider:    "local",
		Format:      "binary",
		InstallPath: &installPath,
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}
	inPlacePath := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(inPlacePath, []byte("in-place"), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := &database.Installation{BinaryID: binary.ID, Version: "v1", InstalledPath: inPlacePath}
	if err := dbService.Installations.Create(previous); err != nil {
		t.Fatal(err)
	}
	if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_import_installation_rollback
BEFORE DELETE ON installations
WHEN OLD.version = 'v2'
BEGIN
	SELECT RAISE(FAIL, 'installation delete blocked');
END
`); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(source, []byte("managed"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := ImportBinaryWithOptions(source, "tool", "", "v2", false, false, dbService)
	if err == nil || !strings.Contains(err.Error(), "installation delete blocked") {
		t.Fatalf("ImportBinaryWithOptions error = %v", err)
	}
	installation, err := dbService.Installations.Get(binary.ID, "v2")
	if err != nil {
		t.Fatalf("installation row was lost: %v", err)
	}
	if content, err := os.ReadFile(installation.InstalledPath); err != nil || string(content) != "managed" {
		t.Fatalf("managed payload = %q, error = %v", content, err)
	}
}

func TestImportBinaryPreservesPreExistingManagedDirectoryAfterActivationFailure(t *testing.T) {
	dbService := setupTestDB(t)
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	installPath := t.TempDir()
	binary := &database.Binary{
		UserID:      "tool",
		Name:        "tool",
		Provider:    "local",
		Format:      "binary",
		InstallPath: &installPath,
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}
	managedDir, err := getManagedPath(binary.UserID, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(managedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(managedDir, "keep")
	if err := os.WriteFile(sentinel, []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_import_version_insert
BEFORE INSERT ON versions
BEGIN
	SELECT RAISE(FAIL, 'version insert blocked');
END
`); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(source, []byte("managed"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err = ImportBinaryWithOptions(source, "tool", "", "v1", false, false, dbService)
	if err == nil || !strings.Contains(err.Error(), "version insert blocked") {
		t.Fatalf("ImportBinaryWithOptions error = %v", err)
	}
	if content, err := os.ReadFile(sentinel); err != nil || string(content) != "existing" {
		t.Fatalf("pre-existing managed content = %q, error = %v", content, err)
	}
	if _, err := dbService.Installations.Get(binary.ID, "v1"); err != database.ErrNotFound {
		t.Fatalf("rolled back installation error = %v", err)
	}
}

func TestImportBinaryCleansPayloadWhenBinaryCreationFails(t *testing.T) {
	dbService := setupTestDB(t)
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	source := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(source, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_binary_insert
BEFORE INSERT ON binaries
BEGIN
	SELECT RAISE(FAIL, 'binary insert blocked');
END
`); err != nil {
		t.Fatal(err)
	}

	_, err := ImportBinaryWithOptions(source, "tool", "", "v1", false, false, dbService)
	if err == nil || !strings.Contains(err.Error(), "binary insert blocked") {
		t.Fatalf("ImportBinaryWithOptions error = %v", err)
	}
	managedDir, err := getManagedPath("tool", "v1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(managedDir); !os.IsNotExist(err) {
		t.Fatalf("managed payload directory remains: %v", err)
	}
}

func TestImportBinaryInstallationWriteFailurePreservesActiveLink(t *testing.T) {
	dbService := setupTestDB(t)
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	installPath := t.TempDir()
	binary := &database.Binary{
		UserID:      "tool",
		Name:        "tool",
		Provider:    "local",
		Format:      "binary",
		InstallPath: &installPath,
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}

	previousPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(previousPath, []byte("version one"), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := &database.Installation{
		BinaryID:      binary.ID,
		Version:       "v1",
		InstalledPath: previousPath,
		SourceURL:     "local",
	}
	if err := dbService.Installations.Create(previous); err != nil {
		t.Fatal(err)
	}
	if err := version.SwitchVersion(binary.UserID, previous.Version, dbService); err != nil {
		t.Fatal(err)
	}
	activeLink := filepath.Join(installPath, binary.Name)

	if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_installation_insert
BEFORE INSERT ON installations
WHEN NEW.version = 'v2'
BEGIN
	SELECT RAISE(FAIL, 'installation insert blocked');
END
`); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(source, []byte("version two"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := ImportBinaryWithOptions(source, "tool", "", "v2", false, false, dbService)
	if err == nil || !strings.Contains(err.Error(), "failed to save installation") {
		t.Fatalf("import error = %v, want persistence failure", err)
	}
	target, err := os.Readlink(activeLink)
	if err != nil {
		t.Fatal(err)
	}
	if target != previousPath {
		t.Errorf("active link = %q, want %q", target, previousPath)
	}
	active, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatal(err)
	}
	if active.InstallationID != previous.ID {
		t.Errorf("active installation = %d, want %d", active.InstallationID, previous.ID)
	}
}

func TestKeepLocationVersionWriteFailurePreservesSource(t *testing.T) {
	dbService := setupTestDB(t)
	source := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(source, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_version_insert
BEFORE INSERT ON versions
BEGIN
	SELECT RAISE(FAIL, 'version insert blocked');
END
`); err != nil {
		t.Fatal(err)
	}

	_, err := ImportBinaryWithOptions(source, "tool", "", "v1", false, true, dbService)
	if err == nil || !strings.Contains(err.Error(), "version insert blocked") {
		t.Fatalf("ImportBinaryWithOptions error = %v", err)
	}
	if content, err := os.ReadFile(source); err != nil || string(content) != "binary" {
		t.Fatalf("source = %q, error = %v", content, err)
	}
	binary, err := dbService.Binaries.GetByUserID("tool")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbService.Installations.Get(binary.ID, "v1"); err != database.ErrNotFound {
		t.Fatalf("installation error = %v, want not found", err)
	}
}

func TestImportBinary_NonExistentFile(t *testing.T) {
	dbService := setupTestDB(t)

	_, err := ImportBinary("/nonexistent/path/to/binary", "testbinary", dbService)
	if err == nil {
		t.Error("Expected error for non-existent file, got none")
	}
}

func TestImportBinary_EmptyName(t *testing.T) {
	dbService := setupTestDB(t)

	tmpDir := t.TempDir()
	testBinaryPath := filepath.Join(tmpDir, "testbinary")
	err := os.WriteFile(testBinaryPath, []byte("#!/bin/sh\necho test"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	_, err = ImportBinary(testBinaryPath, "", dbService)
	if err == nil {
		t.Error("Expected error for empty name, got none")
	}
}

func TestImportBinaryWithOptions_CustomVersion(t *testing.T) {
	dbService := setupTestDB(t)

	tmpDir := t.TempDir()
	testBinaryPath := filepath.Join(tmpDir, "testbinary")
	err := os.WriteFile(testBinaryPath, []byte("#!/bin/sh\necho test"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Import with custom version
	binary, err := ImportBinaryWithOptions(testBinaryPath, "testbinary", "", "1.2.3", false, false, dbService)
	if err != nil {
		t.Fatalf("Failed to import binary: %v", err)
	}

	// Verify version was set correctly
	installations, err := dbService.Installations.ListByBinary(binary.ID)
	if err != nil {
		t.Fatalf("Failed to list installations: %v", err)
	}

	if len(installations) != 1 {
		t.Fatalf("Expected 1 installation, got %d", len(installations))
	}

	if installations[0].Version != "1.2.3" {
		t.Errorf("Expected version '1.2.3', got %q", installations[0].Version)
	}
}

func TestImportBinaryWithOptions_KeepLocation(t *testing.T) {
	dbService := setupTestDB(t)

	tmpDir := t.TempDir()
	testBinaryPath := filepath.Join(tmpDir, "testbinary")
	err := os.WriteFile(testBinaryPath, []byte("#!/bin/sh\necho test"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Import with keep location
	binary, err := ImportBinaryWithOptions(testBinaryPath, "testbinary", "", "", false, true, dbService)
	if err != nil {
		t.Fatalf("Failed to import binary: %v", err)
	}

	// Verify installation uses original path
	installations, err := dbService.Installations.ListByBinary(binary.ID)
	if err != nil {
		t.Fatalf("Failed to list installations: %v", err)
	}

	if len(installations) != 1 {
		t.Fatalf("Expected 1 installation, got %d", len(installations))
	}

	if installations[0].InstalledPath != testBinaryPath {
		t.Errorf("Expected installed path %q, got %q", testBinaryPath, installations[0].InstalledPath)
	}

	activeVersion, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatalf("Failed to get active version: %v", err)
	}

	if activeVersion.SymlinkPath != "" {
		t.Errorf("Expected empty symlink path for keep-location import, got %q", activeVersion.SymlinkPath)
	}
}

func TestRemoveKeepLocationImportRemovesOriginalSymlink(t *testing.T) {
	dbService := setupTestDB(t)
	vendorPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(vendorPath, []byte("vendor binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	importedPath := filepath.Join(t.TempDir(), "tool")
	if err := os.Symlink(vendorPath, importedPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	binary, err := ImportBinaryWithOptions(importedPath, "tool", "", "v1", false, true, dbService)
	if err != nil {
		t.Fatalf("ImportBinaryWithOptions: %v", err)
	}
	installation, err := dbService.Installations.Get(binary.ID, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if installation.InstalledPath != importedPath {
		t.Fatalf("installed path = %q, want original symlink %q", installation.InstalledPath, importedPath)
	}

	if err := RemoveBinary(binary.UserID, dbService, true); err != nil {
		t.Fatalf("RemoveBinary: %v", err)
	}
	if _, err := os.Lstat(importedPath); !os.IsNotExist(err) {
		t.Errorf("imported symlink still exists or cannot be inspected: %v", err)
	}
	if content, err := os.ReadFile(vendorPath); err != nil || string(content) != "vendor binary" {
		t.Errorf("vendor binary = %q, error = %v", content, err)
	}
}

func TestImportBinaryWithOptions_GitHubURL(t *testing.T) {
	dbService := setupTestDB(t)

	tmpDir := t.TempDir()
	testBinaryPath := filepath.Join(tmpDir, "gh")
	err := os.WriteFile(testBinaryPath, []byte("#!/bin/sh\necho test"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Import with GitHub URL (version should be auto-extracted)
	url := "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz"
	binary, err := ImportBinaryWithOptions(testBinaryPath, "", url, "", false, false, dbService)
	if err != nil {
		t.Fatalf("Failed to import binary with GitHub URL: %v", err)
	}

	// Verify provider is github
	if binary.Provider != "github" {
		t.Errorf("Expected provider 'github', got %q", binary.Provider)
	}

	// Verify provider path is set correctly
	if binary.ProviderPath != "cli/cli" {
		t.Errorf("Expected provider path 'cli/cli', got %q", binary.ProviderPath)
	}

	// Verify format is .tar.gz
	if binary.Format != ".tar.gz" {
		t.Errorf("Expected format '.tar.gz', got %q", binary.Format)
	}

	// Verify binary ID is extracted from asset name
	if binary.UserID != "gh" {
		t.Errorf("Expected UserID 'gh', got %q", binary.UserID)
	}

	// Verify version was auto-extracted from URL
	installations, err := dbService.Installations.ListByBinary(binary.ID)
	if err != nil {
		t.Fatalf("Failed to list installations: %v", err)
	}

	if len(installations) != 1 {
		t.Fatalf("Expected 1 installation, got %d", len(installations))
	}

	if installations[0].Version != "v2.30.0" {
		t.Errorf("Expected version 'v2.30.0' (auto-extracted from URL), got %q", installations[0].Version)
	}
}

func TestImportBinaryWithOptions_GitHubURL_ExplicitVersion(t *testing.T) {
	dbService := setupTestDB(t)

	tmpDir := t.TempDir()
	testBinaryPath := filepath.Join(tmpDir, "gh")
	err := os.WriteFile(testBinaryPath, []byte("#!/bin/sh\necho test"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Import with GitHub URL and explicit version (should override URL version)
	url := "https://github.com/cli/cli/releases/download/v2.30.0/gh_2.30.0_linux_amd64.tar.gz"
	binary, err := ImportBinaryWithOptions(testBinaryPath, "", url, "v2.30.0-custom", false, false, dbService)
	if err != nil {
		t.Fatalf("Failed to import binary with explicit version: %v", err)
	}

	// Verify explicit version was used
	installations, err := dbService.Installations.ListByBinary(binary.ID)
	if err != nil {
		t.Fatalf("Failed to list installations: %v", err)
	}

	if len(installations) != 1 {
		t.Fatalf("Expected 1 installation, got %d", len(installations))
	}

	if installations[0].Version != "v2.30.0-custom" {
		t.Errorf("Expected version 'v2.30.0-custom' (explicit), got %q", installations[0].Version)
	}
}

func TestImportBinary_Duplicate(t *testing.T) {
	dbService := setupTestDB(t)

	tmpDir := t.TempDir()
	testBinaryPath := filepath.Join(tmpDir, "testbinary")
	err := os.WriteFile(testBinaryPath, []byte("#!/bin/sh\necho test"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Import first time
	binary1, err := ImportBinary(testBinaryPath, "testbinary", dbService)
	if err != nil {
		t.Fatalf("First import failed: %v", err)
	}

	// Import same binary again - should return existing one
	binary2, err := ImportBinary(testBinaryPath, "testbinary", dbService)
	if err != nil {
		t.Fatalf("Second import failed: %v", err)
	}

	if binary1.ID != binary2.ID {
		t.Errorf("Expected same binary ID, got %d and %d", binary1.ID, binary2.ID)
	}
}

func TestRemoveBinary_WithFiles(t *testing.T) {
	dbService := setupTestDB(t)

	// Create test directory structure
	tmpDir := t.TempDir()
	installDir := filepath.Join(tmpDir, "test-binary", "1.0.0")
	symlinkPath := filepath.Join(tmpDir, "test-binary-link")

	// Create installation directory and a test file
	err := os.MkdirAll(installDir, 0755)
	if err != nil {
		t.Fatalf("Failed to create install dir: %v", err)
	}

	testFilePath := filepath.Join(installDir, "test-binary")
	err = os.WriteFile(testFilePath, []byte("test binary content"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create a symlink
	err = os.Symlink(testFilePath, symlinkPath)
	if err != nil {
		t.Fatalf("Failed to create symlink: %v", err)
	}

	// Create binary in database
	binary := &database.Binary{
		UserID:        "test-binary-with-files",
		Name:          "TestBinary",
		Provider:      "github",
		ProviderPath:  "test/binary",
		Format:        ".tar.gz",
		ConfigDigest:  "sha256:test",
		ConfigVersion: 1,
	}

	err = dbService.Binaries.Create(binary)
	if err != nil {
		t.Fatalf("Failed to create binary: %v", err)
	}

	// Create installation record
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "1.0.0",
		InstalledPath:     installDir,
		SourceURL:         "https://example.com/test.tar.gz",
		FileSize:          1024,
		Checksum:          "abc123",
		ChecksumAlgorithm: "sha256",
	}

	err = dbService.Installations.Create(installation)
	if err != nil {
		t.Fatalf("Failed to create installation: %v", err)
	}

	// Create version record with symlink
	err = dbService.Versions.Set(binary.ID, installation.ID, symlinkPath)
	if err != nil {
		t.Fatalf("Failed to set version: %v", err)
	}

	// Verify files exist before removal
	if _, err := os.Stat(installDir); os.IsNotExist(err) {
		t.Error("Install directory should exist before removal")
	}
	if _, err := os.Lstat(symlinkPath); os.IsNotExist(err) {
		t.Error("Symlink should exist before removal")
	}

	// Remove binary with file deletion
	err = RemoveBinary(binary.UserID, dbService, true)
	if err != nil {
		t.Errorf("Failed to remove binary with files: %v", err)
	}

	// Verify files are deleted
	if _, err := os.Stat(installDir); !os.IsNotExist(err) {
		t.Error("Install directory should be deleted after removal")
	}
	if _, err := os.Lstat(symlinkPath); !os.IsNotExist(err) {
		t.Error("Symlink should be deleted after removal")
	}

	// Verify database records are deleted
	_, err = dbService.Binaries.GetByUserID(binary.UserID)
	if err == nil {
		t.Error("Binary should be deleted from database")
	}
}

func TestRemoveBinaryWithHardLinkedDestination(t *testing.T) {
	dbService := setupTestDB(t)
	installPath := t.TempDir()
	binary := &database.Binary{UserID: "tool", Name: "tool", Provider: "local", Format: "binary", InstallPath: &installPath}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(source, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(installPath, binary.Name)
	if err := os.Link(source, destination); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	installation := &database.Installation{BinaryID: binary.ID, Version: "v1", InstalledPath: source}
	if err := dbService.Installations.Create(installation); err != nil {
		t.Fatal(err)
	}
	if err := version.SwitchVersion(binary.UserID, installation.Version, dbService); err != nil {
		t.Fatal(err)
	}
	active, err := dbService.Versions.Get(binary.ID)
	if err != nil || active.SymlinkPath != destination {
		t.Fatalf("active version = %+v, error = %v", active, err)
	}
	if err := RemoveBinary(binary.UserID, dbService, true); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{source, destination} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("path %q still exists or cannot be inspected: %v", path, err)
		}
	}
}

func TestRemoveBinaryWithFilesPreservesMetadataAfterCleanupFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix directory permissions")
	}
	dbService := setupTestDB(t)
	binary := &database.Binary{UserID: "tool", Name: "tool", Provider: "local", Format: "binary"}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}
	lockedDirectory := filepath.Join(t.TempDir(), "locked")
	if err := os.Mkdir(lockedDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	installedPath := filepath.Join(lockedDirectory, "tool")
	if err := os.WriteFile(installedPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	installation := &database.Installation{BinaryID: binary.ID, Version: "v1", InstalledPath: installedPath}
	if err := dbService.Installations.Create(installation); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(lockedDirectory, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(lockedDirectory, 0o755)
	})

	err := RemoveBinary(binary.UserID, dbService, true)
	if err == nil || !strings.Contains(err.Error(), "failed to remove binary files") {
		t.Fatalf("RemoveBinary error = %v", err)
	}
	if _, err := os.Stat(installedPath); err != nil {
		t.Fatalf("installation was unexpectedly removed: %v", err)
	}
	if _, err := dbService.Binaries.GetByUserID(binary.UserID); err != nil {
		t.Fatalf("binary metadata was removed after cleanup failure: %v", err)
	}
}

func TestRemoveBinary_WithoutFiles(t *testing.T) {
	dbService := setupTestDB(t)

	// Create test directory structure
	tmpDir := t.TempDir()
	installDir := filepath.Join(tmpDir, "test-binary", "1.0.0")
	symlinkPath := filepath.Join(tmpDir, "test-binary-link")

	// Create installation directory and a test file
	err := os.MkdirAll(installDir, 0755)
	if err != nil {
		t.Fatalf("Failed to create install dir: %v", err)
	}

	testFilePath := filepath.Join(installDir, "test-binary")
	err = os.WriteFile(testFilePath, []byte("test binary content"), 0755)
	if err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create a symlink
	err = os.Symlink(testFilePath, symlinkPath)
	if err != nil {
		t.Fatalf("Failed to create symlink: %v", err)
	}

	// Create binary in database
	binary := &database.Binary{
		UserID:        "test-binary-without-files",
		Name:          "TestBinary",
		Provider:      "github",
		ProviderPath:  "test/binary",
		Format:        ".tar.gz",
		ConfigDigest:  "sha256:test",
		ConfigVersion: 1,
	}

	err = dbService.Binaries.Create(binary)
	if err != nil {
		t.Fatalf("Failed to create binary: %v", err)
	}

	// Create installation record
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "1.0.0",
		InstalledPath:     installDir,
		SourceURL:         "https://example.com/test.tar.gz",
		FileSize:          1024,
		Checksum:          "abc123",
		ChecksumAlgorithm: "sha256",
	}

	err = dbService.Installations.Create(installation)
	if err != nil {
		t.Fatalf("Failed to create installation: %v", err)
	}

	// Create version record with symlink
	err = dbService.Versions.Set(binary.ID, installation.ID, symlinkPath)
	if err != nil {
		t.Fatalf("Failed to set version: %v", err)
	}

	// Remove binary WITHOUT file deletion
	err = RemoveBinary(binary.UserID, dbService, false)
	if err != nil {
		t.Errorf("Failed to remove binary without files: %v", err)
	}

	// Verify files still exist
	if _, err := os.Stat(installDir); os.IsNotExist(err) {
		t.Error("Install directory should still exist when removeFiles=false")
	}
	if _, err := os.Lstat(symlinkPath); os.IsNotExist(err) {
		t.Error("Symlink should still exist when removeFiles=false")
	}

	// Verify database records are deleted
	_, err = dbService.Binaries.GetByUserID(binary.UserID)
	if err == nil {
		t.Error("Binary should be deleted from database")
	}
}

func TestRemoveBinary_MissingFiles(t *testing.T) {
	dbService := setupTestDB(t)

	// Create binary in database without creating actual files
	binary := &database.Binary{
		UserID:        "test-binary-missing-files",
		Name:          "TestBinary",
		Provider:      "github",
		ProviderPath:  "test/binary",
		Format:        ".tar.gz",
		ConfigDigest:  "sha256:test",
		ConfigVersion: 1,
	}

	err := dbService.Binaries.Create(binary)
	if err != nil {
		t.Fatalf("Failed to create binary: %v", err)
	}

	// Create installation record with non-existent path
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "1.0.0",
		InstalledPath:     "/nonexistent/path/to/binary",
		SourceURL:         "https://example.com/test.tar.gz",
		FileSize:          1024,
		Checksum:          "abc123",
		ChecksumAlgorithm: "sha256",
	}

	err = dbService.Installations.Create(installation)
	if err != nil {
		t.Fatalf("Failed to create installation: %v", err)
	}

	// Create version record with non-existent symlink
	err = dbService.Versions.Set(binary.ID, installation.ID, "/nonexistent/symlink")
	if err != nil {
		t.Fatalf("Failed to set version: %v", err)
	}

	// Remove binary with file deletion - should not error on missing files
	err = RemoveBinary(binary.UserID, dbService, true)
	if err != nil {
		t.Errorf("Should not fail when files are missing: %v", err)
	}

	// Verify database records are deleted
	_, err = dbService.Binaries.GetByUserID(binary.UserID)
	if err == nil {
		t.Error("Binary should be deleted from database")
	}
}

func TestRemoveBinary_MultipleInstallations(t *testing.T) {
	dbService := setupTestDB(t)

	// Create test directory structure with multiple versions
	tmpDir := t.TempDir()
	installDir1 := filepath.Join(tmpDir, "test-binary", "1.0.0")
	installDir2 := filepath.Join(tmpDir, "test-binary", "2.0.0")
	symlinkPath := filepath.Join(tmpDir, "test-binary-link")

	// Create both installation directories
	for _, dir := range []string{installDir1, installDir2} {
		err := os.MkdirAll(dir, 0755)
		if err != nil {
			t.Fatalf("Failed to create install dir: %v", err)
		}

		testFilePath := filepath.Join(dir, "test-binary")
		err = os.WriteFile(testFilePath, []byte("test binary content"), 0755)
		if err != nil {
			t.Fatalf("Failed to create test file: %v", err)
		}
	}

	// Create a symlink to version 2.0.0
	err := os.Symlink(filepath.Join(installDir2, "test-binary"), symlinkPath)
	if err != nil {
		t.Fatalf("Failed to create symlink: %v", err)
	}

	// Create binary in database
	binary := &database.Binary{
		UserID:        "test-binary-multiple",
		Name:          "TestBinary",
		Provider:      "github",
		ProviderPath:  "test/binary",
		Format:        ".tar.gz",
		ConfigDigest:  "sha256:test",
		ConfigVersion: 1,
	}

	err = dbService.Binaries.Create(binary)
	if err != nil {
		t.Fatalf("Failed to create binary: %v", err)
	}

	// Create installation records for both versions
	installation1 := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "1.0.0",
		InstalledPath:     installDir1,
		SourceURL:         "https://example.com/test-1.0.0.tar.gz",
		FileSize:          1024,
		Checksum:          "abc123",
		ChecksumAlgorithm: "sha256",
	}

	err = dbService.Installations.Create(installation1)
	if err != nil {
		t.Fatalf("Failed to create installation1: %v", err)
	}

	installation2 := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "2.0.0",
		InstalledPath:     installDir2,
		SourceURL:         "https://example.com/test-2.0.0.tar.gz",
		FileSize:          2048,
		Checksum:          "def456",
		ChecksumAlgorithm: "sha256",
	}

	err = dbService.Installations.Create(installation2)
	if err != nil {
		t.Fatalf("Failed to create installation2: %v", err)
	}

	// Set active version to 2.0.0
	err = dbService.Versions.Set(binary.ID, installation2.ID, symlinkPath)
	if err != nil {
		t.Fatalf("Failed to set version: %v", err)
	}

	// Remove binary with file deletion
	err = RemoveBinary(binary.UserID, dbService, true)
	if err != nil {
		t.Errorf("Failed to remove binary with multiple installations: %v", err)
	}

	// Verify all installation directories are deleted
	if _, err := os.Stat(installDir1); !os.IsNotExist(err) {
		t.Error("Installation directory 1.0.0 should be deleted")
	}
	if _, err := os.Stat(installDir2); !os.IsNotExist(err) {
		t.Error("Installation directory 2.0.0 should be deleted")
	}
	if _, err := os.Lstat(symlinkPath); !os.IsNotExist(err) {
		t.Error("Symlink should be deleted")
	}

	// Verify database records are deleted
	_, err = dbService.Binaries.GetByUserID(binary.UserID)
	if err == nil {
		t.Error("Binary should be deleted from database")
	}
}

func TestAddBinaryFromURLReportsRepositoryFailure(t *testing.T) {
	dbService := setupTestDB(t)
	if err := dbService.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	_, err := AddBinaryFromURL(
		"https://github.com/owner/repo/releases/download/v1.0.0/tool_linux_amd64.zip",
		false,
		dbService,
	)
	if err == nil || !strings.Contains(err.Error(), "failed to check existing binary") {
		t.Errorf("repository failure = %v", err)
	}
}

func TestRemoveBinaryReportsPersistenceFailure(t *testing.T) {
	dbService := setupTestDB(t)
	binary := &database.Binary{
		UserID:       "protected",
		Name:         "Protected",
		Provider:     "local",
		ProviderPath: "/tmp/protected",
		Format:       "binary",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_binary_delete
BEFORE DELETE ON binaries
BEGIN
	SELECT RAISE(FAIL, 'delete blocked');
END
`); err != nil {
		t.Fatalf("create delete trigger: %v", err)
	}

	err := RemoveBinary(binary.UserID, dbService, false)
	if err == nil || !strings.Contains(err.Error(), "failed to delete binary") {
		t.Errorf("delete failure = %v", err)
	}
	if _, err := dbService.Binaries.GetByUserID(binary.UserID); err != nil {
		t.Errorf("binary was deleted despite persistence failure: %v", err)
	}
}

func TestImportBinaryRejectsInvalidInputs(t *testing.T) {
	dbService := setupTestDB(t)
	sourcePath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(sourcePath, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write source: %v", err)
	}

	_, err := ImportBinaryWithOptions(sourcePath, "tool", "not-a-github-url", "", false, false, dbService)
	if err == nil || !strings.Contains(err.Error(), "failed to parse GitHub URL") {
		t.Errorf("invalid URL error = %v", err)
	}

	_, err = ImportBinaryWithOptions(t.TempDir(), "directory", "", "", false, false, dbService)
	if err == nil || !strings.Contains(err.Error(), "path is not a regular file") {
		t.Errorf("directory input error = %v", err)
	}

	_, err = ImportBinaryWithOptions(sourcePath, "", "", "", false, false, dbService)
	if err == nil || !strings.Contains(err.Error(), "binary name cannot be empty") {
		t.Errorf("empty-name error = %v", err)
	}
}

func TestImportBinaryReportsManagedPathFailure(t *testing.T) {
	dataPath := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(dataPath, []byte("file"), 0o644); err != nil {
		t.Fatalf("write data path blocker: %v", err)
	}
	if runtime.GOOS == "windows" {
		t.Setenv("LOCALAPPDATA", dataPath)
	} else {
		t.Setenv("XDG_DATA_HOME", dataPath)
	}

	sourcePath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(sourcePath, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := ImportBinary(sourcePath, "tool", setupTestDB(t))
	if err == nil || !strings.Contains(err.Error(), "failed to determine managed path") {
		t.Errorf("managed path failure = %v", err)
	}
}

func TestImportBinaryRejectsUnsafeManagedComponents(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	source := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(source, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dataHome, "outside")
	if err := os.Mkdir(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(outside, "keep")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name    string
		version string
	}{
		{name: "tool", version: "../../outside"},
		{name: "../tool", version: "v1"},
	} {
		_, err := ImportBinaryWithOptions(source, test.name, "", test.version, false, false, setupTestDB(t))
		if err == nil || !strings.Contains(err.Error(), "invalid path component") {
			t.Errorf("import error for name %q version %q = %v", test.name, test.version, err)
		}
	}
	if content, err := os.ReadFile(marker); err != nil || string(content) != "keep" {
		t.Fatalf("outside marker = %q, error = %v", content, err)
	}
}

func TestCopyFileWrapsFilesystemErrors(t *testing.T) {
	copyErr := copyFile(filepath.Join(t.TempDir(), "missing"), filepath.Join(t.TempDir(), "dest"))
	if copyErr == nil || !strings.Contains(copyErr.Error(), "failed to open source file") {
		t.Errorf("source error = %v", copyErr)
	}

	source := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(source, []byte("content"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}
	destination := filepath.Join(t.TempDir(), "missing-parent", "destination")
	copyErr = copyFile(source, destination)
	if copyErr == nil || !strings.Contains(copyErr.Error(), "failed to create destination file") {
		t.Errorf("destination error = %v", copyErr)
	}
}
