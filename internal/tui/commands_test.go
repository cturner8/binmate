package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/core/crypto"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestLoadVersionsCommand(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := &database.Binary{UserID: "tool", Name: "Tool", Provider: "local", Format: "binary"}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1",
		InstalledPath:     "/tmp/tool",
		Checksum:          "checksum",
		ChecksumAlgorithm: "SHA256",
	}
	if err := service.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}

	message, ok := loadVersions(service, binary.ID)().(versionsLoadedMsg)
	if !ok {
		t.Fatal("loadVersions did not return versionsLoadedMsg")
	}
	if message.err != nil {
		t.Fatalf("loadVersions: %v", message.err)
	}
	if len(message.installations) != 1 || message.installations[0].ID != installation.ID {
		t.Errorf("installations = %+v", message.installations)
	}
}

func TestSaveBinaryCommand(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	parsed := &parsedBinaryConfig{
		userID:        "tool",
		name:          "Tool",
		provider:      "github",
		path:          "owner/repo",
		format:        ".zip",
		installPath:   "/tmp/bin",
		assetRegex:    "special",
		releaseRegex:  "v",
		authenticated: true,
	}
	model := initialModel(service, &config.Config{})
	model.parsedBinary = parsed
	model.formInputs = createFormInputs(parsed)

	message, ok := saveBinary(model)().(binarySavedMsg)
	if !ok {
		t.Fatal("saveBinary did not return binarySavedMsg")
	}
	if message.err != nil {
		t.Fatalf("saveBinary: %v", message.err)
	}
	binary, err := service.Binaries.GetByUserID("tool")
	if err != nil {
		t.Fatalf("get saved binary: %v", err)
	}
	if !binary.Authenticated || binary.InstallPath == nil || binary.AssetRegex == nil ||
		binary.ReleaseRegex == nil {
		t.Errorf("saved optional fields = %+v", binary)
	}

	duplicate := saveBinary(model)().(binarySavedMsg)
	if duplicate.err == nil || !strings.Contains(duplicate.err.Error(), "already exists") {
		t.Errorf("duplicate save error = %v", duplicate.err)
	}
}

func TestSaveBinaryValidation(t *testing.T) {
	model := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	message := saveBinary(model)().(binarySavedMsg)
	if message.err == nil || !strings.Contains(message.err.Error(), "no binary data") {
		t.Errorf("missing parsed binary error = %v", message.err)
	}

	parsed := &parsedBinaryConfig{userID: "", name: "Tool", provider: "github", path: "owner/repo", format: ".zip"}
	model.parsedBinary = parsed
	model.formInputs = createFormInputs(parsed)
	message = saveBinary(model)().(binarySavedMsg)
	if message.err == nil || !strings.Contains(message.err.Error(), "user ID is required") {
		t.Errorf("missing user ID error = %v", message.err)
	}
}

func TestSwitchAndDeleteVersionCommands(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	installPath := t.TempDir()
	binary := &database.Binary{
		UserID:      "tool",
		Name:        "tool",
		Provider:    "local",
		Format:      "binary",
		InstallPath: &installPath,
	}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	installedPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(installedPath, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write installed binary: %v", err)
	}
	checksum, err := crypto.ComputeSHA256(installedPath)
	if err != nil {
		t.Fatal(err)
	}
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1",
		InstalledPath:     installedPath,
		Checksum:          checksum,
		ChecksumAlgorithm: "SHA256",
	}
	if err := service.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}

	switched, ok := switchVersion(service, binary, installation)().(versionSwitchedMsg)
	if !ok || switched.err != nil {
		t.Fatalf("switchVersion message = %+v, ok %v", switched, ok)
	}
	active, err := service.Versions.Get(binary.ID)
	if err != nil {
		t.Fatalf("get active version: %v", err)
	}
	if active.InstallationID != installation.ID {
		t.Errorf("active installation = %d, want %d", active.InstallationID, installation.ID)
	}

	deleted, ok := deleteVersion(service, installation)().(versionDeletedMsg)
	if !ok || deleted.err != nil {
		t.Fatalf("deleteVersion message = %+v, ok %v", deleted, ok)
	}
	if _, err := service.Installations.Get(binary.ID, "v1"); err != database.ErrNotFound {
		t.Errorf("deleted installation error = %v, want %v", err, database.ErrNotFound)
	}
}

func TestSwitchVersionCommandPreservesInPlaceInstallation(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	installPath := t.TempDir()
	binary := &database.Binary{UserID: "tool", Name: "tool", Provider: "local", Format: "binary", InstallPath: &installPath}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}
	inPlacePath := filepath.Join(installPath, binary.Name)
	selectedPath := filepath.Join(t.TempDir(), binary.Name)
	for _, path := range []string{inPlacePath, selectedPath} {
		if err := os.WriteFile(path, []byte(path), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	inPlace := &database.Installation{BinaryID: binary.ID, Version: "v1", InstalledPath: inPlacePath}
	selected := &database.Installation{BinaryID: binary.ID, Version: "v2", InstalledPath: selectedPath}
	for _, installation := range []*database.Installation{inPlace, selected} {
		checksum, err := crypto.ComputeSHA256(installation.InstalledPath)
		if err != nil {
			t.Fatal(err)
		}
		installation.Checksum, installation.ChecksumAlgorithm = checksum, "SHA256"
		if err := service.Installations.Create(installation); err != nil {
			t.Fatal(err)
		}
	}
	if err := service.Versions.Set(binary.ID, inPlace.ID, ""); err != nil {
		t.Fatal(err)
	}

	msg := switchVersion(service, binary, selected)().(versionSwitchedMsg)
	if msg.err == nil || !strings.Contains(msg.err.Error(), "overwrite in-place") {
		t.Fatalf("switch error = %v", msg.err)
	}
	if content, err := os.ReadFile(inPlacePath); err != nil || string(content) != inPlacePath {
		t.Fatalf("in-place content = %q, error = %v", content, err)
	}
	active, err := service.Versions.Get(binary.ID)
	if err != nil || active.InstallationID != inPlace.ID {
		t.Fatalf("active version = %+v, error = %v", active, err)
	}

	if err := os.WriteFile(selectedPath, []byte("changed"), 0o755); err != nil {
		t.Fatal(err)
	}
	msg = switchVersion(service, binary, selected)().(versionSwitchedMsg)
	if msg.err == nil || !strings.Contains(msg.err.Error(), "checksum") {
		t.Fatalf("switch with changed file error = %v", msg.err)
	}
}

func TestRemoveImportAndSyncCommands(t *testing.T) {
	service := testutil.NewRepositoryService(t)

	binary := &database.Binary{UserID: "remove", Name: "Remove", Provider: "local", Format: "binary"}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatalf("create remove binary: %v", err)
	}
	removed, ok := removeBinary(service, "remove", false)().(binaryRemovedMsg)
	if !ok || removed.err != nil {
		t.Fatalf("removeBinary message = %+v, ok %v", removed, ok)
	}

	dataHome := t.TempDir()
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("LOCALAPPDATA", dataHome)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	sourcePath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(sourcePath, []byte("binary"), 0o755); err != nil {
		t.Fatalf("write import source: %v", err)
	}
	imported, ok := importBinary(service, sourcePath, "imported")().(binaryImportedMsg)
	if !ok || imported.err != nil {
		t.Fatalf("importBinary message = %+v, ok %v", imported, ok)
	}
	if imported.binary.UserID != "imported" {
		t.Errorf("imported binary ID = %q", imported.binary.UserID)
	}

	config := &config.Config{
		Version: 1,
		Binaries: []config.Binary{
			{Id: "synced", Name: "Synced", Provider: "github", Path: "owner/repo", Format: ".zip"},
		},
	}
	synced, ok := syncConfig(service, config)().(configSyncedMsg)
	if !ok || synced.err != nil {
		t.Fatalf("syncConfig message = %+v, ok %v", synced, ok)
	}
	if _, err := service.Binaries.GetByUserID("synced"); err != nil {
		t.Fatalf("get synced binary: %v", err)
	}
}

func TestCommandErrorsAreReturnedAsMessages(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	if err := service.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	if message := loadVersions(service, 1)().(versionsLoadedMsg); message.err == nil {
		t.Error("loadVersions should return database error")
	}
	if message := syncConfig(service, &config.Config{})().(configSyncedMsg); message.err == nil {
		t.Error("syncConfig should return database error")
	}
}
