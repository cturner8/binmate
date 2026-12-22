package tui

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
	"cturner8/binmate/internal/testutil"
)

// ansiEscape matches ANSI escape sequences so they can be stripped from rendered output.
// Lipgloss v2 wraps each character individually, so plain-text comparisons must use stripped output.
var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string {
	return ansiEscape.ReplaceAllString(s, "")
}

func TestRenderBinariesList_EmptyState(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.binaries = []BinaryWithMetadata{}
	m.width = 80

	result := m.renderBinariesList()

	expectedStrings := []string{
		"Binmate",
		"No binaries configured",
		"Press 'a' to add a binary",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderBinariesList() empty state should contain %q", expected)
		}
	}
}

func TestRenderBinariesList_LoadingState(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = true
	m.width = 80

	result := m.renderBinariesList()

	expectedStrings := []string{
		"Binmate",
		"Loading binaries...",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderBinariesList() loading state should contain %q", expected)
		}
	}
}

func TestRenderBinariesList_WithBinaries(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.binaries = []BinaryWithMetadata{
		{
			Binary: &database.Binary{
				ID:           1,
				UserID:       "go",
				Name:         "Go",
				Provider:     "github",
				ProviderPath: "golang/go",
				Format:       "tar.gz",
			},
			ActiveVersion: "1.21.0",
			InstallCount:  3,
		},
		{
			Binary: &database.Binary{
				ID:           2,
				UserID:       "node",
				Name:         "Node.js",
				Provider:     "github",
				ProviderPath: "nodejs/node",
				Format:       "tar.xz",
			},
			ActiveVersion: "20.0.0",
			InstallCount:  2,
		},
	}
	m.selectedIndex = 0
	m.width = 80

	result := m.renderBinariesList()

	expectedStrings := []string{
		"Binmate",
		"Name",
		"Provider",
		"Active Version",
		"Installed",
		"Go",
		"github",
		"1.21.0",
		"3",
		"Node.js",
		"20.0.0",
		"2",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderBinariesList() with binaries should contain %q", expected)
		}
	}
}

func TestRenderBinariesList_WithErrorMessage(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.binaries = []BinaryWithMetadata{
		{
			Binary: &database.Binary{
				ID:       1,
				UserID:   "test",
				Name:     "Test",
				Provider: "github",
			},
			ActiveVersion: "1.0.0",
			InstallCount:  1,
		},
	}
	m.errorMessage = "Failed to load binaries"
	m.width = 80

	result := m.renderBinariesList()

	if !strings.Contains(stripANSI(result), "Error: Failed to load binaries") {
		t.Errorf("renderBinariesList() should display error message")
	}
}

func TestRenderBinariesList_WithSuccessMessage(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.binaries = []BinaryWithMetadata{
		{
			Binary: &database.Binary{
				ID:       1,
				UserID:   "test",
				Name:     "Test",
				Provider: "github",
			},
			ActiveVersion: "1.0.0",
			InstallCount:  1,
		},
	}
	m.successMessage = "Binary added successfully"
	m.width = 80

	result := m.renderBinariesList()

	if !strings.Contains(stripANSI(result), "Binary added successfully") {
		t.Errorf("renderBinariesList() should display success message")
	}
}

func TestRenderBinariesList_ConfirmingRemove(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.binaries = []BinaryWithMetadata{
		{
			Binary: &database.Binary{
				ID:       1,
				UserID:   "test-binary",
				Name:     "Test",
				Provider: "github",
			},
			ActiveVersion: "1.0.0",
			InstallCount:  1,
		},
	}
	m.confirmingRemove = true
	m.removeBinaryID = "test-binary"
	m.width = 80

	result := m.renderBinariesList()

	expectedStrings := []string{
		"Remove binary 'test-binary'?",
		"Press 'y' to remove from database only",
		"Press 'Y' (Shift+Y) to also delete files from disk",
		"Press 'n' or Esc to cancel",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderBinariesList() confirming remove should contain %q", expected)
		}
	}
}

func TestRenderVersions_EmptyState(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.selectedBinary = &database.Binary{
		ID:           1,
		UserID:       "go",
		Name:         "Go",
		Provider:     "github",
		ProviderPath: "golang/go",
		Format:       "tar.gz",
	}
	m.installations = []*database.Installation{}
	m.width = 80

	result := m.renderVersions()

	expectedStrings := []string{
		"Go - Installed Versions",
		"Binary Details:",
		"Provider: github",
		"Path: golang/go",
		"Format: tar.gz",
		"No versions installed",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderVersions() empty state should contain %q", expected)
		}
	}
}

func TestRenderVersions_LoadingState(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = true
	m.selectedBinary = &database.Binary{
		ID:           1,
		UserID:       "go",
		Name:         "Go",
		Provider:     "github",
		ProviderPath: "golang/go",
		Format:       "tar.gz",
	}
	m.width = 80

	result := m.renderVersions()

	expectedStrings := []string{
		"Go - Installed Versions",
		"Loading versions...",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderVersions() loading state should contain %q", expected)
		}
	}
}

func TestRenderVersions_WithInstallations(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := &database.Binary{
		UserID:       "go",
		Name:         "Go",
		Provider:     "github",
		ProviderPath: "golang/go",
		Format:       "tar.gz",
	}
	if err := service.Binaries.Create(binary); err != nil {
		t.Fatalf("create binary: %v", err)
	}
	installation := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "1.21.0",
		InstalledPath:     "/home/user/.local/share/binmate/installations/go/1.21.0/bin/go",
		FileSize:          104857600,
		InstalledAt:       time.Now().Unix(),
		Checksum:          "checksum",
		ChecksumAlgorithm: "SHA256",
	}
	if err := service.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}
	if err := service.Versions.Set(binary.ID, installation.ID, "/home/user/.local/bin/go"); err != nil {
		t.Fatalf("set active version: %v", err)
	}
	inactive := &database.Installation{
		BinaryID:          binary.ID,
		Version:           "1.20.0",
		InstalledPath:     "/home/user/.local/share/binmate/installations/go/1.20.0/bin/go",
		FileSize:          100000000,
		InstalledAt:       time.Now().Unix(),
		Checksum:          "inactive-checksum",
		ChecksumAlgorithm: "SHA256",
	}
	if err := service.Installations.Create(inactive); err != nil {
		t.Fatalf("create inactive installation: %v", err)
	}

	m := initialModel(service, &config.Config{})
	m.loading = false
	m.selectedBinary = binary
	m.installations = []*database.Installation{installation, inactive}
	m.selectedVersionIdx = 0
	m.width = 80

	result := m.renderVersions()

	expectedStrings := []string{
		"Go - Installed Versions",
		"Version",
		"Installed",
		"Size",
		"Path",
		"1.21.0",
		"MB",
	}

	plainResult := stripANSI(result)
	for _, expected := range expectedStrings {
		if !strings.Contains(plainResult, expected) {
			t.Errorf("renderVersions() with installations should contain %q", expected)
		}
	}

	var activeRow, inactiveRow string
	for _, line := range strings.Split(plainResult, "\n") {
		switch {
		case strings.Contains(line, "1.21.0"):
			activeRow = line
		case strings.Contains(line, "1.20.0"):
			inactiveRow = line
		}
	}
	if activeRow == "" || inactiveRow == "" {
		t.Fatalf("rendered version rows not found in:\n%s", plainResult)
	}
	if !strings.Contains(activeRow, "✓") {
		t.Errorf("active row is missing marker: %q", activeRow)
	}
	if strings.Contains(inactiveRow, "✓") {
		t.Errorf("inactive row contains active marker: %q", inactiveRow)
	}
}

func TestRenderDownloads(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.width = 80

	result := m.renderDownloads()

	expectedStrings := []string{
		"Binmate",
		"Cached Downloads",
		"Downloads management features:",
		"View all cached downloads",
		"Clear individual downloads",
		"Full implementation pending",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderDownloads() should contain %q", expected)
		}
	}
}

func TestRenderDownloads_LoadingState(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = true
	m.width = 80

	result := m.renderDownloads()

	if !strings.Contains(stripANSI(result), "Loading downloads...") {
		t.Errorf("renderDownloads() loading state should contain loading message")
	}
}

func TestRenderConfiguration(t *testing.T) {
	cfg := &config.Config{
		Version: 1,
		TUI: config.TUIConfig{
			DateFormat: "2006-01-02",
		},
		LogLevel: "info",
		Binaries: []config.Binary{
			{
				Id:       "go",
				Name:     "Go",
				Provider: "github",
			},
			{
				Id:       "node",
				Name:     "Node.js",
				Provider: "github",
			},
		},
	}

	m := initialModel(&repository.Service{}, cfg)
	m.loading = false
	m.width = 80

	result := m.renderConfiguration()

	expectedStrings := []string{
		"Binmate",
		"Configuration Settings",
		"Version: 1",
		"Binaries in config: 2",
		"Date Format: 2006-01-02",
		"Log Level: info",
		"Configured Binaries:",
		"Go (go)",
		"Node.js (node)",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderConfiguration() should contain %q", expected)
		}
	}
}

func TestRenderConfiguration_NoConfig(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.config = nil
	m.width = 80

	result := m.renderConfiguration()

	if !strings.Contains(stripANSI(result), "No configuration loaded") {
		t.Errorf("renderConfiguration() with no config should show empty message")
	}
}

func TestRenderConfiguration_LoadingState(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = true
	m.width = 80

	result := m.renderConfiguration()

	if !strings.Contains(stripANSI(result), "Syncing configuration...") {
		t.Errorf("renderConfiguration() loading state should contain syncing message")
	}
}

func TestRenderConfiguration_ManyBinaries(t *testing.T) {
	binaries := make([]config.Binary, 10)
	for i := 0; i < 10; i++ {
		binaries[i] = config.Binary{
			Id:       "binary-" + string(rune('0'+i)),
			Name:     "Binary " + string(rune('0'+i)),
			Provider: "github",
		}
	}

	cfg := &config.Config{
		Version:  1,
		Binaries: binaries,
	}

	m := initialModel(&repository.Service{}, cfg)
	m.loading = false
	m.width = 80

	result := m.renderConfiguration()

	if !strings.Contains(stripANSI(result), "... and 5 more") {
		t.Errorf("renderConfiguration() with many binaries should show truncation message")
	}
}

func TestRenderHelp(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.width = 80

	result := m.renderHelp()

	expectedStrings := []string{
		"Binmate",
		"Welcome to Binmate",
		"Binaries List View",
		"Versions View",
		"Configuration View",
		"General Navigation",
		"Tips",
		"↑/↓      Navigate through binaries",
		"Enter    View installed versions",
		"a        Add new binary",
		"s        Sync config file to database",
		"q        Quit application",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderHelp() should contain %q", expected)
		}
	}
}

func TestRenderTabs_BinariesListView(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.currentView = viewBinariesList
	m.width = 80

	result := m.renderTabs()

	expectedStrings := []string{
		"Binaries",
		"Config",
		"Help",
	}

	for _, expected := range expectedStrings {
		if !strings.Contains(stripANSI(result), expected) {
			t.Errorf("renderTabs() should contain tab %q", expected)
		}
	}
}

func TestRenderTabs_HiddenInVersionsView(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.currentView = viewVersions

	result := m.renderTabs()

	if result != "" {
		t.Errorf("renderTabs() should be empty in versions view, got %q", result)
	}
}

func TestRenderTabs_HiddenInAddBinaryViews(t *testing.T) {
	views := []viewState{viewAddBinaryURL, viewAddBinaryForm}

	for _, view := range views {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = view

		result := m.renderTabs()

		if result != "" {
			t.Errorf("renderTabs() should be empty in %s view, got %q", view.String(), result)
		}
	}
}
