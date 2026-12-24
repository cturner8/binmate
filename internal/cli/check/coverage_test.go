package check

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestCheckCommandAllMixedProvidersAndVersions(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})

	local := &database.Binary{
		UserID:   "local",
		Name:     "Local",
		Provider: "local",
		Format:   "binary",
	}
	upToDate := checkBinary(t, "current", "Current")
	update := checkBinary(t, "update", "Update")
	if err := DBService.Binaries.Create(local); err != nil {
		t.Fatalf("create local binary: %v", err)
	}
	addActiveInstallation(t, upToDate, "v2.0.0")
	addActiveInstallation(t, update, "v1.0.0")

	transport := testutil.NewRecordingTransport(
		checkReleaseResponse("v2.0.0", "current"),
		checkReleaseResponse("v2.0.0", "update"),
	)
	testutil.UseDefaultTransport(t, transport)

	command := NewCommand()
	command.SetArgs([]string{"--all"})
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetErr(&output)
	if err := command.Execute(); err != nil {
		t.Fatalf("execute check all: %v\n%s", err, output.String())
	}
	for _, want := range []string{
		"Current: Up to date (v2.0.0)",
		"Update: Update available v1.0.0",
		"Skipping Local: only github provider is supported",
		"1 update(s) available",
		"1 check(s) skipped",
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("mixed check output missing %q:\n%s", want, output.String())
		}
	}
	if requests := transport.Requests(); len(requests) != 2 {
		t.Errorf("GitHub requests = %d, want 2", len(requests))
	}
}

func TestCheckCommandAllHandlesPerBinaryFailures(t *testing.T) {
	t.Run("authentication", func(t *testing.T) {
		DBService = testutil.NewRepositoryService(t)
		Config = &config.Config{}
		t.Cleanup(func() {
			DBService = nil
			Config = nil
		})
		clearCheckAuthEnvironment(t)
		binary := checkBinary(t, "private", "Private")
		binary.Authenticated = true
		if err := DBService.Binaries.Update(binary); err != nil {
			t.Fatalf("update binary authentication: %v", err)
		}

		command := NewCommand()
		command.SetArgs([]string{"--all"})
		var output bytes.Buffer
		command.SetOut(&output)
		err := command.Execute()
		if err == nil || !strings.Contains(err.Error(), "1 check(s) failed") {
			t.Fatalf("execute check all error = %v, want aggregate failure", err)
		}
		if !strings.Contains(output.String(), "Failed to check Private") ||
			!strings.Contains(output.String(), "1 check(s) failed") ||
			strings.Contains(output.String(), "All binaries are up to date") {
			t.Errorf("authentication failure output = %q", output.String())
		}
	})

	t.Run("fetch", func(t *testing.T) {
		DBService = testutil.NewRepositoryService(t)
		Config = &config.Config{}
		t.Cleanup(func() {
			DBService = nil
			Config = nil
		})
		checkBinary(t, "broken", "Broken")
		testutil.UseDefaultTransport(t, testutil.NewRecordingTransport(
			testutil.HTTPResponse{Err: errors.New("network unavailable")},
		))

		command := NewCommand()
		command.SetArgs([]string{"--all"})
		var output bytes.Buffer
		command.SetOut(&output)
		err := command.Execute()
		if err == nil || !strings.Contains(err.Error(), "1 check(s) failed") {
			t.Fatalf("execute check all error = %v, want aggregate failure", err)
		}
		if !strings.Contains(output.String(), "Failed to check Broken") ||
			!strings.Contains(output.String(), "network unavailable") ||
			!strings.Contains(output.String(), "1 check(s) failed") {
			t.Errorf("fetch failure output = %q", output.String())
		}
	})

	t.Run("list", func(t *testing.T) {
		DBService = testutil.NewRepositoryService(t)
		Config = &config.Config{}
		t.Cleanup(func() {
			DBService = nil
			Config = nil
		})
		if err := DBService.Close(); err != nil {
			t.Fatalf("close database: %v", err)
		}

		command := NewCommand()
		command.SetArgs([]string{"--all"})
		err := command.Execute()
		if err == nil || !strings.Contains(err.Error(), "failed to list binaries") {
			t.Errorf("list failure = %v", err)
		}
	})
}

func TestCheckCommandAllReportsAllUpToDate(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})
	binary := checkBinary(t, "current", "Current")
	addActiveInstallation(t, binary, "v2.0.0")
	testutil.UseDefaultTransport(t, testutil.NewRecordingTransport(
		checkReleaseResponse("v2.0.0", "current"),
	))

	result := testutil.ExecuteCommand(t, NewCommand(), "--all")
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	if !strings.Contains(string(result.Output), "All binaries are up to date") {
		t.Errorf("output = %q", result.Output)
	}
}

func TestCheckCommandSingleReportsClientAndFetchFailures(t *testing.T) {
	DBService = testutil.NewRepositoryService(t)
	Config = &config.Config{}
	t.Cleanup(func() {
		DBService = nil
		Config = nil
	})
	clearCheckAuthEnvironment(t)

	private := checkBinary(t, "private", "Private")
	private.Authenticated = true
	if err := DBService.Binaries.Update(private); err != nil {
		t.Fatalf("update private binary: %v", err)
	}
	command := NewCommand()
	command.SetArgs([]string{"--binary", "private"})
	err := command.Execute()
	if err == nil || !strings.Contains(err.Error(), "failed to create HTTP client") {
		t.Errorf("authentication failure = %v", err)
	}

	broken := checkBinary(t, "broken", "Broken")
	testutil.UseDefaultTransport(t, testutil.NewRecordingTransport(
		testutil.HTTPResponse{Err: errors.New("network unavailable")},
	))
	command = NewCommand()
	command.SetArgs([]string{"--binary", broken.UserID})
	err = command.Execute()
	if err == nil || !strings.Contains(err.Error(), "failed to fetch latest release") {
		t.Errorf("fetch failure = %v", err)
	}
}

func checkBinary(t *testing.T, id, name string) *database.Binary {
	t.Helper()
	binary := &database.Binary{
		UserID:       id,
		Name:         name,
		Provider:     "github",
		ProviderPath: "owner/" + id,
		Format:       ".zip",
	}
	if err := DBService.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary %q: %v", id, err)
	}
	return binary
}

func addActiveInstallation(t *testing.T, binary *database.Binary, version string) {
	t.Helper()
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           version,
		InstalledPath:     "/tmp/" + binary.UserID,
		Checksum:          "checksum",
		ChecksumAlgorithm: "SHA256",
	}
	if err := DBService.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}
	if err := DBService.Versions.Set(binary.ID, installation.ID, "/tmp/bin/"+binary.UserID); err != nil {
		t.Fatalf("set active version: %v", err)
	}
}

func checkReleaseResponse(tag, name string) testutil.HTTPResponse {
	assetName := fmt.Sprintf("%s_%s_%s.zip", name, runtime.GOOS, runtime.GOARCH)
	return testutil.HTTPResponse{
		Header: http.Header{"Content-Type": []string{"application/json"}},
		Body: []byte(fmt.Sprintf(
			`{"tag_name":%q,"assets":[{"id":42,"name":%q}]}`,
			tag,
			assetName,
		)),
	}
}

func clearCheckAuthEnvironment(t *testing.T) {
	t.Helper()
	testutil.ClearGitHubAuth(t)
}
