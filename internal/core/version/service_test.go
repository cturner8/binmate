package version

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/crypto"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

func setupTestDB(t *testing.T) *repository.Service {
	return testutil.NewRepositoryService(t)
}

func createTestBinary(t *testing.T, dbService *repository.Service) *database.Binary {
	binary := &database.Binary{
		UserID:       "test-binary",
		Name:         "testbin",
		Provider:     "github",
		ProviderPath: "owner/repo",
		Format:       ".tar.gz",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}
	return binary
}

func createTestInstallation(t *testing.T, dbService *repository.Service, binaryID int64, version string) *database.Installation {
	// Create a temporary directory for the test binary
	tmpDir := t.TempDir()
	binaryPath := filepath.Join(tmpDir, "testbin")

	// Create a dummy binary file
	if err := os.WriteFile(binaryPath, []byte("#!/bin/bash\necho test"), 0755); err != nil {
		t.Fatalf("Failed to create test binary file: %v", err)
	}
	checksum, err := crypto.ComputeSHA256(binaryPath)
	if err != nil {
		t.Fatal(err)
	}

	installation := &database.Installation{
		BinaryID:          binaryID,
		Version:           version,
		InstalledPath:     binaryPath,
		SourceURL:         "https://github.com/test/test/releases/download/v1.0.0/test.tar.gz",
		FileSize:          100,
		Checksum:          checksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(installation); err != nil {
		t.Fatalf("Failed to create test installation: %v", err)
	}
	return installation
}

func TestGetActiveVersion(t *testing.T) {
	dbService := setupTestDB(t)

	binary := createTestBinary(t, dbService)

	// Initially, no active version
	_, err := GetActiveVersion(binary.UserID, dbService)
	if err == nil {
		t.Error("Expected error for no active version, got none")
	}

	// Create an installation
	installation := createTestInstallation(t, dbService, binary.ID, "v1.0.0")

	// Set it as active
	tmpDir := t.TempDir()
	symlinkPath := filepath.Join(tmpDir, "testbin-link")
	if err := dbService.Versions.Set(binary.ID, installation.ID, symlinkPath); err != nil {
		t.Fatalf("Failed to set active version: %v", err)
	}

	// Now should get active version
	activeVersion, err := GetActiveVersion(binary.UserID, dbService)
	if err != nil {
		t.Errorf("Failed to get active version: %v", err)
	}
	if activeVersion == nil {
		t.Fatal("Expected active version but got nil")
	}
	if activeVersion.InstallationID != installation.ID {
		t.Errorf("Expected installation ID %d, got %d", installation.ID, activeVersion.InstallationID)
	}
}

func TestListVersions(t *testing.T) {
	dbService := setupTestDB(t)

	binary := createTestBinary(t, dbService)

	// Initially empty
	versions, err := ListVersions(binary.UserID, dbService)
	if err != nil {
		t.Fatalf("Failed to list versions: %v", err)
	}
	if len(versions) != 0 {
		t.Errorf("Expected 0 versions, got %d", len(versions))
	}

	// Add two installations
	createTestInstallation(t, dbService, binary.ID, "v1.0.0")
	createTestInstallation(t, dbService, binary.ID, "v2.0.0")

	// Now should have 2
	versions, err = ListVersions(binary.UserID, dbService)
	if err != nil {
		t.Fatalf("Failed to list versions after add: %v", err)
	}
	if len(versions) != 2 {
		t.Errorf("Expected 2 versions, got %d", len(versions))
	}
}

func TestListVersions_NotFound(t *testing.T) {
	dbService := setupTestDB(t)

	_, err := ListVersions("nonexistent", dbService)
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestSwitchVersion(t *testing.T) {
	dbService := setupTestDB(t)

	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	alias := "active-tool"
	binary.InstallPath = &installPath
	binary.Alias = &alias
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatalf("Failed to update binary paths: %v", err)
	}

	installation1 := createTestInstallation(t, dbService, binary.ID, "v1.0.0")
	installation2 := createTestInstallation(t, dbService, binary.ID, "v2.0.0")
	if err := SwitchVersion(binary.UserID, "v1.0.0", dbService); err != nil {
		t.Fatalf("SwitchVersion v1.0.0: %v", err)
	}

	if err := SwitchVersion(binary.UserID, "v2.0.0", dbService); err != nil {
		t.Fatalf("SwitchVersion v2.0.0: %v", err)
	}

	activeVersion, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatalf("get active version: %v", err)
	}
	if activeVersion.InstallationID != installation2.ID {
		t.Errorf("active installation = %d, want %d", activeVersion.InstallationID, installation2.ID)
	}
	wantSymlink := filepath.Join(installPath, alias)
	if activeVersion.SymlinkPath != wantSymlink {
		t.Errorf("symlink path = %q, want %q", activeVersion.SymlinkPath, wantSymlink)
	}
	target, err := os.Readlink(wantSymlink)
	if err != nil {
		t.Fatalf("read active symlink: %v", err)
	}
	if target != installation2.InstalledPath {
		t.Errorf("symlink target = %q, want %q", target, installation2.InstalledPath)
	}
	if target == installation1.InstalledPath {
		t.Error("symlink still points to the previous installation")
	}
}

func TestSwitchVersionKeepsInstallationAtLinkPath(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}
	installedPath := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(installedPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	checksum, err := crypto.ComputeSHA256(installedPath)
	if err != nil {
		t.Fatal(err)
	}
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1",
		InstalledPath:     installedPath,
		SourceURL:         "local",
		Checksum:          checksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(installation); err != nil {
		t.Fatal(err)
	}
	if err := SwitchVersion(binary.UserID, installation.Version, dbService); err != nil {
		t.Fatalf("SwitchVersion: %v", err)
	}
	active, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatal(err)
	}
	if active.InstallationID != installation.ID || active.SymlinkPath != "" {
		t.Errorf("active installation = %d, symlink path = %q", active.InstallationID, active.SymlinkPath)
	}
	if content, err := os.ReadFile(installedPath); err != nil || string(content) != "binary" {
		t.Fatalf("binary content = %q, error = %v", content, err)
	}
}

func TestSwitchVersionDoesNotOverwriteAnotherInPlaceInstallation(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	inPlacePath := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(inPlacePath, []byte("version one"), 0o755); err != nil {
		t.Fatal(err)
	}
	inPlaceChecksum, err := crypto.ComputeSHA256(inPlacePath)
	if err != nil {
		t.Fatal(err)
	}
	inPlace := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1",
		InstalledPath:     inPlacePath,
		SourceURL:         "local",
		Checksum:          inPlaceChecksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(inPlace); err != nil {
		t.Fatal(err)
	}

	versionTwoPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(versionTwoPath, []byte("version two"), 0o755); err != nil {
		t.Fatal(err)
	}
	versionTwoChecksum, err := crypto.ComputeSHA256(versionTwoPath)
	if err != nil {
		t.Fatal(err)
	}
	versionTwo := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v2",
		InstalledPath:     versionTwoPath,
		SourceURL:         "local",
		Checksum:          versionTwoChecksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(versionTwo); err != nil {
		t.Fatal(err)
	}

	if err := SwitchVersion(binary.UserID, "v2", dbService); err == nil {
		t.Fatal("expected switching to preserve the in-place installation")
	}
	if content, err := os.ReadFile(inPlacePath); err != nil || string(content) != "version one" {
		t.Fatalf("in-place content = %q, error = %v", content, err)
	}
	if info, err := os.Lstat(inPlacePath); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("in-place path is not a regular file: info=%v, error=%v", info, err)
	}
}

func TestSwitchVersionDoesNotOverwriteInPlaceSymlink(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	vendorPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(vendorPath, []byte("version one"), 0o755); err != nil {
		t.Fatal(err)
	}
	inPlacePath := filepath.Join(installPath, binary.Name)
	if err := os.Symlink(vendorPath, inPlacePath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	v1Checksum, err := crypto.ComputeSHA256(vendorPath)
	if err != nil {
		t.Fatal(err)
	}
	inPlace := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1",
		InstalledPath:     inPlacePath,
		Checksum:          v1Checksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(inPlace); err != nil {
		t.Fatal(err)
	}

	managedPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(managedPath, []byte("version two"), 0o755); err != nil {
		t.Fatal(err)
	}
	managedChecksum, err := crypto.ComputeSHA256(managedPath)
	if err != nil {
		t.Fatal(err)
	}
	managed := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v2",
		InstalledPath:     managedPath,
		Checksum:          managedChecksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(managed); err != nil {
		t.Fatal(err)
	}
	if err := dbService.Versions.Set(binary.ID, inPlace.ID, ""); err != nil {
		t.Fatal(err)
	}

	err = SwitchVersion(binary.UserID, managed.Version, dbService)
	if err == nil || !strings.Contains(err.Error(), "overwrite in-place") {
		t.Fatalf("SwitchVersion error = %v, want in-place protection", err)
	}
	target, err := os.Readlink(inPlacePath)
	if err != nil || target != vendorPath {
		t.Fatalf("in-place symlink = %q, error = %v", target, err)
	}

	if err := SwitchVersion(binary.UserID, inPlace.Version, dbService); err != nil {
		t.Fatalf("reactivate in-place symlink: %v", err)
	}
}

func TestSwitchVersionAllowsSelectedSharedPath(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	sharedPath := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(sharedPath, []byte("shared version"), 0o755); err != nil {
		t.Fatal(err)
	}
	checksum, err := crypto.ComputeSHA256(sharedPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"v1", "v2"} {
		installation := &database.Installation{
			BinaryID:          binary.ID,
			Version:           version,
			InstalledPath:     sharedPath,
			SourceURL:         "local",
			Checksum:          checksum,
			ChecksumAlgorithm: "SHA256",
		}
		if err := dbService.Installations.Create(installation); err != nil {
			t.Fatal(err)
		}
	}

	if err := SwitchVersion(binary.UserID, "v2", dbService); err != nil {
		t.Fatalf("SwitchVersion selected shared path: %v", err)
	}
	active, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := dbService.Installations.Get(binary.ID, "v2")
	if err != nil {
		t.Fatal(err)
	}
	if active.InstallationID != selected.ID {
		t.Errorf("active installation = %d, want %d", active.InstallationID, selected.ID)
	}
	if info, err := os.Lstat(sharedPath); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("shared path is not a regular file: info=%v, error=%v", info, err)
	}
}

func TestSwitchVersionAllowsDistinctHardLinkAtDestination(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	inPlacePath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(inPlacePath, []byte("version one"), 0o755); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(installPath, binary.Name)
	if err := os.Link(inPlacePath, destination); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	selectedPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(selectedPath, []byte("version two"), 0o755); err != nil {
		t.Fatal(err)
	}

	for version, path := range map[string]string{
		"v1": inPlacePath,
		"v2": selectedPath,
	} {
		checksum, err := crypto.ComputeSHA256(path)
		if err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:          binary.ID,
			Version:           version,
			InstalledPath:     path,
			SourceURL:         "local",
			Checksum:          checksum,
			ChecksumAlgorithm: "SHA256",
		}
		if err := dbService.Installations.Create(installation); err != nil {
			t.Fatal(err)
		}
	}

	if err := SwitchVersion(binary.UserID, "v2", dbService); err != nil {
		t.Fatalf("SwitchVersion with distinct hard link: %v", err)
	}
	if content, err := os.ReadFile(inPlacePath); err != nil || string(content) != "version one" {
		t.Fatalf("in-place hard link = %q, error = %v", content, err)
	}
	info, err := os.Lstat(destination)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("destination was not replaced with a symlink")
	}
}

func TestSwitchVersionAllowsSelectedHardLinkAtDestination(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	destination := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(destination, []byte("shared version"), 0o755); err != nil {
		t.Fatal(err)
	}
	selectedPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.Link(destination, selectedPath); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	checksum, err := crypto.ComputeSHA256(destination)
	if err != nil {
		t.Fatal(err)
	}

	inPlace := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1",
		InstalledPath:     destination,
		SourceURL:         "local",
		Checksum:          checksum,
		ChecksumAlgorithm: "SHA256",
	}
	selected := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v2",
		InstalledPath:     selectedPath,
		SourceURL:         "local",
		Checksum:          checksum,
		ChecksumAlgorithm: "SHA256",
	}
	for _, installation := range []*database.Installation{inPlace, selected} {
		if err := dbService.Installations.Create(installation); err != nil {
			t.Fatal(err)
		}
	}

	if err := SwitchVersion(binary.UserID, selected.Version, dbService); err != nil {
		t.Fatalf("SwitchVersion selected hard link: %v", err)
	}
	active, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatal(err)
	}
	if active.InstallationID != selected.ID || active.SymlinkPath != destination {
		t.Errorf("active version = %+v, want installation %d at %q", active, selected.ID, destination)
	}
	info, err := os.Lstat(destination)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Fatal("destination was replaced despite already being the selected file")
	}
}

func TestSwitchVersionPersistsRelativeInstallPath(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installation1 := createTestInstallation(t, dbService, binary.ID, "v1")
	installation2 := createTestInstallation(t, dbService, binary.ID, "v2")
	relativeInstallPath := "bin"
	binary.InstallPath = &relativeInstallPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	originalDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	firstDirectory := t.TempDir()
	if err := os.Chdir(firstDirectory); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(originalDirectory)
	})

	if err := SwitchVersion(binary.UserID, installation1.Version, dbService); err != nil {
		t.Fatalf("first switch: %v", err)
	}
	persisted, err := dbService.Binaries.Get(binary.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantInstallPath := filepath.Join(firstDirectory, relativeInstallPath)
	if persisted.InstallPath == nil || *persisted.InstallPath != wantInstallPath {
		t.Fatalf("persisted install path = %v, want %q", persisted.InstallPath, wantInstallPath)
	}

	secondDirectory := t.TempDir()
	if err := os.Chdir(secondDirectory); err != nil {
		t.Fatal(err)
	}
	if err := SwitchVersion(binary.UserID, installation2.Version, dbService); err != nil {
		t.Fatalf("second switch: %v", err)
	}
	activePath := filepath.Join(wantInstallPath, binary.Name)
	target, err := os.Readlink(activePath)
	if err != nil || target != installation2.InstalledPath {
		t.Fatalf("active target = %q, error = %v", target, err)
	}
}

func TestSwitchVersionPreservesInstallPathSymlinkDotDotSemantics(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	childDir := filepath.Join(realDir, "child")
	aliasDir := filepath.Join(root, "alias")
	for _, directory := range []string{childDir, aliasDir} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linkPath := filepath.Join(aliasDir, "link")
	if err := os.Symlink(childDir, linkPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	rawInstallPath := linkPath + string(os.PathSeparator) + ".."
	binary.InstallPath = &rawInstallPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	installation2 := createTestInstallation(t, dbService, binary.ID, "v2")
	destination := filepath.Join(realDir, binary.Name)
	vendorPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(vendorPath, []byte("in-place"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(vendorPath, destination); err != nil {
		t.Fatal(err)
	}
	inPlace := &database.Installation{
		BinaryID:      binary.ID,
		Version:       "v0",
		InstalledPath: rawInstallPath + string(os.PathSeparator) + binary.Name,
	}
	if err := dbService.Installations.Create(inPlace); err != nil {
		t.Fatal(err)
	}

	err := SwitchVersion(binary.UserID, installation2.Version, dbService)
	if err == nil || !strings.Contains(err.Error(), "overwrite in-place") {
		t.Fatalf("switch error = %v, want in-place protection", err)
	}
	if _, err := os.Readlink(destination); err != nil {
		t.Fatalf("destination symlink removed: %v", err)
	}
	lexicalDestination := filepath.Join(aliasDir, binary.Name)
	if _, err := os.Lstat(lexicalDestination); !os.IsNotExist(err) {
		t.Fatalf("activation touched lexical path %q: %v", lexicalDestination, err)
	}
}

func TestCreateAndActivateInstallation(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := dbService.Binaries.Update(binary); err != nil {
			t.Fatal(err)
		}
		installedPath := filepath.Join(t.TempDir(), binary.Name)
		if err := os.WriteFile(installedPath, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: installedPath,
		}

		link, err := CreateAndActivateInstallation(binary, installation, dbService)
		if err != nil {
			t.Fatalf("CreateAndActivateInstallation: %v", err)
		}
		if installation.ID == 0 {
			t.Fatal("installation was not persisted")
		}
		if link != filepath.Join(installPath, binary.Name) {
			t.Errorf("active link = %q", link)
		}
		if persisted, err := dbService.Installations.Get(binary.ID, installation.Version); err != nil || persisted.ID != installation.ID {
			t.Fatalf("persisted installation = %+v, error = %v", persisted, err)
		}
	})

	t.Run("persistence failure", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_installation_insert
BEFORE INSERT ON installations
BEGIN
	SELECT RAISE(FAIL, 'installation insert blocked');
END
`); err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{BinaryID: binary.ID, Version: "v1"}

		_, err := CreateAndActivateInstallation(binary, installation, dbService)
		if err == nil || !strings.Contains(err.Error(), "failed to save installation") {
			t.Fatalf("create error = %v", err)
		}
	})

	t.Run("path resolution failure", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installation := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: filepath.Join(t.TempDir(), "missing"),
		}

		_, err := CreateAndActivateInstallation(binary, installation, dbService)
		if err == nil || !strings.Contains(err.Error(), "failed to resolve installation path") {
			t.Fatalf("path resolution error = %v", err)
		}
		if _, err := dbService.Installations.Get(binary.ID, installation.Version); err != database.ErrNotFound {
			t.Fatalf("installation error = %v, want not found", err)
		}
	})

	t.Run("activation failure rolls back installation", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := dbService.Binaries.Update(binary); err != nil {
			t.Fatal(err)
		}
		inPlacePath := filepath.Join(installPath, binary.Name)
		if err := os.WriteFile(inPlacePath, []byte("in-place"), 0o755); err != nil {
			t.Fatal(err)
		}
		previous := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: inPlacePath,
		}
		if err := dbService.Installations.Create(previous); err != nil {
			t.Fatal(err)
		}
		selectedPath := filepath.Join(t.TempDir(), binary.Name)
		if err := os.WriteFile(selectedPath, []byte("selected"), 0o755); err != nil {
			t.Fatal(err)
		}
		selected := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v2",
			InstalledPath: selectedPath,
		}

		_, err := CreateAndActivateInstallation(binary, selected, dbService)
		if err == nil || !strings.Contains(err.Error(), "overwrite in-place") {
			t.Fatalf("activation error = %v", err)
		}
		if _, err := dbService.Installations.Get(binary.ID, selected.Version); err != database.ErrNotFound {
			t.Fatalf("rolled back installation error = %v", err)
		}
	})

	t.Run("rollback failure is reported", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := dbService.Binaries.Update(binary); err != nil {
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
CREATE TRIGGER prevent_installation_delete
BEFORE DELETE ON installations
BEGIN
	SELECT RAISE(FAIL, 'installation delete blocked');
END
`); err != nil {
			t.Fatal(err)
		}
		selectedPath := filepath.Join(t.TempDir(), binary.Name)
		if err := os.WriteFile(selectedPath, []byte("selected"), 0o755); err != nil {
			t.Fatal(err)
		}
		selected := &database.Installation{BinaryID: binary.ID, Version: "v2", InstalledPath: selectedPath}

		_, err := CreateAndActivateInstallation(binary, selected, dbService)
		if err == nil ||
			!strings.Contains(err.Error(), "overwrite in-place") ||
			!strings.Contains(err.Error(), "failed to remove unactivated installation") {
			t.Fatalf("rollback error = %v", err)
		}
		if CanRemoveManagedInstallation(err) {
			t.Fatal("payload removal should be disabled when rollback fails")
		}
	})

	t.Run("filesystem rollback failure retains installation", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installedPath := filepath.Join(t.TempDir(), binary.Name)
		if err := os.WriteFile(installedPath, []byte("selected"), 0o755); err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: installedPath,
		}
		if err := dbService.Installations.Create(installation); err != nil {
			t.Fatal(err)
		}
		if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_version_insert_during_restore_failure
BEFORE INSERT ON versions
BEGIN
	SELECT RAISE(FAIL, 'version insert blocked');
END
`); err != nil {
			t.Fatal(err)
		}
		activePath := filepath.Join(t.TempDir(), binary.Name)
		if err := os.Mkdir(activePath, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(activePath, "child"), []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
		snapshot := &activationSnapshot{path: activePath}

		_, activationErr := persistActiveInstallation(
			binary, installation, activePath, snapshot, dbService,
		)
		if activationErr == nil ||
			!strings.Contains(activationErr.Error(), "version insert blocked") ||
			!strings.Contains(activationErr.Error(), "failed to remove new active path") {
			t.Fatalf("activation error = %v", activationErr)
		}
		var restoreFailure *activationRollbackFailure
		if !errors.As(activationErr, &restoreFailure) {
			t.Fatalf("activation error did not report rollback failure: %v", activationErr)
		}

		err := rollbackFailedInstallation(installation, dbService, activationErr)
		if CanRemoveManagedInstallation(err) {
			t.Fatal("payload removal should be disabled when filesystem rollback fails")
		}
		if _, err := dbService.Installations.Get(binary.ID, installation.Version); err != nil {
			t.Fatalf("installation row was lost after rollback failure: %v", err)
		}
		if content, err := os.ReadFile(installation.InstalledPath); err != nil || string(content) != "selected" {
			t.Fatalf("managed payload = %q, error = %v", content, err)
		}
	})

	t.Run("persists stable resolved path", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		root := t.TempDir()
		installPath := filepath.Join(root, "bin")
		if err := os.MkdirAll(installPath, 0o755); err != nil {
			t.Fatal(err)
		}
		binary.InstallPath = &installPath
		if err := dbService.Binaries.Update(binary); err != nil {
			t.Fatal(err)
		}
		versionsDir := filepath.Join(root, "versions")
		childDir := filepath.Join(versionsDir, "child")
		if err := os.MkdirAll(childDir, 0o755); err != nil {
			t.Fatal(err)
		}
		resolvedPath := filepath.Join(versionsDir, binary.Name)
		if err := os.WriteFile(resolvedPath, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		destination := filepath.Join(installPath, binary.Name)
		if err := os.Symlink(childDir, destination); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		source := destination + string(os.PathSeparator) + ".." + string(os.PathSeparator) + binary.Name
		checksum, err := crypto.ComputeSHA256(source)
		if err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:          binary.ID,
			Version:           "v1",
			InstalledPath:     source,
			Checksum:          checksum,
			ChecksumAlgorithm: "SHA256",
		}

		link, err := CreateAndActivateInstallation(binary, installation, dbService)
		if err != nil {
			t.Fatalf("CreateAndActivateInstallation: %v", err)
		}
		if installation.InstalledPath != resolvedPath {
			t.Errorf("stored path = %q, want %q", installation.InstalledPath, resolvedPath)
		}
		if err := dbService.Versions.Set(binary.ID, installation.ID, link); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if err := SwitchVersion(binary.UserID, installation.Version, dbService); err != nil {
				t.Fatalf("repeat switch %d: %v", i+1, err)
			}
		}
	})

	t.Run("version persistence failure rolls back installation and link", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := dbService.Binaries.Update(binary); err != nil {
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
		installedPath := filepath.Join(t.TempDir(), binary.Name)
		if err := os.WriteFile(installedPath, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: installedPath,
		}

		_, err := CreateAndActivateInstallation(binary, installation, dbService)
		if err == nil || !strings.Contains(err.Error(), "version insert blocked") {
			t.Fatalf("activation error = %v", err)
		}
		if _, err := dbService.Installations.Get(binary.ID, installation.Version); err != database.ErrNotFound {
			t.Fatalf("installation error = %v, want not found", err)
		}
		if _, err := os.Lstat(filepath.Join(installPath, binary.Name)); !os.IsNotExist(err) {
			t.Fatalf("active path remains after rollback: %v", err)
		}
	})
}

func TestSetActiveInstallationReportsValidationFailures(t *testing.T) {
	t.Run("missing checksum algorithm", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installedPath := filepath.Join(t.TempDir(), binary.Name)
		if err := os.WriteFile(installedPath, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: installedPath,
			Checksum:      "checksum",
		}

		_, err := SetActiveInstallation(binary, installation, dbService)
		if err == nil || !strings.Contains(err.Error(), "checksum algorithm is missing") {
			t.Fatalf("checksum error = %v", err)
		}
	})

	t.Run("selected path missing", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := os.WriteFile(filepath.Join(installPath, binary.Name), []byte("active"), 0o755); err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: filepath.Join(t.TempDir(), "missing"),
		}

		_, err := SetActiveInstallation(binary, installation, dbService)
		if err == nil || !strings.Contains(err.Error(), "unable to resolve version path") {
			t.Fatalf("selected path error = %v", err)
		}
	})

	t.Run("install target cannot be inspected", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := filepath.Join(t.TempDir(), "not-a-directory")
		if err := os.WriteFile(installPath, []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		binary.InstallPath = &installPath
		installation := &database.Installation{BinaryID: binary.ID, Version: "v1"}

		_, err := SetActiveInstallation(binary, installation, dbService)
		if err == nil || !strings.Contains(err.Error(), "unable to create install path") {
			t.Fatalf("target inspection error = %v", err)
		}
	})

	t.Run("installation list failure", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := os.WriteFile(filepath.Join(installPath, binary.Name), []byte("active"), 0o755); err != nil {
			t.Fatal(err)
		}
		selectedPath := filepath.Join(t.TempDir(), binary.Name)
		if err := os.WriteFile(selectedPath, []byte("selected"), 0o755); err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: selectedPath,
		}
		if err := dbService.Close(); err != nil {
			t.Fatal(err)
		}

		_, err := SetActiveInstallation(binary, installation, dbService)
		if err == nil || !strings.Contains(err.Error(), "failed to list installed versions") {
			t.Fatalf("installation list error = %v", err)
		}
	})

	t.Run("non-regular selected path", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installation := &database.Installation{
			BinaryID:      binary.ID,
			Version:       "v1",
			InstalledPath: t.TempDir(),
		}

		_, err := SetActiveInstallation(binary, installation, dbService)
		if err == nil || !strings.Contains(err.Error(), "version path is not a regular file") {
			t.Fatalf("selected type error = %v", err)
		}
	})
}

func TestSwitchVersionRejectsSymlinkToInPlaceInstallation(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	inPlacePath := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(inPlacePath, []byte("version one"), 0o755); err != nil {
		t.Fatal(err)
	}
	recordedPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.Symlink(inPlacePath, recordedPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	selectedPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(selectedPath, []byte("version two"), 0o755); err != nil {
		t.Fatal(err)
	}

	for version, path := range map[string]string{
		"v1": recordedPath,
		"v2": selectedPath,
	} {
		checksum, err := crypto.ComputeSHA256(path)
		if err != nil {
			t.Fatal(err)
		}
		installation := &database.Installation{
			BinaryID:          binary.ID,
			Version:           version,
			InstalledPath:     path,
			SourceURL:         "local",
			Checksum:          checksum,
			ChecksumAlgorithm: "SHA256",
		}
		if err := dbService.Installations.Create(installation); err != nil {
			t.Fatal(err)
		}
	}

	err := SwitchVersion(binary.UserID, "v2", dbService)
	if err == nil || !strings.Contains(err.Error(), "overwrite in-place") {
		t.Fatalf("SwitchVersion error = %v, want in-place protection", err)
	}
	if content, err := os.ReadFile(inPlacePath); err != nil || string(content) != "version one" {
		t.Fatalf("in-place content = %q, error = %v", content, err)
	}
}

func TestSwitchVersionRejectsInstallationWhoseContentChanged(t *testing.T) {
	dbService := setupTestDB(t)
	binary := createTestBinary(t, dbService)
	installPath := t.TempDir()
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}

	v1Path := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(v1Path, []byte("version one"), 0o755); err != nil {
		t.Fatal(err)
	}
	v1Checksum, err := crypto.ComputeSHA256(v1Path)
	if err != nil {
		t.Fatal(err)
	}
	v1 := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1",
		InstalledPath:     v1Path,
		SourceURL:         "local",
		Checksum:          v1Checksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(v1); err != nil {
		t.Fatal(err)
	}

	v2Path := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(v2Path, []byte("version two"), 0o755); err != nil {
		t.Fatal(err)
	}
	v2Checksum, err := crypto.ComputeSHA256(v2Path)
	if err != nil {
		t.Fatal(err)
	}
	v2 := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v2",
		InstalledPath:     v2Path,
		SourceURL:         "local",
		Checksum:          v2Checksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(v2); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(v1Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(v2Path, v1Path); err != nil {
		t.Fatal(err)
	}
	if err := dbService.Versions.Set(binary.ID, v2.ID, v1Path); err != nil {
		t.Fatal(err)
	}
	if err := SwitchVersion(binary.UserID, "v1", dbService); err == nil {
		t.Fatal("expected switch to reject the path containing different version contents")
	}
	active, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatal(err)
	}
	if active.InstallationID != v2.ID {
		t.Errorf("active installation = %d, want v2 ID %d", active.InstallationID, v2.ID)
	}
}

func TestSwitchVersionRestoresFilesystemWhenVersionWriteFails(t *testing.T) {
	t.Run("previous symlink", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := dbService.Binaries.Update(binary); err != nil {
			t.Fatal(err)
		}
		previous := createTestInstallation(t, dbService, binary.ID, "v1")
		selected := createTestInstallation(t, dbService, binary.ID, "v2")
		if err := SwitchVersion(binary.UserID, previous.Version, dbService); err != nil {
			t.Fatal(err)
		}
		if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_version_update
BEFORE UPDATE ON versions
BEGIN
	SELECT RAISE(FAIL, 'version update blocked');
END
`); err != nil {
			t.Fatal(err)
		}

		err := SwitchVersion(binary.UserID, selected.Version, dbService)
		if err == nil || !strings.Contains(err.Error(), "version update blocked") {
			t.Fatalf("SwitchVersion error = %v", err)
		}
		activePath := filepath.Join(installPath, binary.Name)
		target, err := os.Readlink(activePath)
		if err != nil || target != previous.InstalledPath {
			t.Fatalf("active target = %q, error = %v", target, err)
		}
		active, err := dbService.Versions.Get(binary.ID)
		if err != nil || active.InstallationID != previous.ID {
			t.Fatalf("active version = %+v, error = %v", active, err)
		}
	})

	t.Run("absent destination", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := dbService.Binaries.Update(binary); err != nil {
			t.Fatal(err)
		}
		installation := createTestInstallation(t, dbService, binary.ID, "v1")
		if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_version_insert
BEFORE INSERT ON versions
BEGIN
	SELECT RAISE(FAIL, 'version insert blocked');
END
`); err != nil {
			t.Fatal(err)
		}

		err := SwitchVersion(binary.UserID, installation.Version, dbService)
		if err == nil || !strings.Contains(err.Error(), "version insert blocked") {
			t.Fatalf("SwitchVersion error = %v", err)
		}
		if _, err := os.Lstat(filepath.Join(installPath, binary.Name)); !os.IsNotExist(err) {
			t.Fatalf("new active path remains after rollback: %v", err)
		}
		if _, err := dbService.Versions.Get(binary.ID); err != database.ErrNotFound {
			t.Fatalf("active version error = %v, want not found", err)
		}
	})

	t.Run("regular file and hard link", func(t *testing.T) {
		dbService := setupTestDB(t)
		binary := createTestBinary(t, dbService)
		installPath := t.TempDir()
		binary.InstallPath = &installPath
		if err := dbService.Binaries.Update(binary); err != nil {
			t.Fatal(err)
		}
		destination := filepath.Join(installPath, binary.Name)
		if err := os.WriteFile(destination, []byte("original"), 0o640); err != nil {
			t.Fatal(err)
		}
		originalLink := filepath.Join(t.TempDir(), "original-link")
		if err := os.Link(destination, originalLink); err != nil {
			t.Skipf("hard links unavailable: %v", err)
		}
		installation := createTestInstallation(t, dbService, binary.ID, "v1")
		if _, err := dbService.DB.Exec(`
CREATE TRIGGER prevent_version_insert
BEFORE INSERT ON versions
BEGIN
	SELECT RAISE(FAIL, 'version insert blocked');
END
`); err != nil {
			t.Fatal(err)
		}

		err := SwitchVersion(binary.UserID, installation.Version, dbService)
		if err == nil || !strings.Contains(err.Error(), "version insert blocked") {
			t.Fatalf("SwitchVersion error = %v", err)
		}
		restored, err := os.Stat(destination)
		if err != nil {
			t.Fatal(err)
		}
		original, err := os.Stat(originalLink)
		if err != nil {
			t.Fatal(err)
		}
		if !os.SameFile(restored, original) {
			t.Fatal("regular file restoration did not preserve the original inode")
		}
	})
}

func TestSameResolvedPath(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "tool")
	if err := os.WriteFile(target, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("same absolute path", func(t *testing.T) {
		same, err := sameResolvedPath(target, target)
		if err != nil {
			t.Fatal(err)
		}
		if !same {
			t.Fatal("identical paths should resolve to the same path")
		}
	})

	t.Run("relative and absolute path", func(t *testing.T) {
		workingDirectory, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		relative, err := filepath.Rel(workingDirectory, target)
		if err != nil {
			t.Fatal(err)
		}
		same, err := sameResolvedPath(relative, target)
		if err != nil {
			t.Fatal(err)
		}
		if !same {
			t.Fatal("relative and absolute paths should resolve to the same path")
		}
	})

	t.Run("symlink and target", func(t *testing.T) {
		link := filepath.Join(root, "tool-link")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		same, err := sameResolvedPath(link, target)
		if err != nil {
			t.Fatal(err)
		}
		if !same {
			t.Fatal("symlink and target should resolve to the same path")
		}
	})

	t.Run("distinct hard links", func(t *testing.T) {
		hardLink := filepath.Join(root, "tool-hardlink")
		if err := os.Link(target, hardLink); err != nil {
			t.Skipf("hard links unavailable: %v", err)
		}
		same, err := sameResolvedPath(hardLink, target)
		if err != nil {
			t.Fatal(err)
		}
		if same {
			t.Fatal("distinct hard-link pathnames should not be treated as the same path")
		}
	})

	t.Run("missing path", func(t *testing.T) {
		_, err := sameResolvedPath(target, filepath.Join(root, "missing"))
		if err == nil {
			t.Fatal("expected an error for a missing path")
		}
	})

	t.Run("missing first path", func(t *testing.T) {
		_, err := sameResolvedPath(filepath.Join(root, "missing"), target)
		if err == nil {
			t.Fatal("expected an error for a missing first path")
		}
	})
}

func TestSameResolvedPathWindowsCaseInsensitive(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path comparison")
	}

	root := t.TempDir()
	lowerPath := filepath.Join(root, "tool.exe")
	if err := os.WriteFile(lowerPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	upperPath := filepath.Join(root, "TOOL.EXE")
	same, err := sameResolvedPath(lowerPath, upperPath)
	if err != nil {
		t.Fatal(err)
	}
	if !same {
		t.Fatal("Windows paths differing only by case should resolve to the same path")
	}
}

func TestSameResolvedPathCaseInsensitiveFilesystem(t *testing.T) {
	root := t.TempDir()
	upperPath := filepath.Join(root, "TOOL")
	if err := os.WriteFile(upperPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	lowerPath := filepath.Join(root, "tool")
	if _, err := os.Stat(lowerPath); err != nil {
		t.Skip("filesystem is case-sensitive")
	}

	same, err := sameResolvedPath(lowerPath, upperPath)
	if err != nil {
		t.Fatal(err)
	}
	if !same {
		t.Fatal("paths differing only by case should identify the same directory entry")
	}
}

func TestSwitchVersion_NotFound(t *testing.T) {
	dbService := setupTestDB(t)

	err := SwitchVersion("nonexistent", "v1.0.0", dbService)
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestSwitchVersion_VersionNotInstalled(t *testing.T) {
	dbService := setupTestDB(t)

	binary := createTestBinary(t, dbService)

	err := SwitchVersion(binary.UserID, "v99.0.0", dbService)
	if err == nil {
		t.Error("Expected error for non-installed version, got none")
	}
}

func TestSetActiveVersion_MultipleSwitch(t *testing.T) {
	// Create test directories
	tmpDir := t.TempDir()
	binDir := filepath.Join(tmpDir, "bin")
	installDir1 := filepath.Join(tmpDir, "v1.0.0")
	installDir2 := filepath.Join(tmpDir, "v2.0.0")

	// Create bin directory
	if err := os.MkdirAll(binDir, 0755); err != nil {
		t.Fatalf("Failed to create bin directory: %v", err)
	}

	// Create test binary files
	binary1 := filepath.Join(installDir1, "testbin")
	binary2 := filepath.Join(installDir2, "testbin")
	if err := os.MkdirAll(installDir1, 0755); err != nil {
		t.Fatalf("Failed to create install dir 1: %v", err)
	}
	if err := os.MkdirAll(installDir2, 0755); err != nil {
		t.Fatalf("Failed to create install dir 2: %v", err)
	}
	if err := os.WriteFile(binary1, []byte("#!/bin/bash\necho v1"), 0755); err != nil {
		t.Fatalf("Failed to create test binary 1: %v", err)
	}
	if err := os.WriteFile(binary2, []byte("#!/bin/bash\necho v2"), 0755); err != nil {
		t.Fatalf("Failed to create test binary 2: %v", err)
	}

	// Test switching from v1 to v2
	symlinkPath1, err := SetActiveVersion(binary1, binDir, "testbin", nil)
	if err != nil {
		t.Fatalf("Failed to set active version to v1: %v", err)
	}

	expectedSymlink := filepath.Join(binDir, "testbin")
	if symlinkPath1 != expectedSymlink {
		t.Errorf("Expected symlink path %s, got %s", expectedSymlink, symlinkPath1)
	}

	// Verify symlink points to v1
	target, err := os.Readlink(symlinkPath1)
	if err != nil {
		t.Fatalf("Failed to read symlink: %v", err)
	}
	if target != binary1 {
		t.Errorf("Expected symlink to point to %s, got %s", binary1, target)
	}

	// Now switch to v2 - this is where the bug would occur
	symlinkPath2, err := SetActiveVersion(binary2, binDir, "testbin", nil)
	if err != nil {
		t.Fatalf("Failed to set active version to v2: %v", err)
	}

	if symlinkPath2 != expectedSymlink {
		t.Errorf("Expected symlink path %s, got %s", expectedSymlink, symlinkPath2)
	}

	// Verify symlink now points to v2
	target, err = os.Readlink(symlinkPath2)
	if err != nil {
		t.Fatalf("Failed to read symlink after switch: %v", err)
	}
	if target != binary2 {
		t.Errorf("Expected symlink to point to %s after switch, got %s", binary2, target)
	}

	// Switch back to v1 to test multiple switches
	symlinkPath3, err := SetActiveVersion(binary1, binDir, "testbin", nil)
	if err != nil {
		t.Fatalf("Failed to set active version back to v1: %v", err)
	}

	// Verify symlink points to v1 again
	target, err = os.Readlink(symlinkPath3)
	if err != nil {
		t.Fatalf("Failed to read symlink after second switch: %v", err)
	}
	if target != binary1 {
		t.Errorf("Expected symlink to point to %s after second switch, got %s", binary1, target)
	}
}

func TestSetActiveVersion_NewInstall(t *testing.T) {
	// Create test directories
	tmpDir := t.TempDir()
	binDir := filepath.Join(tmpDir, "bin")
	installDir := filepath.Join(tmpDir, "v1.0.0")

	// Create test binary file
	binary := filepath.Join(installDir, "testbin")
	if err := os.MkdirAll(installDir, 0755); err != nil {
		t.Fatalf("Failed to create install dir: %v", err)
	}
	if err := os.WriteFile(binary, []byte("#!/bin/bash\necho test"), 0755); err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Test initial installation (no existing symlink)
	symlinkPath, err := SetActiveVersion(binary, binDir, "testbin", nil)
	if err != nil {
		t.Fatalf("Failed to set active version: %v", err)
	}

	expectedSymlink := filepath.Join(binDir, "testbin")
	if symlinkPath != expectedSymlink {
		t.Errorf("Expected symlink path %s, got %s", expectedSymlink, symlinkPath)
	}

	// Verify symlink was created and points to correct target
	target, err := os.Readlink(symlinkPath)
	if err != nil {
		t.Fatalf("Failed to read symlink: %v", err)
	}
	if target != binary {
		t.Errorf("Expected symlink to point to %s, got %s", binary, target)
	}
}

func TestSetActiveVersionReactivatesThroughTraversalOnlyAncestor(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix directory permissions")
	}
	root := t.TempDir()
	traversalOnly := filepath.Join(root, "versions")
	if err := os.Mkdir(traversalOnly, 0o755); err != nil {
		t.Fatal(err)
	}
	binaryPath := filepath.Join(traversalOnly, "tool")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(traversalOnly, 0o711); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(traversalOnly, 0o755)
	})

	binDir := t.TempDir()
	link, err := SetActiveVersion(binaryPath, binDir, "tool", nil)
	if err != nil {
		t.Fatalf("initial activation: %v", err)
	}
	reactivated, err := SetActiveVersion(binaryPath, binDir, "tool", nil)
	if err != nil {
		t.Fatalf("reactivation: %v", err)
	}
	if reactivated != link {
		t.Errorf("reactivated path = %q, want %q", reactivated, link)
	}
}

func TestSetActiveVersionPreservesInstallPathSymlinkDotDotSemantics(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	childDir := filepath.Join(realDir, "child")
	aliasDir := filepath.Join(root, "alias")
	for _, directory := range []string{childDir, aliasDir} {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(childDir, filepath.Join(aliasDir, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	installPath := filepath.Join(aliasDir, "link") + string(os.PathSeparator) + ".."
	source := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(source, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	link, err := SetActiveVersion(source, installPath, "tool", nil)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	want := filepath.Join(realDir, "tool")
	if link != want {
		t.Errorf("active path = %q, want %q", link, want)
	}
	if _, err := os.Lstat(filepath.Join(aliasDir, "tool")); !os.IsNotExist(err) {
		t.Fatalf("lexically cleaned destination exists: %v", err)
	}
}

func TestSetActiveVersionRejectsDirectoryDestination(t *testing.T) {
	binDir := t.TempDir()
	destination := filepath.Join(binDir, "tool")
	if err := os.Mkdir(destination, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(source, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := SetActiveVersion(source, binDir, "tool", nil)
	if err == nil || !strings.Contains(err.Error(), "directory") {
		t.Fatalf("SetActiveVersion error = %v", err)
	}
	info, err := os.Stat(destination)
	if err != nil || !info.IsDir() {
		t.Fatalf("destination was removed: info=%v, error=%v", info, err)
	}
}

func TestSetActiveVersion_WithAlias(t *testing.T) {
	// Create test directories
	tmpDir := t.TempDir()
	binDir := filepath.Join(tmpDir, "bin")
	installDir := filepath.Join(tmpDir, "v1.0.0")

	// Create test binary file
	binary := filepath.Join(installDir, "testbin")
	if err := os.MkdirAll(installDir, 0755); err != nil {
		t.Fatalf("Failed to create install dir: %v", err)
	}
	if err := os.WriteFile(binary, []byte("#!/bin/bash\necho test"), 0755); err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	// Test with alias
	alias := "myalias"
	symlinkPath, err := SetActiveVersion(binary, binDir, "testbin", &alias)
	if err != nil {
		t.Fatalf("Failed to set active version with alias: %v", err)
	}

	// Verify symlink uses alias name instead of binary name
	expectedSymlink := filepath.Join(binDir, "myalias")
	if symlinkPath != expectedSymlink {
		t.Errorf("Expected symlink path %s, got %s", expectedSymlink, symlinkPath)
	}

	// Verify symlink was created and points to correct target
	target, err := os.Readlink(symlinkPath)
	if err != nil {
		t.Fatalf("Failed to read symlink: %v", err)
	}
	if target != binary {
		t.Errorf("Expected symlink to point to %s, got %s", binary, target)
	}
}

func TestSetActiveVersionReplacesExistingFile(t *testing.T) {
	binDir := t.TempDir()
	targetPath := filepath.Join(binDir, "tool")
	if err := os.WriteFile(targetPath, []byte("old"), 0o644); err != nil {
		t.Fatalf("write existing target: %v", err)
	}
	binaryPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write binary: %v", err)
	}

	createdPath, err := SetActiveVersion(binaryPath, binDir, "tool", nil)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	target, err := os.Readlink(createdPath)
	if err != nil {
		t.Fatalf("read created symlink: %v", err)
	}
	if target != binaryPath {
		t.Errorf("symlink target = %q, want %q", target, binaryPath)
	}
}

func TestSetActiveVersionRejectsEscapingDestinationName(t *testing.T) {
	root := t.TempDir()
	installPath := filepath.Join(root, "bin")
	if err := os.Mkdir(installPath, 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(root, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(source, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name  string
		alias *string
	}{
		{name: "../victim"},
		{name: "tool", alias: stringPointer("../victim")},
	} {
		_, err := SetActiveVersion(source, installPath, test.name, test.alias)
		if err == nil || !strings.Contains(err.Error(), "invalid active binary name") {
			t.Errorf("SetActiveVersion error = %v", err)
		}
	}
	if content, err := os.ReadFile(victim); err != nil || string(content) != "keep" {
		t.Fatalf("victim = %q, error = %v", content, err)
	}
}

func stringPointer(value string) *string {
	return &value
}

func TestSetActiveVersionKeepsExistingBinaryAtDestination(t *testing.T) {
	binDir := t.TempDir()
	binaryPath := filepath.Join(binDir, "tool")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	link, err := SetActiveVersion(binaryPath, binDir, "tool", nil)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	if link != "" {
		t.Errorf("symlink path = %q, want empty", link)
	}
	content, err := os.ReadFile(binaryPath)
	if err != nil || string(content) != "binary" {
		t.Fatalf("binary content = %q, error = %v", content, err)
	}
}

func TestSetActiveVersionDetectsCaseInsensitiveSameFile(t *testing.T) {
	binDir := t.TempDir()
	destination := filepath.Join(binDir, "Tool")
	if err := os.WriteFile(destination, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(binDir, "tool")
	if _, err := os.Stat(source); err != nil {
		t.Skip("filesystem is case-sensitive")
	}

	link, err := SetActiveVersion(source, binDir, "tool", nil)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	if link != "" {
		t.Errorf("symlink path = %q, want empty", link)
	}
	if content, err := os.ReadFile(destination); err != nil || string(content) != "binary" {
		t.Fatalf("binary content = %q, error = %v", content, err)
	}
}

func TestSetActiveVersionPreservesSymlinkDotDotSemantics(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.MkdirAll(filepath.Join(realDir, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "alias"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(realDir, "child"), filepath.Join(root, "alias", "link")); err != nil {
		t.Fatal(err)
	}
	actualBinary := filepath.Join(realDir, "tool")
	if err := os.WriteFile(actualBinary, []byte("actual"), 0o755); err != nil {
		t.Fatal(err)
	}
	lexicalBinary := filepath.Join(root, "alias", "tool")
	if err := os.WriteFile(lexicalBinary, []byte("lexical"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "alias", "link") + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "tool"

	link, err := SetActiveVersion(source, t.TempDir(), "active", nil)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	content, err := os.ReadFile(link)
	if err != nil {
		t.Fatalf("read activated binary: %v", err)
	}
	if string(content) != "actual" {
		t.Errorf("activated content = %q, want actual target content", content)
	}
}

func TestSetActiveVersionResolvesSourceBeforeReplacingDestination(t *testing.T) {
	root := t.TempDir()
	versionsDir := filepath.Join(root, "versions")
	childDir := filepath.Join(versionsDir, "child")
	if err := os.MkdirAll(childDir, 0o755); err != nil {
		t.Fatal(err)
	}
	binaryPath := filepath.Join(versionsDir, "tool")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(binDir, "tool")
	if err := os.Symlink(childDir, destination); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	source := destination + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "tool"

	link, err := SetActiveVersion(source, binDir, "tool", nil)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("read activated link: %v", err)
	}
	resolvedTarget, err := filepath.EvalSymlinks(binaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if target != resolvedTarget {
		t.Errorf("symlink target = %q, want resolved source %q", target, resolvedTarget)
	}
	content, err := os.ReadFile(link)
	if err != nil || string(content) != "binary" {
		t.Fatalf("activated content = %q, error = %v", content, err)
	}
}

func TestSetActiveVersionKeepsDestinationReferencedBySymlink(t *testing.T) {
	binDir := t.TempDir()
	binaryPath := filepath.Join(t.TempDir(), "binary")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(binDir, "tool")
	if err := os.Symlink(binaryPath, destination); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "source")
	if err := os.Symlink(destination, source); err != nil {
		t.Fatal(err)
	}
	link, err := SetActiveVersion(source, binDir, "tool", nil)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	if link != destination {
		t.Errorf("symlink path = %q, want %q", link, destination)
	}
	if content, err := os.ReadFile(destination); err != nil || string(content) != "binary" {
		t.Fatalf("binary content = %q, error = %v", content, err)
	}
}

func TestSetActiveVersionMissingSourcePreservesDestination(t *testing.T) {
	binDir := t.TempDir()
	destination := filepath.Join(binDir, "tool")
	if err := os.WriteFile(destination, []byte("existing"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := SetActiveVersion(filepath.Join(t.TempDir(), "missing"), binDir, "tool", nil); err == nil {
		t.Fatal("expected an error for a missing version")
	}
	if content, err := os.ReadFile(destination); err != nil || string(content) != "existing" {
		t.Fatalf("destination content = %q, error = %v", content, err)
	}
}

func TestSetActiveVersionCyclicSourcePreservesDestination(t *testing.T) {
	binDir := t.TempDir()
	destination := filepath.Join(binDir, "tool")
	if err := os.WriteFile(destination, []byte("existing"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(t.TempDir(), "source")
	if err := os.Symlink(source, source); err != nil {
		t.Fatal(err)
	}
	if _, err := SetActiveVersion(source, binDir, "tool", nil); err == nil {
		t.Fatal("expected an error for a cyclic version path")
	}
	if content, err := os.ReadFile(destination); err != nil || string(content) != "existing" {
		t.Fatalf("destination content = %q, error = %v", content, err)
	}
}

func TestSetActiveVersionRelativeSource(t *testing.T) {
	binaryPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	relativePath, err := filepath.Rel(cwd, binaryPath)
	if err != nil {
		t.Skipf("cannot make relative path: %v", err)
	}
	link, err := SetActiveVersion(relativePath, t.TempDir(), "tool", nil)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	if content, err := os.ReadFile(link); err != nil || string(content) != "binary" {
		t.Fatalf("binary content = %q, error = %v", content, err)
	}
}

func TestResolveInstallationPath(t *testing.T) {
	t.Run("resolves symlink", func(t *testing.T) {
		root := t.TempDir()
		target := filepath.Join(root, "target")
		if err := os.WriteFile(target, []byte("binary"), 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(root, "link")
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}

		resolved, err := ResolveInstallationPath(link)
		if err != nil {
			t.Fatal(err)
		}
		if resolved != target {
			t.Errorf("resolved path = %q, want %q", resolved, target)
		}
	})

	t.Run("missing path", func(t *testing.T) {
		_, err := ResolveInstallationPath(filepath.Join(t.TempDir(), "missing"))
		if err == nil {
			t.Fatal("expected a missing path error")
		}
	})
}

func TestRelativePathResolutionReportsMissingWorkingDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot remove the current working directory")
	}
	originalDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	installPath := t.TempDir()
	existingPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(existingPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	workingDirectory := t.TempDir()
	if err := os.Chdir(workingDirectory); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(originalDirectory); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	}()
	if err := os.Remove(workingDirectory); err != nil {
		t.Skipf("cannot remove current directory: %v", err)
	}

	if _, err := ResolveInstallationPath("tool"); err == nil {
		t.Fatal("ResolveInstallationPath should report a missing working directory")
	}
	if _, err := sameResolvedPath("left", "right"); err == nil {
		t.Fatal("sameResolvedPath should report a missing working directory")
	}
	if _, err := sameResolvedPath(existingPath, "right"); err == nil {
		t.Fatal("sameResolvedPath should report a missing working directory for its second path")
	}
	if _, err := SetActiveVersion("tool", installPath, "tool", nil); err == nil {
		t.Fatal("SetActiveVersion should report a missing working directory")
	}
}

func TestAbsolutePathPreservingComponentsWindowsRootedPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path semantics")
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rootedPath := string(os.PathSeparator) + "tools" + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "tool.exe"
	got, err := absolutePathPreservingComponents(rootedPath)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.VolumeName(workingDirectory) + rootedPath
	if got != want {
		t.Errorf("absolute path = %q, want %q", got, want)
	}
}

func TestAbsolutePathPreservingComponentsWindowsDriveRelativePath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path semantics")
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	volume := filepath.VolumeName(workingDirectory)
	if len(volume) != 2 || volume[1] != ':' {
		t.Skip("working directory is not on a drive")
	}
	for _, suffix := range []string{"tool.exe", `tools\..\tool.exe`, "."} {
		t.Run(suffix, func(t *testing.T) {
			got, err := absolutePathPreservingComponents(volume + suffix)
			if err != nil {
				t.Fatal(err)
			}
			want := workingDirectory + string(os.PathSeparator) + suffix
			if got != want {
				t.Errorf("absolute path = %q, want %q", got, want)
			}
		})
	}
}

func TestAbsolutePathPreservingComponentsWindowsOtherDrive(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows path semantics")
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for drive := 'A'; drive <= 'Z'; drive++ {
		volume := string(drive) + ":"
		if strings.EqualFold(volume, filepath.VolumeName(workingDirectory)) {
			continue
		}
		if _, err := os.Stat(volume + `\`); err != nil {
			continue
		}
		base, err := filepath.Abs(volume + ".")
		if err != nil {
			t.Fatal(err)
		}
		suffix := `folder\..\tool.exe`
		got, err := absolutePathPreservingComponents(volume + suffix)
		if err != nil {
			t.Fatal(err)
		}
		want := base + string(os.PathSeparator) + suffix
		if got != want {
			t.Errorf("absolute path = %q, want %q", got, want)
		}
		return
	}
	t.Skip("no second drive available")
}

func TestSetActiveVersionRejectsNonEmptyDirectoryAtTarget(t *testing.T) {
	binDir := t.TempDir()
	targetPath := filepath.Join(binDir, "tool")
	if err := os.Mkdir(targetPath, 0o755); err != nil {
		t.Fatalf("create target directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(targetPath, "keep"), []byte("data"), 0o644); err != nil {
		t.Fatalf("populate target directory: %v", err)
	}

	binaryPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := SetActiveVersion(binaryPath, binDir, "tool", nil)
	if err == nil {
		t.Fatal("SetActiveVersion should fail for a non-empty target directory")
	}
	if !strings.Contains(err.Error(), "directory") {
		t.Errorf("error = %q, want directory error", err)
	}
}

func TestSetActiveVersionEmptyAliasUsesBinaryName(t *testing.T) {
	emptyAlias := ""
	binaryPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write binary: %v", err)
	}
	binDir := t.TempDir()

	createdPath, err := SetActiveVersion(binaryPath, binDir, "tool", &emptyAlias)
	if err != nil {
		t.Fatalf("SetActiveVersion: %v", err)
	}
	if createdPath != filepath.Join(binDir, "tool") {
		t.Errorf("created path = %q, want binary name path", createdPath)
	}
}

func TestGetInstallBinPath(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "custom-bin")
	path, err := getInstallBinPath(custom)
	if err != nil {
		t.Fatalf("getInstallBinPath custom: %v", err)
	}
	if path != custom {
		t.Errorf("custom path = %q, want %q", path, custom)
	}

	home := t.TempDir()
	cache := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", cache)
	path, err = getInstallBinPath("")
	if err != nil {
		t.Fatalf("getInstallBinPath default: %v", err)
	}
	var want string
	if runtime.GOOS == "windows" {
		want = filepath.Join(cache, "binmate", "bin")
	} else {
		want = filepath.Join(home, ".local", "bin")
	}
	if path != want {
		t.Errorf("default path = %q, want %q", path, want)
	}
}
