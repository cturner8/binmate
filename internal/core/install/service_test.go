package install

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

func setupTestDB(t *testing.T) *repository.Service {
	return testutil.NewRepositoryService(t)
}

func createTestBinary(t *testing.T, dbService *repository.Service, userID string) *database.Binary {
	binary := &database.Binary{
		UserID:       userID,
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

func TestInstallBinary_BinaryNotFound(t *testing.T) {
	dbService := setupTestDB(t)

	_, err := InstallBinary("nonexistent", "v1.0.0", dbService)
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestInstallBinary_UnsupportedProvider(t *testing.T) {
	dbService := setupTestDB(t)

	// Create a binary with unsupported provider
	unsupportedBinary := &database.Binary{
		UserID:       "test",
		Name:         "testbin",
		Provider:     "unsupported",
		ProviderPath: "owner/repo",
		Format:       ".tar.gz",
	}
	if err := dbService.Binaries.Create(unsupportedBinary); err != nil {
		t.Fatalf("Failed to create test binary: %v", err)
	}

	_, err := InstallBinary("test", "v1.0.0", dbService)
	if err == nil {
		t.Error("Expected error for unsupported provider, got none")
	}
	if err != nil && err.Error() != "only github provider is currently supported" {
		t.Errorf("Expected provider error, got: %v", err)
	}
}

func TestInstallBinaryRejectsInvalidBinaryName(t *testing.T) {
	service := setupTestDB(t)
	binary := &database.Binary{
		UserID:       "invalid",
		Name:         "../tool",
		Provider:     "github",
		ProviderPath: "owner/repo",
		Format:       ".tar.gz",
	}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}

	_, err := InstallBinary(binary.UserID, "v1", service)
	if err == nil || !strings.Contains(err.Error(), "invalid binary name") {
		t.Errorf("InstallBinary error = %v", err)
	}
}

func TestInstallBinaryReportsAuthenticationAndDownloadFailures(t *testing.T) {
	t.Run("authentication", func(t *testing.T) {
		service := setupTestDB(t)
		binary := createTestBinary(t, service, "authenticated")
		binary.Authenticated = true
		if err := service.Binaries.Update(binary); err != nil {
			t.Fatal(err)
		}
		testutil.ClearGitHubAuth(t)
		t.Setenv("BINMATE_GITHUB_ASKPASS", filepath.Join(t.TempDir(), "missing-askpass"))

		_, err := InstallBinary(binary.UserID, "v1", service)
		if err == nil || !strings.Contains(err.Error(), "failed to create HTTP client") {
			t.Errorf("InstallBinary error = %v", err)
		}
	})

	t.Run("download", func(t *testing.T) {
		service := setupTestDB(t)
		binary := createTestBinary(t, service, "download-failure")
		_, _, release := installArchiveFixture(t, "v1", binary.Name)
		useInstallTransport(t,
			testutil.HTTPResponse{
				Header: http.Header{"Content-Type": []string{"application/json"}},
				Body:   release,
			},
			testutil.HTTPResponse{Err: errors.New("download unavailable")},
		)

		_, err := InstallBinary(binary.UserID, "v1", service)
		if err == nil || !strings.Contains(err.Error(), "download failed") ||
			!strings.Contains(err.Error(), "download unavailable") {
			t.Errorf("InstallBinary error = %v", err)
		}
	})
}

func TestInstallBinary_FetchFails(t *testing.T) {
	dbService := setupTestDB(t)

	createTestBinary(t, dbService, "test")
	useInstallTransport(t, testutil.HTTPResponse{Err: errors.New("network unavailable")})

	_, err := InstallBinary("test", "v1.0.0", dbService)
	if err == nil || !strings.Contains(err.Error(), "network unavailable") {
		t.Fatalf("InstallBinary fetch error = %v, want network error", err)
	}
}

func TestUpdateToLatest(t *testing.T) {
	dbService := setupTestDB(t)

	environment := newInstallEnvironment(t)
	installPath := filepath.Join(environment, "bin")
	alias := "tool"
	binary := &database.Binary{
		UserID:       "test",
		Name:         "tool",
		Alias:        &alias,
		Provider:     "github",
		ProviderPath: "owner/repo",
		InstallPath:  &installPath,
		Format:       ".tar.gz",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	archive, _, release := installArchiveFixture(t, "v9.0.0", "tool")
	useInstallTransport(t,
		testutil.HTTPResponse{
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   release,
		},
		testutil.HTTPResponse{Body: archive},
	)

	result, err := UpdateToLatest("test", dbService)
	if err != nil {
		t.Fatalf("UpdateToLatest: %v", err)
	}
	if result.Version != "v9.0.0" {
		t.Errorf("version = %q, want %q", result.Version, "v9.0.0")
	}
	extractedDigest := sha256.Sum256([]byte("#!/bin/sh\necho tool"))
	wantChecksum := hex.EncodeToString(extractedDigest[:])
	if result.Installation.Checksum != wantChecksum {
		t.Errorf("installation checksum = %q, want extracted binary checksum %q", result.Installation.Checksum, wantChecksum)
	}
}

func TestUpdateToLatest_BinaryNotFound(t *testing.T) {
	dbService := setupTestDB(t)

	_, err := UpdateToLatest("nonexistent", dbService)
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestInstallBinaryInstallsDownloadedArchive(t *testing.T) {
	dbService := setupTestDB(t)

	environment := newInstallEnvironment(t)
	installPath := filepath.Join(environment, "bin")
	alias := "managed-tool"
	binary := &database.Binary{
		UserID:       "managed-tool",
		Name:         "tool",
		Alias:        &alias,
		Provider:     "github",
		ProviderPath: "owner/repo",
		InstallPath:  &installPath,
		Format:       ".tar.gz",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}

	archive, _, release := installArchiveFixture(t, "v2.0.0", "tool")
	transport := useInstallTransport(t,
		testutil.HTTPResponse{
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   release,
		},
		testutil.HTTPResponse{Body: archive},
	)

	result, err := InstallBinary(binary.UserID, "latest", dbService)
	if err != nil {
		t.Fatalf("InstallBinary: %v", err)
	}
	if result.Version != "v2.0.0" {
		t.Errorf("version = %q, want %q", result.Version, "v2.0.0")
	}

	expectedDigest := sha256.Sum256([]byte("#!/bin/sh\necho tool"))
	wantChecksum := hex.EncodeToString(expectedDigest[:])
	if result.Installation.Checksum != wantChecksum {
		t.Errorf("installation checksum = %q, want %q", result.Installation.Checksum, wantChecksum)
	}
	if result.Installation.ChecksumAlgorithm != "SHA256" {
		t.Errorf("checksum algorithm = %q, want %q", result.Installation.ChecksumAlgorithm, "SHA256")
	}
	if result.Installation.FileSize != int64(len("#!/bin/sh\necho tool")) {
		t.Errorf("file size = %d, want %d", result.Installation.FileSize, len("#!/bin/sh\necho tool"))
	}
	if result.Installation.SourceURL != "https://github.com/owner/repo/releases/download/v2.0.0/tool.tar.gz" {
		t.Errorf("source URL = %q", result.Installation.SourceURL)
	}

	dataDir, err := getLocalDataDir()
	if err != nil {
		t.Fatalf("resolve data directory: %v", err)
	}
	wantInstalledPath := filepath.Join(dataDir, "binmate", "versions", binary.UserID, "v2.0.0", binary.Name)
	if result.Installation.InstalledPath != wantInstalledPath {
		t.Errorf("installed path = %q, want %q", result.Installation.InstalledPath, wantInstalledPath)
	}
	content, err := os.ReadFile(result.Installation.InstalledPath)
	if err != nil {
		t.Fatalf("read installed binary: %v", err)
	}
	if string(content) != "#!/bin/sh\necho tool" {
		t.Errorf("installed content = %q", content)
	}
	info, err := os.Stat(result.Installation.InstalledPath)
	if err != nil {
		t.Fatalf("stat installed binary: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Error("installed binary is not executable")
	}

	activeVersion, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatalf("get active version: %v", err)
	}
	wantSymlink := filepath.Join(installPath, alias)
	if activeVersion.InstallationID != result.Installation.ID {
		t.Errorf("active installation = %d, want %d", activeVersion.InstallationID, result.Installation.ID)
	}
	if activeVersion.SymlinkPath != wantSymlink {
		t.Errorf("symlink path = %q, want %q", activeVersion.SymlinkPath, wantSymlink)
	}
	target, err := os.Readlink(wantSymlink)
	if err != nil {
		t.Fatalf("read active symlink: %v", err)
	}
	if target != result.Installation.InstalledPath {
		t.Errorf("symlink target = %q, want %q", target, result.Installation.InstalledPath)
	}

	requests := transport.Requests()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	if requests[0].URL != "https://api.github.com/repos/owner/repo/releases/latest" {
		t.Errorf("release request = %q", requests[0].URL)
	}
	if requests[1].URL != "https://api.github.com/repos/owner/repo/releases/assets/42" {
		t.Errorf("asset request = %q", requests[1].URL)
	}
}

func TestInstallBinaryPreservesInPlaceInstallation(t *testing.T) {
	dbService := setupTestDB(t)
	environment := newInstallEnvironment(t)
	installPath := filepath.Join(environment, "bin")
	if err := os.MkdirAll(installPath, 0o755); err != nil {
		t.Fatal(err)
	}
	binary := createTestBinary(t, dbService, "test")
	binary.InstallPath = &installPath
	if err := dbService.Binaries.Update(binary); err != nil {
		t.Fatal(err)
	}
	inPlacePath := filepath.Join(installPath, binary.Name)
	if err := os.WriteFile(inPlacePath, []byte("version one"), 0o755); err != nil {
		t.Fatal(err)
	}
	inPlace := &database.Installation{BinaryID: binary.ID, Version: "v1", InstalledPath: inPlacePath}
	if err := dbService.Installations.Create(inPlace); err != nil {
		t.Fatal(err)
	}
	if err := dbService.Versions.Set(binary.ID, inPlace.ID, ""); err != nil {
		t.Fatal(err)
	}
	archive, _, release := installArchiveFixture(t, "v2", binary.Name)
	useInstallTransport(t,
		testutil.HTTPResponse{Header: http.Header{"Content-Type": []string{"application/json"}}, Body: release},
		testutil.HTTPResponse{Body: archive},
	)
	if _, err := InstallBinary(binary.UserID, "v2", dbService); err == nil || !strings.Contains(err.Error(), "overwrite in-place") {
		t.Fatalf("install error = %v", err)
	}
	if content, err := os.ReadFile(inPlacePath); err != nil || string(content) != "version one" {
		t.Fatalf("in-place content = %q, error = %v", content, err)
	}
	active, err := dbService.Versions.Get(binary.ID)
	if err != nil || active.InstallationID != inPlace.ID {
		t.Fatalf("active version = %+v, error = %v", active, err)
	}
	if _, err := dbService.Installations.Get(binary.ID, "v2"); !errors.Is(err, database.ErrNotFound) {
		t.Fatalf("new installation error = %v", err)
	}
	managedDir := filepath.Join(environment, "data", "binmate", "versions", binary.UserID, "v2")
	if _, err := os.Stat(managedDir); !os.IsNotExist(err) {
		t.Fatalf("managed payload directory remains: %v", err)
	}
}

func TestInstallBinaryPreservesPayloadWhenInstallationRollbackFails(t *testing.T) {
	dbService := setupTestDB(t)
	environment := newInstallEnvironment(t)
	installPath := filepath.Join(environment, "bin")
	if err := os.MkdirAll(installPath, 0o755); err != nil {
		t.Fatal(err)
	}
	binary := createTestBinary(t, dbService, "test")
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
CREATE TRIGGER prevent_install_installation_rollback
BEFORE DELETE ON installations
WHEN OLD.version = 'v2'
BEGIN
	SELECT RAISE(FAIL, 'installation delete blocked');
END
`); err != nil {
		t.Fatal(err)
	}
	archive, _, release := installArchiveFixture(t, "v2", binary.Name)
	useInstallTransport(t,
		testutil.HTTPResponse{Header: http.Header{"Content-Type": []string{"application/json"}}, Body: release},
		testutil.HTTPResponse{Body: archive},
	)

	_, err := InstallBinary(binary.UserID, "v2", dbService)
	if err == nil || !strings.Contains(err.Error(), "installation delete blocked") {
		t.Fatalf("InstallBinary error = %v", err)
	}
	installation, err := dbService.Installations.Get(binary.ID, "v2")
	if err != nil {
		t.Fatalf("installation row was lost: %v", err)
	}
	if _, err := os.Stat(installation.InstalledPath); err != nil {
		t.Fatalf("managed payload was removed: %v", err)
	}
}

func TestInstallBinaryRejectsChecksumMismatch(t *testing.T) {
	dbService := setupTestDB(t)

	newInstallEnvironment(t)
	binary := createTestBinary(t, dbService, "test")
	archive, _, release := installArchiveFixture(t, "v1.2.3", binary.Name)
	release = []byte(strings.ReplaceAll(
		string(release),
		`"digest":"sha256:`+sha256Hex(archive)+`"`,
		`"digest":"sha256:`+strings.Repeat("0", sha256.Size*2)+`"`,
	))
	useInstallTransport(t,
		testutil.HTTPResponse{
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   release,
		},
		testutil.HTTPResponse{Body: archive},
	)

	_, err := InstallBinary(binary.UserID, "v1.2.3", dbService)
	if err == nil || !strings.Contains(err.Error(), "checksum verification failed") {
		t.Fatalf("InstallBinary checksum error = %v", err)
	}
	installations, listErr := dbService.Installations.ListByBinary(binary.ID)
	if listErr != nil {
		t.Fatalf("list installations: %v", listErr)
	}
	if len(installations) != 0 {
		t.Errorf("installations = %d, want 0", len(installations))
	}
}

func TestInstallBinaryReportsExtractionFailure(t *testing.T) {
	dbService := setupTestDB(t)

	newInstallEnvironment(t)
	binary := createTestBinary(t, dbService, "test")
	invalidArchive := []byte("not a tar.gz archive")
	assetName := installAssetName(binary.Name, binary.Format)
	release := installReleaseJSON("v1.2.3", assetName, "sha256:"+sha256Hex(invalidArchive))
	useInstallTransport(t,
		testutil.HTTPResponse{
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   release,
		},
		testutil.HTTPResponse{Body: invalidArchive},
	)

	_, err := InstallBinary(binary.UserID, "v1.2.3", dbService)
	if err == nil || !strings.Contains(err.Error(), "extraction failed") {
		t.Fatalf("InstallBinary extraction error = %v", err)
	}
}

func TestInstallBinaryReactivatesExistingVersion(t *testing.T) {
	dbService := setupTestDB(t)

	environment := newInstallEnvironment(t)
	installPath := filepath.Join(environment, "bin")
	alias := "managed-tool"
	binary := &database.Binary{
		UserID:       "test",
		Name:         "tool",
		Alias:        &alias,
		Provider:     "github",
		ProviderPath: "owner/repo",
		InstallPath:  &installPath,
		Format:       ".tar.gz",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	installedPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(installedPath, []byte("#!/bin/sh\necho existing"), 0o755); err != nil {
		t.Fatalf("write existing binary: %v", err)
	}
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1.2.3",
		InstalledPath:     installedPath,
		SourceURL:         "existing",
		FileSize:          1,
		Checksum:          checksumForTestFile(t, installedPath),
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}

	archive, _, release := installArchiveFixture(t, "v1.2.3", binary.Name)
	useInstallTransport(t,
		testutil.HTTPResponse{
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   release,
		},
		testutil.HTTPResponse{Body: archive},
	)

	result, err := InstallBinary(binary.UserID, "v1.2.3", dbService)
	if err != nil {
		t.Fatalf("InstallBinary: %v", err)
	}
	if result.Installation.ID != installation.ID {
		t.Errorf("installation ID = %d, want %d", result.Installation.ID, installation.ID)
	}
	activeVersion, err := dbService.Versions.Get(binary.ID)
	if err != nil {
		t.Fatalf("get active version: %v", err)
	}
	if activeVersion.InstallationID != installation.ID {
		t.Errorf("active installation = %d, want %d", activeVersion.InstallationID, installation.ID)
	}
	if want := filepath.Join(installPath, alias); activeVersion.SymlinkPath != want {
		t.Errorf("symlink path = %q, want %q", activeVersion.SymlinkPath, want)
	}
	target, err := os.Readlink(activeVersion.SymlinkPath)
	if err != nil {
		t.Fatalf("read active symlink: %v", err)
	}
	if target != installedPath {
		t.Errorf("symlink target = %q, want %q", target, installedPath)
	}
	installations, err := dbService.Installations.ListByBinary(binary.ID)
	if err != nil {
		t.Fatalf("list installations: %v", err)
	}
	if len(installations) != 1 {
		t.Errorf("installations = %d, want 1", len(installations))
	}
}

func TestInstallBinaryReactivationPreservesAnotherInPlaceInstallation(t *testing.T) {
	dbService := setupTestDB(t)
	environment := newInstallEnvironment(t)
	installPath := filepath.Join(environment, "bin")
	alias := "managed-tool"
	binary := &database.Binary{
		UserID:       "test",
		Name:         "tool",
		Alias:        &alias,
		Provider:     "github",
		ProviderPath: "owner/repo",
		InstallPath:  &installPath,
		Format:       ".tar.gz",
	}
	if err := dbService.Binaries.Create(binary); err != nil {
		t.Fatal(err)
	}

	inPlacePath := filepath.Join(installPath, alias)
	if err := os.MkdirAll(installPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inPlacePath, []byte("in-place version"), 0o755); err != nil {
		t.Fatal(err)
	}
	inPlace := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1.0.0",
		InstalledPath:     inPlacePath,
		SourceURL:         "local",
		Checksum:          checksumForTestFile(t, inPlacePath),
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(inPlace); err != nil {
		t.Fatal(err)
	}

	existingPath := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(existingPath, []byte("installed version"), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v2.0.0",
		InstalledPath:     existingPath,
		SourceURL:         "existing",
		Checksum:          checksumForTestFile(t, existingPath),
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(existing); err != nil {
		t.Fatal(err)
	}

	archive, _, release := installArchiveFixture(t, "v2.0.0", binary.Name)
	useInstallTransport(t,
		testutil.HTTPResponse{
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   release,
		},
		testutil.HTTPResponse{Body: archive},
	)

	if _, err := InstallBinary(binary.UserID, "v2.0.0", dbService); err == nil {
		t.Fatal("expected reactivation to preserve the other in-place installation")
	}
	if content, err := os.ReadFile(inPlacePath); err != nil || string(content) != "in-place version" {
		t.Fatalf("in-place content = %q, error = %v", content, err)
	}
	if info, err := os.Lstat(inPlacePath); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("in-place path is not a regular file: info=%v, error=%v", info, err)
	}
}

func checksumForTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func useInstallTransport(t *testing.T, responses ...testutil.HTTPResponse) *testutil.RecordingTransport {
	t.Helper()

	transport := testutil.NewRecordingTransport(responses...)
	testutil.UseDefaultTransport(t, transport)
	return transport
}

func newInstallEnvironment(t *testing.T) string {
	t.Helper()
	return testutil.NewPlatformEnvironment(t).Root
}

func installArchiveFixture(t *testing.T, version, binaryName string) ([]byte, string, []byte) {
	t.Helper()

	archivePath := testutil.NewTarGz(t, testutil.ArchiveEntry{
		Name: filepath.ToSlash(filepath.Join("bin", binaryName)),
		Body: []byte("#!/bin/sh\necho tool"),
		Mode: 0o755,
	})
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read archive fixture: %v", err)
	}
	assetName := installAssetName(binaryName, ".tar.gz")
	digest := sha256Hex(archive)
	release := installReleaseJSON(version, assetName, "sha256:"+digest)
	return archive, digest, release
}

func installAssetName(binaryName, format string) string {
	return fmt.Sprintf("%s_%s_%s%s", binaryName, runtime.GOOS, runtime.GOARCH, format)
}

func installReleaseJSON(version, assetName, digest string) []byte {
	return []byte(fmt.Sprintf(
		`{"tag_name":%q,"assets":[{"id":42,"name":%q,"size":123,"digest":%q,"browser_download_url":%q}]}`,
		version,
		assetName,
		digest,
		"https://github.com/owner/repo/releases/download/"+version+"/tool.tar.gz",
	))
}

func sha256Hex(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
