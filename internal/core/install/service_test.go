package install

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

func setupTestDB(t *testing.T) (*repository.Service, func()) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	db, err := database.Initialize(dbPath)
	if err != nil {
		t.Fatalf("Failed to initialize database: %v", err)
	}

	dbService := repository.NewService(db)
	cleanup := func() {
		db.Close()
	}

	return dbService, cleanup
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
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

	_, err := InstallBinary("nonexistent", "v1.0.0", dbService)
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestInstallBinary_UnsupportedProvider(t *testing.T) {
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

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

func TestInstallBinary_FetchFails(t *testing.T) {
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

	createTestBinary(t, dbService, "test")
	useInstallTransport(t, installHTTPResponse{err: errors.New("network unavailable")})

	_, err := InstallBinary("test", "v1.0.0", dbService)
	if err == nil || !strings.Contains(err.Error(), "network unavailable") {
		t.Fatalf("InstallBinary fetch error = %v, want network error", err)
	}
}

func TestUpdateToLatest(t *testing.T) {
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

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
		installHTTPResponse{
			header: http.Header{"Content-Type": []string{"application/json"}},
			body:   release,
		},
		installHTTPResponse{body: archive},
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
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

	_, err := UpdateToLatest("nonexistent", dbService)
	if err == nil {
		t.Error("Expected error for non-existent binary, got none")
	}
}

func TestInstallBinaryInstallsDownloadedArchive(t *testing.T) {
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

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
		installHTTPResponse{
			header: http.Header{"Content-Type": []string{"application/json"}},
			body:   release,
		},
		installHTTPResponse{body: archive},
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
	if requests[0] != "https://api.github.com/repos/owner/repo/releases/latest" {
		t.Errorf("release request = %q", requests[0])
	}
	if requests[1] != "https://api.github.com/repos/owner/repo/releases/assets/42" {
		t.Errorf("asset request = %q", requests[1])
	}
}

func TestInstallBinaryRejectsChecksumMismatch(t *testing.T) {
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

	newInstallEnvironment(t)
	binary := createTestBinary(t, dbService, "test")
	archive, _, release := installArchiveFixture(t, "v1.2.3", binary.Name)
	release = []byte(strings.ReplaceAll(
		string(release),
		`"digest":"sha256:`+sha256Hex(archive)+`"`,
		`"digest":"sha256:`+strings.Repeat("0", sha256.Size*2)+`"`,
	))
	useInstallTransport(t,
		installHTTPResponse{
			header: http.Header{"Content-Type": []string{"application/json"}},
			body:   release,
		},
		installHTTPResponse{body: archive},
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
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

	newInstallEnvironment(t)
	binary := createTestBinary(t, dbService, "test")
	invalidArchive := []byte("not a tar.gz archive")
	assetName := installAssetName(binary.Name, binary.Format)
	release := installReleaseJSON("v1.2.3", assetName, "sha256:"+sha256Hex(invalidArchive))
	useInstallTransport(t,
		installHTTPResponse{
			header: http.Header{"Content-Type": []string{"application/json"}},
			body:   release,
		},
		installHTTPResponse{body: invalidArchive},
	)

	_, err := InstallBinary(binary.UserID, "v1.2.3", dbService)
	if err == nil || !strings.Contains(err.Error(), "extraction failed") {
		t.Fatalf("InstallBinary extraction error = %v", err)
	}
}

func TestInstallBinaryReactivatesExistingVersion(t *testing.T) {
	dbService, cleanup := setupTestDB(t)
	defer cleanup()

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
		Checksum:          "existing",
		ChecksumAlgorithm: "SHA256",
	}
	if err := dbService.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}

	archive, _, release := installArchiveFixture(t, "v1.2.3", binary.Name)
	useInstallTransport(t,
		installHTTPResponse{
			header: http.Header{"Content-Type": []string{"application/json"}},
			body:   release,
		},
		installHTTPResponse{body: archive},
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

type installHTTPResponse struct {
	status int
	header http.Header
	body   []byte
	err    error
}

type installTransport struct {
	mu        sync.Mutex
	responses []installHTTPResponse
	requests  []string
}

func (t *installTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.requests = append(t.requests, request.URL.String())
	if len(t.responses) == 0 {
		return nil, fmt.Errorf("unexpected request %s", request.URL)
	}
	response := t.responses[0]
	t.responses = t.responses[1:]
	if response.err != nil {
		return nil, response.err
	}
	status := response.status
	if status == 0 {
		status = http.StatusOK
	}
	header := response.header.Clone()
	if header == nil {
		header = make(http.Header)
	}
	return &http.Response{
		StatusCode: status,
		Status:     fmt.Sprintf("%d %s", status, http.StatusText(status)),
		Header:     header,
		Body:       io.NopCloser(strings.NewReader(string(response.body))),
		Request:    request,
	}, nil
}

func (t *installTransport) Requests() []string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return append([]string(nil), t.requests...)
}

func useInstallTransport(t *testing.T, responses ...installHTTPResponse) *installTransport {
	t.Helper()

	transport := &installTransport{
		responses: append([]installHTTPResponse(nil), responses...),
	}
	previous := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() {
		http.DefaultTransport = previous
	})
	return transport
}

func newInstallEnvironment(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	home := filepath.Join(root, "home")
	data := filepath.Join(root, "data")
	cache := filepath.Join(root, "cache")
	for _, path := range []string{home, data, cache} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create install environment %q: %v", path, err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)
	return root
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
