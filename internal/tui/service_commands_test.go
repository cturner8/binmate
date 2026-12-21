package tui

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

const testCommandBinaryContent = "#!/bin/sh\necho tool"

func TestInstallBinaryCommand(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		useCommandInstallResponses(t, binary, "v2.0.0")

		message, ok := installBinary(service, binary.UserID, "latest")().(binaryInstalledMsg)
		if !ok {
			t.Fatal("installBinary did not return binaryInstalledMsg")
		}
		if message.err != nil {
			t.Fatalf("installBinary: %v", message.err)
		}
		if message.binary.ID != binary.ID || message.installation.Version != "v2.0.0" {
			t.Errorf("install message = binary %d installation %+v", message.binary.ID, message.installation)
		}

		active, err := service.Versions.Get(binary.ID)
		if err != nil {
			t.Fatalf("get active version: %v", err)
		}
		if active.InstallationID != message.installation.ID {
			t.Errorf("active installation = %d, want %d", active.InstallationID, message.installation.ID)
		}
		content, err := os.ReadFile(message.installation.InstalledPath)
		if err != nil {
			t.Fatalf("read installed binary: %v", err)
		}
		if string(content) != testCommandBinaryContent {
			t.Errorf("installed content = %q, want %q", content, testCommandBinaryContent)
		}
	})

	t.Run("error", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)

		message, ok := installBinary(service, "missing", "latest")().(binaryInstalledMsg)
		if !ok {
			t.Fatal("installBinary did not return binaryInstalledMsg")
		}
		if message.err == nil || !strings.Contains(message.err.Error(), "binary not found") {
			t.Errorf("installBinary error = %v, want binary-not-found error", message.err)
		}
	})
}

func TestUpdateBinaryCommand(t *testing.T) {
	t.Run("reports previous active version", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		previous := createCommandInstallation(t, service, binary, "v1.0.0")
		if err := service.Versions.Set(binary.ID, previous.ID, ""); err != nil {
			t.Fatalf("set active version: %v", err)
		}
		useCommandInstallResponses(t, binary, "v2.0.0")

		message, ok := updateBinary(service, binary.UserID)().(binaryUpdatedMsg)
		if !ok {
			t.Fatal("updateBinary did not return binaryUpdatedMsg")
		}
		if message.err != nil {
			t.Fatalf("updateBinary: %v", message.err)
		}
		if message.binaryID != binary.UserID || message.oldVersion != "v1.0.0" ||
			message.newVersion != "v2.0.0" {
			t.Errorf("update message = %+v", message)
		}
	})

	t.Run("reports no active version", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		useCommandInstallResponses(t, binary, "v2.0.0")

		message := updateBinary(service, binary.UserID)().(binaryUpdatedMsg)
		if message.err != nil {
			t.Fatalf("updateBinary: %v", message.err)
		}
		if message.oldVersion != "none" {
			t.Errorf("old version = %q, want none", message.oldVersion)
		}
	})

	t.Run("returns update error", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)

		message := updateBinary(service, "missing")().(binaryUpdatedMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "binary not found") {
			t.Errorf("updateBinary error = %v, want binary-not-found error", message.err)
		}
	})
}

func TestUpdateAllBinariesCommandReportsMixedResults(t *testing.T) {
	service, root := setupCommandEnvironment(t)
	githubBinary := createCommandBinary(t, service, root, "github-tool")
	useCommandInstallResponses(t, githubBinary, "v2.0.0")
	localBinary := &database.Binary{
		UserID:   "local-tool",
		Name:     "local-tool",
		Provider: "local",
		Format:   "binary",
	}
	if err := service.Binaries.Create(localBinary); err != nil {
		t.Fatalf("create local binary: %v", err)
	}

	message, ok := updateAllBinaries(service, []BinaryWithMetadata{
		{Binary: githubBinary},
		{Binary: localBinary},
	})().(successMsg)
	if !ok {
		t.Fatal("updateAllBinaries did not return successMsg")
	}
	if message.message != "Updated 1 binaries (1 failed)" {
		t.Errorf("summary = %q, want mixed success/failure totals", message.message)
	}
}

func TestCheckForUpdatesCommand(t *testing.T) {
	t.Run("not installed", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		useCommandReleaseResponse(t, binary, "v2.0.0")

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		assertUpdateCheckMessage(t, message, "none", "v2.0.0", true, false, true)
	})

	t.Run("update available", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		installation := createCommandInstallation(t, service, binary, "v1.0.0")
		if err := service.Versions.Set(binary.ID, installation.ID, ""); err != nil {
			t.Fatalf("set active version: %v", err)
		}
		useCommandReleaseResponse(t, binary, "v2.0.0")

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		assertUpdateCheckMessage(t, message, "v1.0.0", "v2.0.0", true, false, false)
	})

	t.Run("latest active", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		installation := createCommandInstallation(t, service, binary, "v2.0.0")
		if err := service.Versions.Set(binary.ID, installation.ID, ""); err != nil {
			t.Fatalf("set active version: %v", err)
		}
		useCommandReleaseResponse(t, binary, "v2.0.0")

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		assertUpdateCheckMessage(t, message, "v2.0.0", "v2.0.0", false, false, false)
	})

	t.Run("latest installed but inactive", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		active := createCommandInstallation(t, service, binary, "v1.0.0")
		createCommandInstallation(t, service, binary, "v2.0.0")
		if err := service.Versions.Set(binary.ID, active.ID, ""); err != nil {
			t.Fatalf("set active version: %v", err)
		}
		useCommandReleaseResponse(t, binary, "v2.0.0")

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		assertUpdateCheckMessage(t, message, "v1.0.0", "v2.0.0", false, true, false)
	})

	t.Run("installed versions but none active", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		createCommandInstallation(t, service, binary, "v1.0.0")
		useCommandReleaseResponse(t, binary, "v2.0.0")

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		assertUpdateCheckMessage(t, message, "none", "v2.0.0", true, false, false)
	})

	t.Run("missing binary", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		message := checkForUpdates(service, "missing")().(updateCheckMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "binary not found") {
			t.Errorf("check error = %v, want binary-not-found error", message.err)
		}
	})

	t.Run("unsupported provider", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		binary := &database.Binary{
			UserID:   "local-tool",
			Name:     "local-tool",
			Provider: "local",
			Format:   "binary",
		}
		if err := service.Binaries.Create(binary); err != nil {
			t.Fatalf("create binary: %v", err)
		}
		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "only github provider") {
			t.Errorf("check error = %v, want unsupported-provider error", message.err)
		}
	})

	t.Run("authentication failure", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		binary.Authenticated = true
		if err := service.Binaries.Update(binary); err != nil {
			t.Fatalf("update binary: %v", err)
		}

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "failed to create HTTP client") {
			t.Errorf("check error = %v, want authentication error", message.err)
		}
	})

	t.Run("fetch failure", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
			Err: errors.New("network unavailable"),
		})
		testutil.UseDefaultTransport(t, transport)

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "network unavailable") {
			t.Errorf("check error = %v, want transport error", message.err)
		}
	})

	t.Run("active version repository failure", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		useCommandReleaseResponse(t, binary, "v2.0.0")
		if _, err := service.DB.Exec("DROP TABLE versions"); err != nil {
			t.Fatalf("drop versions table: %v", err)
		}

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "failed to get active version") {
			t.Errorf("check error = %v, want active-version repository error", message.err)
		}
	})

	t.Run("installation repository failure", func(t *testing.T) {
		service, root := setupCommandEnvironment(t)
		binary := createCommandBinary(t, service, root, "tool")
		useCommandReleaseResponse(t, binary, "v2.0.0")
		if _, err := service.DB.Exec("DROP TABLE installations"); err != nil {
			t.Fatalf("drop installations table: %v", err)
		}

		message := checkForUpdates(service, binary.UserID)().(updateCheckMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "failed to get latest installation") {
			t.Errorf("check error = %v, want installation repository error", message.err)
		}
	})
}

func TestClientForBinary(t *testing.T) {
	binary := &database.Binary{
		Name:          "tool",
		Authenticated: true,
	}

	t.Run("unauthenticated binary", func(t *testing.T) {
		model := initialModel(nil, nil)
		client, err := model.clientForBinary(&database.Binary{Name: "tool"})
		if err != nil {
			t.Fatalf("clientForBinary: %v", err)
		}
		if client == nil || client.Transport != nil {
			t.Errorf("plain client = %+v", client)
		}
	})

	t.Run("cached token", func(t *testing.T) {
		transport := testutil.NewRecordingTransport(testutil.HTTPResponse{})
		testutil.UseDefaultTransport(t, transport)
		model := initialModel(nil, nil)
		model.githubTokenResolved = true
		model.resolvedGithubToken = "cached-token"

		client, err := model.clientForBinary(binary)
		if err != nil {
			t.Fatalf("clientForBinary: %v", err)
		}
		if _, err := client.Get("https://api.github.com/cached"); err != nil {
			t.Fatalf("perform request: %v", err)
		}
		requests := transport.Requests()
		if len(requests) != 1 {
			t.Fatalf("requests = %d, want 1", len(requests))
		}
		if requests[0].Header.Get("Authorization") != "Bearer cached-token" {
			t.Errorf("authorization = %q, want cached token", requests[0].Header.Get("Authorization"))
		}
	})

	t.Run("on-demand token", func(t *testing.T) {
		clearCommandAuthEnvironment(t)
		t.Setenv("BINMATE_GITHUB_TOKEN", "fresh-token")
		transport := testutil.NewRecordingTransport(testutil.HTTPResponse{})
		testutil.UseDefaultTransport(t, transport)
		model := initialModel(nil, nil)

		client, err := model.clientForBinary(binary)
		if err != nil {
			t.Fatalf("clientForBinary: %v", err)
		}
		if _, err := client.Get("https://api.github.com/fresh"); err != nil {
			t.Fatalf("perform request: %v", err)
		}
		requests := transport.Requests()
		if len(requests) != 1 {
			t.Fatalf("requests = %d, want 1", len(requests))
		}
		if requests[0].Header.Get("Authorization") != "Bearer fresh-token" {
			t.Errorf("authorization = %q, want fresh token", requests[0].Header.Get("Authorization"))
		}
	})

	t.Run("empty resolved token is refreshed", func(t *testing.T) {
		clearCommandAuthEnvironment(t)
		model := initialModel(nil, nil)
		model.githubTokenResolved = true

		_, err := model.clientForBinary(binary)
		if err == nil {
			t.Fatal("clientForBinary should surface an unavailable authenticated token")
		}
		if !strings.Contains(err.Error(), "no GitHub token found") {
			t.Errorf("clientForBinary error = %v, want missing-token error", err)
		}
	})
}

func TestGitHubServiceCommands(t *testing.T) {
	binary := &database.Binary{
		Name:         "tool",
		ProviderPath: "owner/repo",
	}

	t.Run("repository info", func(t *testing.T) {
		transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
			Body: []byte(`{"name":"repo","full_name":"owner/repo","description":"description","stargazers_count":12,"forks_count":3,"html_url":"https://github.com/owner/repo"}`),
		})
		message := fetchRepositoryInfo(&http.Client{Transport: transport}, binary)().(githubRepoInfoMsg)
		if message.err != nil {
			t.Fatalf("fetchRepositoryInfo: %v", message.err)
		}
		if message.info == nil || message.info.FullName != "owner/repo" ||
			message.info.Stars != 12 || message.info.Forks != 3 {
			t.Errorf("repository message = %+v", message.info)
		}
	})

	t.Run("available versions", func(t *testing.T) {
		transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
			Body: []byte(`[{"name":"Release","tag_name":"v2.0.0","prerelease":true,"published_at":"2026-01-02T03:04:05Z","html_url":"https://github.com/owner/repo/releases/tag/v2.0.0"}]`),
		})
		message := fetchAvailableVersions(
			&http.Client{Transport: transport},
			binary,
			"2006-01-02",
		)().(githubAvailableVersionsMsg)
		if message.err != nil {
			t.Fatalf("fetchAvailableVersions: %v", message.err)
		}
		if len(message.versions) != 1 {
			t.Fatalf("versions = %d, want 1", len(message.versions))
		}
		release := message.versions[0]
		if release.TagName != "v2.0.0" || release.PublishedAt != "2026-01-02" ||
			!release.Prerelease {
			t.Errorf("release message = %+v", release)
		}
	})

	t.Run("release notes", func(t *testing.T) {
		transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
			Body: []byte(`{"name":"Release","tag_name":"v2.0.0","body":"Notes","published_at":"2026-01-02T03:04:05Z","html_url":"https://github.com/owner/repo/releases/tag/v2.0.0"}`),
		})
		message := fetchReleaseNotes(
			&http.Client{Transport: transport},
			binary,
			"v2.0.0",
			"2006-01-02",
		)().(githubReleaseNotesMsg)
		if message.err != nil {
			t.Fatalf("fetchReleaseNotes: %v", message.err)
		}
		if message.release == nil || message.release.Body != "Notes" ||
			message.release.PublishedAt != "2026-01-02" {
			t.Errorf("release notes message = %+v", message.release)
		}
	})

	t.Run("star repository", func(t *testing.T) {
		transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
			StatusCode: http.StatusNoContent,
		})
		message := starRepository(
			&http.Client{Transport: transport},
			binary,
		)().(githubRepoStarredMsg)
		if message.err != nil {
			t.Fatalf("starRepository: %v", message.err)
		}
	})

	t.Run("errors are wrapped in concrete messages", func(t *testing.T) {
		transportError := errors.New("network unavailable")

		repoMessage := fetchRepositoryInfo(
			&http.Client{Transport: testutil.NewRecordingTransport(testutil.HTTPResponse{Err: transportError})},
			binary,
		)().(githubRepoInfoMsg)
		if repoMessage.err == nil {
			t.Error("repository info error is nil")
		}

		versionsMessage := fetchAvailableVersions(
			&http.Client{Transport: testutil.NewRecordingTransport(testutil.HTTPResponse{Err: transportError})},
			binary,
			"2006-01-02",
		)().(githubAvailableVersionsMsg)
		if versionsMessage.err == nil {
			t.Error("available versions error is nil")
		}

		notesMessage := fetchReleaseNotes(
			&http.Client{Transport: testutil.NewRecordingTransport(testutil.HTTPResponse{Err: transportError})},
			binary,
			"latest",
			"2006-01-02",
		)().(githubReleaseNotesMsg)
		if notesMessage.err == nil {
			t.Error("release notes error is nil")
		}

		starMessage := starRepository(
			&http.Client{Transport: testutil.NewRecordingTransport(testutil.HTTPResponse{Err: transportError})},
			binary,
		)().(githubRepoStarredMsg)
		if starMessage.err == nil || !strings.Contains(starMessage.err.Error(), "failed to star repository") {
			t.Errorf("star repository error = %v", starMessage.err)
		}
	})
}

func setupCommandEnvironment(t *testing.T) (*repository.Service, string) {
	t.Helper()

	clearCommandAuthEnvironment(t)
	root := t.TempDir()
	home := filepath.Join(root, "home")
	data := filepath.Join(root, "data")
	cache := filepath.Join(root, "cache")
	for _, path := range []string{home, data, cache} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatalf("create command environment %q: %v", path, err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LOCALAPPDATA", cache)

	return testutil.NewRepositoryService(t), root
}

func clearCommandAuthEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"BINMATE_GITHUB_ASKPASS",
		"GITHUB_ASKPASS",
		"BINMATE_GITHUB_TOKEN",
		"GITHUB_TOKEN",
	} {
		t.Setenv(key, "")
	}
}

func createCommandBinary(
	t *testing.T,
	service *repository.Service,
	root string,
	id string,
) *database.Binary {
	t.Helper()

	installPath := filepath.Join(root, "bin")
	alias := id
	binary := &database.Binary{
		UserID:       id,
		Name:         id,
		Alias:        &alias,
		Provider:     "github",
		ProviderPath: "owner/repo",
		InstallPath:  &installPath,
		Format:       ".tar.gz",
	}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	return binary
}

func createCommandInstallation(
	t *testing.T,
	service *repository.Service,
	binary *database.Binary,
	version string,
) *database.Installation {
	t.Helper()

	installedPath := filepath.Join(t.TempDir(), binary.Name)
	if err := os.WriteFile(installedPath, []byte(testCommandBinaryContent), 0o755); err != nil {
		t.Fatalf("write installed binary: %v", err)
	}
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           version,
		InstalledPath:     installedPath,
		SourceURL:         "file://" + installedPath,
		FileSize:          int64(len(testCommandBinaryContent)),
		Checksum:          "checksum",
		ChecksumAlgorithm: "SHA256",
	}
	if err := service.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}
	return installation
}

func useCommandInstallResponses(
	t *testing.T,
	binary *database.Binary,
	tag string,
) *testutil.RecordingTransport {
	t.Helper()

	archivePath := testutil.NewTarGz(t, testutil.ArchiveEntry{
		Name: filepath.ToSlash(filepath.Join("bin", binary.Name)),
		Body: []byte(testCommandBinaryContent),
		Mode: 0o755,
	})
	archive, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatalf("read archive fixture: %v", err)
	}
	digest := sha256.Sum256(archive)
	assetName := commandAssetName(binary)
	release := []byte(fmt.Sprintf(
		`{"tag_name":%q,"assets":[{"id":42,"name":%q,"digest":%q,"browser_download_url":%q}]}`,
		tag,
		assetName,
		"sha256:"+hex.EncodeToString(digest[:]),
		"https://github.com/owner/repo/releases/download/"+tag+"/"+assetName,
	))

	transport := testutil.NewRecordingTransport(
		testutil.HTTPResponse{
			Header: http.Header{"Content-Type": []string{"application/json"}},
			Body:   release,
		},
		testutil.HTTPResponse{Body: archive},
	)
	testutil.UseDefaultTransport(t, transport)
	return transport
}

func useCommandReleaseResponse(
	t *testing.T,
	binary *database.Binary,
	tag string,
) *testutil.RecordingTransport {
	t.Helper()

	assetName := commandAssetName(binary)
	release := []byte(fmt.Sprintf(
		`{"tag_name":%q,"assets":[{"id":42,"name":%q}]}`,
		tag,
		assetName,
	))
	transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
		Header: http.Header{"Content-Type": []string{"application/json"}},
		Body:   release,
	})
	testutil.UseDefaultTransport(t, transport)
	return transport
}

func commandAssetName(binary *database.Binary) string {
	return fmt.Sprintf("%s_%s_%s%s", binary.Name, runtime.GOOS, runtime.GOARCH, binary.Format)
}

func assertUpdateCheckMessage(
	t *testing.T,
	message updateCheckMsg,
	current string,
	latest string,
	hasUpdate bool,
	latestInstalled bool,
	neverInstalled bool,
) {
	t.Helper()
	if message.err != nil {
		t.Fatalf("checkForUpdates: %v", message.err)
	}
	if message.currentVersion != current || message.latestVersion != latest ||
		message.hasUpdate != hasUpdate || message.latestInstalled != latestInstalled ||
		message.neverInstalled != neverInstalled {
		t.Errorf("update check message = %+v", message)
	}
}
