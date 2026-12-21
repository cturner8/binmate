package tui

import (
	"reflect"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func metadataFixture() []BinaryWithMetadata {
	return []BinaryWithMetadata{
		{
			Binary: &database.Binary{
				UserID:    "alpha-id",
				Name:      "alpha",
				Provider:  "github",
				Format:    ".tar.gz",
				UpdatedAt: 3,
			},
			InstallCount: 2,
		},
		{
			Binary: &database.Binary{
				UserID:    "beta-id",
				Name:      "Beta",
				Provider:  "gitlab",
				Format:    ".zip",
				UpdatedAt: 1,
			},
			InstallCount: 0,
		},
		{
			Binary: &database.Binary{
				UserID:    "gamma-id",
				Name:      "gamma",
				Provider:  "github",
				Format:    ".zip",
				UpdatedAt: 2,
			},
			InstallCount: 1,
		},
		{
			Binary: &database.Binary{
				UserID:    "alpha-second",
				Name:      "alpha",
				Provider:  "github",
				Format:    ".tar.gz",
				UpdatedAt: 4,
			},
			InstallCount: 2,
		},
	}
}

func TestGetBinariesWithMetadata(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := &database.Binary{
		UserID:       "tool",
		Name:         "Tool",
		Provider:     "github",
		ProviderPath: "owner/repo",
		Format:       ".zip",
	}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "v1.2.3",
		InstalledPath:     "/tmp/tool",
		Checksum:          "checksum",
		ChecksumAlgorithm: "SHA256",
		FileSize:          1,
	}
	if err := service.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}
	if err := service.Versions.Set(binary.ID, installation.ID, "/tmp/bin/tool"); err != nil {
		t.Fatalf("set active version: %v", err)
	}

	binaries, err := getBinariesWithMetadata(service)
	if err != nil {
		t.Fatalf("getBinariesWithMetadata: %v", err)
	}
	if len(binaries) != 1 {
		t.Fatalf("binaries = %d, want 1", len(binaries))
	}
	if binaries[0].ActiveVersion != "v1.2.3" {
		t.Errorf("active version = %q, want v1.2.3", binaries[0].ActiveVersion)
	}
	if binaries[0].InstallCount != 1 {
		t.Errorf("install count = %d, want 1", binaries[0].InstallCount)
	}
	if binaries[0].ActiveInstallation == nil || binaries[0].ActiveInstallation.ID != installation.ID {
		t.Errorf("active installation = %+v", binaries[0].ActiveInstallation)
	}
}

func TestGetVersionData(t *testing.T) {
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

	versions, err := getVersionsForBinary(service, binary.ID)
	if err != nil {
		t.Fatalf("getVersionsForBinary: %v", err)
	}
	if len(versions) != 1 || versions[0].ID != installation.ID {
		t.Errorf("versions = %+v", versions)
	}
	active, err := getActiveVersion(service, binary.ID)
	if err != nil {
		t.Fatalf("getActiveVersion without active: %v", err)
	}
	if active != nil {
		t.Errorf("active installation = %+v, want nil", active)
	}

	if err := service.Versions.Set(binary.ID, installation.ID, "/tmp/bin/tool"); err != nil {
		t.Fatalf("set active version: %v", err)
	}
	active, err = getActiveVersion(service, binary.ID)
	if err != nil {
		t.Fatalf("getActiveVersion: %v", err)
	}
	if active == nil || active.ID != installation.ID {
		t.Errorf("active installation = %+v", active)
	}
}

func TestDataLoadersWrapClosedDatabaseErrors(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	if err := service.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	if _, err := getBinariesWithMetadata(service); err == nil ||
		!strings.Contains(err.Error(), "failed to get binaries with metadata") {
		t.Errorf("metadata error = %v", err)
	}
	if _, err := getVersionsForBinary(service, 1); err == nil ||
		!strings.Contains(err.Error(), "failed to list installations") {
		t.Errorf("versions error = %v", err)
	}
	if _, err := getActiveVersion(service, 1); err == nil ||
		!strings.Contains(err.Error(), "failed to get active version") {
		t.Errorf("active version error = %v", err)
	}
}

func TestFilterBinaries(t *testing.T) {
	binaries := metadataFixture()
	tests := []struct {
		name    string
		pattern string
		wantIDs []string
	}{
		{name: "empty pattern", wantIDs: []string{"alpha-id", "beta-id", "gamma-id", "alpha-second"}},
		{name: "name substring ignores case", pattern: "ALP", wantIDs: []string{"alpha-id", "alpha-second"}},
		{name: "id substring", pattern: "gamma", wantIDs: []string{"gamma-id"}},
		{name: "regex name", pattern: `^B.*`, wantIDs: []string{"beta-id"}},
		{name: "invalid regex", pattern: `[`, wantIDs: []string{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			filtered := filterBinaries(binaries, test.pattern)
			gotIDs := make([]string, len(filtered))
			for i := range filtered {
				gotIDs[i] = filtered[i].Binary.UserID
			}
			if !reflect.DeepEqual(gotIDs, test.wantIDs) {
				t.Errorf("IDs = %v, want %v", gotIDs, test.wantIDs)
			}
		})
	}
}

func TestApplyFilters(t *testing.T) {
	binaries := metadataFixture()

	filtered := applyFilters(binaries, map[string]string{
		"provider": "github",
		"format":   ".tar.gz",
		"status":   "installed",
	})
	if len(filtered) != 2 {
		t.Fatalf("filtered = %d, want 2", len(filtered))
	}
	for _, binary := range filtered {
		if binary.Binary.Provider != "github" || binary.Binary.Format != ".tar.gz" ||
			binary.InstallCount == 0 {
			t.Errorf("unexpected filtered binary: %+v", binary)
		}
	}

	notInstalled := applyFilters(binaries, map[string]string{"status": "not-installed"})
	if len(notInstalled) != 1 || notInstalled[0].Binary.UserID != "beta-id" {
		t.Errorf("not-installed = %+v", notInstalled)
	}
	if same := applyFilters(binaries, nil); len(same) != len(binaries) {
		t.Errorf("nil filters changed length to %d", len(same))
	}
}

func TestSortBinaries(t *testing.T) {
	tests := []struct {
		name      string
		mode      string
		ascending bool
		wantIDs   []string
	}{
		{
			name:      "name ascending is stable",
			mode:      "name",
			ascending: true,
			wantIDs:   []string{"alpha-id", "alpha-second", "beta-id", "gamma-id"},
		},
		{
			name:      "name descending is stable",
			mode:      "name",
			ascending: false,
			wantIDs:   []string{"gamma-id", "beta-id", "alpha-id", "alpha-second"},
		},
		{
			name:      "provider ascending",
			mode:      "provider",
			ascending: true,
			wantIDs:   []string{"alpha-id", "gamma-id", "alpha-second", "beta-id"},
		},
		{
			name:      "count ascending",
			mode:      "count",
			ascending: true,
			wantIDs:   []string{"beta-id", "gamma-id", "alpha-id", "alpha-second"},
		},
		{
			name:      "updated descending",
			mode:      "updated",
			ascending: false,
			wantIDs:   []string{"alpha-second", "alpha-id", "gamma-id", "beta-id"},
		},
		{
			name:      "unknown uses name",
			mode:      "unknown",
			ascending: true,
			wantIDs:   []string{"alpha-id", "alpha-second", "beta-id", "gamma-id"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := metadataFixture()
			sorted := sortBinaries(input, test.mode, test.ascending)
			got := make([]string, len(sorted))
			for i := range sorted {
				got[i] = sorted[i].Binary.UserID
			}
			if !reflect.DeepEqual(got, test.wantIDs) {
				t.Errorf("IDs = %v, want %v", got, test.wantIDs)
			}
			if input[0].Binary.UserID != "alpha-id" || input[1].Binary.UserID != "beta-id" {
				t.Error("sortBinaries mutated its input")
			}
		})
	}
}

func TestGetDisplayBinariesCombinesFiltersSearchAndSort(t *testing.T) {
	display := getDisplayBinaries(
		metadataFixture(),
		map[string]string{"provider": "github", "status": "installed"},
		"alpha",
		"updated",
		false,
	)
	got := make([]string, len(display))
	for i := range display {
		got[i] = display[i].Binary.UserID
	}
	want := []string{"alpha-second", "alpha-id"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("display IDs = %v, want %v", got, want)
	}
}
