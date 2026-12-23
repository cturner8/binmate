package tui

import (
	"strings"
	"testing"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
)

func TestViewDispatchesAllViews(t *testing.T) {
	base := func() model {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.loading = false
		return m
	}

	tests := []struct {
		name    string
		prepare func(*model)
		want    string
	}{
		{
			name: "binaries",
			prepare: func(m *model) {
				m.currentView = viewBinariesList
			},
			want: "No binaries configured",
		},
		{
			name: "versions",
			prepare: func(m *model) {
				m.currentView = viewVersions
				m.selectedBinary = &database.Binary{Name: "Tool"}
			},
			want: "Installed Versions",
		},
		{
			name: "add URL",
			prepare: func(m *model) {
				m.currentView = viewAddBinaryURL
			},
			want: "Enter GitHub Release URL",
		},
		{
			name: "add form",
			prepare: func(m *model) {
				m.currentView = viewAddBinaryForm
			},
			want: "No binary data available",
		},
		{
			name: "install",
			prepare: func(m *model) {
				m.currentView = viewInstallBinary
				m.installBinaryID = "tool"
			},
			want: "Install Binary - tool",
		},
		{
			name: "import",
			prepare: func(m *model) {
				m.currentView = viewImportBinary
			},
			want: "Import Existing Binary",
		},
		{
			name: "configuration",
			prepare: func(m *model) {
				m.currentView = viewConfiguration
			},
			want: "Configuration Settings",
		},
		{
			name: "help",
			prepare: func(m *model) {
				m.currentView = viewHelp
			},
			want: "Welcome to Binmate",
		},
		{
			name: "release notes",
			prepare: func(m *model) {
				m.currentView = viewReleaseNotes
			},
			want: "Release Notes",
		},
		{
			name: "available versions",
			prepare: func(m *model) {
				m.currentView = viewAvailableVersions
			},
			want: "Available Versions",
		},
		{
			name: "repository",
			prepare: func(m *model) {
				m.currentView = viewRepositoryInfo
			},
			want: "Repository Information",
		},
		{
			name: "unknown",
			prepare: func(m *model) {
				m.currentView = viewState(99)
			},
			want: "Unknown view",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := base()
			test.prepare(&m)
			view := m.View()
			if view.WindowTitle != "binmate" {
				t.Errorf("window title = %q, want binmate", view.WindowTitle)
			}
			if !strings.Contains(stripANSI(view.Content), test.want) {
				t.Errorf("view content does not contain %q:\n%s", test.want, stripANSI(view.Content))
			}
		})
	}
}

func TestRenderAddBinaryViews(t *testing.T) {
	t.Run("URL with error", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewAddBinaryURL
		m.errorMessage = "invalid input"

		output := stripANSI(m.renderAddBinaryURL())
		for _, want := range []string{"Error: invalid input", "GitHub Release URL", "Type URL"} {
			if !strings.Contains(output, want) {
				t.Errorf("URL view missing %q", want)
			}
		}
	})

	t.Run("populated form", func(t *testing.T) {
		parsed := &parsedBinaryConfig{
			userID:        "tool",
			name:          "Tool",
			provider:      "github",
			path:          "owner/repo",
			format:        ".zip",
			installPath:   "/tmp/bin",
			assetRegex:    "tool.*",
			releaseRegex:  "v.*",
			authenticated: true,
		}
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewAddBinaryForm
		m.parsedBinary = parsed
		m.formInputs = createFormInputs(parsed)
		m.formInputs[0].Focus()

		output := stripANSI(m.renderAddBinaryForm())
		for _, want := range []string{
			"Configure the binary details",
			"User ID",
			"owner/repo",
			"/tmp/bin",
			"true",
			"ctrl+s: save",
		} {
			if !strings.Contains(output, want) {
				t.Errorf("form view missing %q", want)
			}
		}
	})
}

func TestRenderInstallAndImportViews(t *testing.T) {
	t.Run("install progress and messages", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewInstallBinary
		m.installBinaryID = "tool"
		m.binaries = []BinaryWithMetadata{
			{Binary: &database.Binary{Name: "Friendly Tool"}},
		}
		m.errorMessage = "download failed"
		m.successMessage = "previous success"
		m.installingInProgress = true

		output := stripANSI(m.renderInstallBinary())
		for _, want := range []string{"Install Binary - Friendly Tool", "download failed", "Installing Friendly Tool"} {
			if !strings.Contains(output, want) {
				t.Errorf("install progress view missing %q", want)
			}
		}
		if strings.Contains(output, "Enter the version") {
			t.Error("install form should be hidden while installation is in progress")
		}
	})

	t.Run("install form", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewInstallBinary
		m.installBinaryID = "tool"
		m.installVersionInput.SetValue("v2.0.0")

		output := stripANSI(m.renderInstallBinary())
		for _, want := range []string{"Install Binary - tool", "v2.0.0", "Use 'latest'", "enter: install"} {
			if !strings.Contains(output, want) {
				t.Errorf("install form missing %q", want)
			}
		}
	})

	t.Run("import messages and fields", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewImportBinary
		m.errorMessage = "bad path"
		m.successMessage = "imported"

		output := stripANSI(m.renderImportBinary())
		for _, want := range []string{
			"Error: bad path",
			"✓ imported",
			"Binary Path:",
			"Binary Name:",
			"GitHub Release URL:",
			"Version:",
		} {
			if !strings.Contains(output, want) {
				t.Errorf("import view missing %q", want)
			}
		}
	})
}

func TestRenderBinariesListInteractiveStates(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.currentView = viewBinariesList
	m.loading = false
	m.width = 100
	m.binaries = metadataFixture()
	m.searchMode = true
	m.searchTextInput.SetValue("alpha")
	m.sortMode = "provider"
	m.sortAscending = false
	m.bulkSelectMode = true
	m.selectedBinaries[0] = true

	output := stripANSI(m.renderBinariesList())
	for _, want := range []string{"Search Binaries", "Bulk Mode: 1 selected", "Sort: provider ↓", "☑", "alpha"} {
		if !strings.Contains(output, want) {
			t.Errorf("search/bulk view missing %q", want)
		}
	}

	m.searchMode = false
	m.filterPanelOpen = true
	m.activeFilters = map[string]string{"provider": "github"}
	output = stripANSI(m.renderBinariesList())
	for _, want := range []string{"Active filters:", "provider: github", "Filter by:", "Clear all filters"} {
		if !strings.Contains(output, want) {
			t.Errorf("filter view missing %q", want)
		}
	}

	m.filterPanelOpen = false
	m.searchQuery = "alpha"
	m.errorMessage = "load warning"
	m.successMessage = "sorted"
	m.bulkRemoveCount = 2
	m.confirmingRemove = true
	output = stripANSI(m.renderBinariesList())
	for _, want := range []string{
		"Error: load warning",
		"✓ sorted",
		"Remove 2 selected binaries?",
		"delete files from disk",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("confirmation view missing %q", want)
		}
	}

	m.confirmingRemove = false
	m.binaries = []BinaryWithMetadata{
		{Binary: &database.Binary{Name: "Low count", Provider: "github"}, InstallCount: 1},
		{Binary: &database.Binary{Name: "High count", Provider: "github"}, InstallCount: 3},
	}
	m.searchQuery = ""
	m.activeFilters = nil
	m.sortMode = "count"
	m.sortAscending = false
	output = stripANSI(m.renderBinariesList())
	highIndex := strings.Index(output, "High count")
	lowIndex := strings.Index(output, "Low count")
	if highIndex == -1 || lowIndex == -1 || highIndex >= lowIndex {
		t.Errorf("descending count rows are not in the expected order:\n%s", output)
	}
}

func TestRenderGitHubViews(t *testing.T) {
	t.Run("release loading and errors", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewReleaseNotes
		m.githubLoading = true
		if output := stripANSI(m.renderReleaseNotes()); !strings.Contains(output, "Loading release notes") {
			t.Errorf("loading release view = %q", output)
		}

		m.githubLoading = false
		m.githubError = "API unavailable"
		if output := stripANSI(m.renderReleaseNotes()); !strings.Contains(output, "Error: API unavailable") {
			t.Errorf("error release view = %q", output)
		}
	})

	t.Run("populated and prerelease notes", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewReleaseNotes
		m.width = 10
		m.githubReleaseInfo = &githubReleaseInfo{
			Name:        "Beta",
			TagName:     "v2.0.0",
			Body:        "First line\n\nLast line",
			Prerelease:  true,
			PublishedAt: "2026-01-02",
			HTMLURL:     "https://github.com/owner/repo/releases/tag/v2.0.0",
		}

		output := stripANSI(m.renderReleaseNotes())
		for _, want := range []string{
			"v2.0.0 (Beta) [Pre-release]",
			"Published: 2026-01-02",
			"First line",
			"Last line",
			"URL:",
		} {
			if !strings.Contains(output, want) {
				t.Errorf("release notes missing %q", want)
			}
		}

		m.githubReleaseInfo.Body = ""
		output = stripANSI(m.renderReleaseNotes())
		if !strings.Contains(output, "No release notes available") {
			t.Errorf("empty release body view = %q", output)
		}
	})

	t.Run("available versions states", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewAvailableVersions
		m.selectedBinary = &database.Binary{Name: "Tool"}
		m.githubAvailableVers = []githubReleaseInfo{
			{TagName: "v1.0.0", PublishedAt: "2025-01-01"},
			{TagName: "v2.0.0-beta", PublishedAt: "2026-01-01", Prerelease: true},
		}
		m.selectedAvailableVersionIdx = 1

		output := stripANSI(m.renderAvailableVersions())
		for _, want := range []string{"Binary: Tool", "v1.0.0", "v2.0.0-beta", "Pre-release"} {
			if !strings.Contains(output, want) {
				t.Errorf("available versions missing %q", want)
			}
		}

		m.githubAvailableVers = nil
		output = stripANSI(m.renderAvailableVersions())
		if !strings.Contains(output, "No versions available") {
			t.Errorf("empty versions view = %q", output)
		}

		m.githubLoading = true
		if output = stripANSI(m.renderAvailableVersions()); !strings.Contains(output, "Loading available versions") {
			t.Errorf("loading versions view = %q", output)
		}
		m.githubLoading = false
		m.githubError = "rate limited"
		if output = stripANSI(m.renderAvailableVersions()); !strings.Contains(output, "Error: rate limited") {
			t.Errorf("error versions view = %q", output)
		}
	})

	t.Run("repository states", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewRepositoryInfo
		m.successMessage = "starred"
		m.githubRepoInfo = &githubRepositoryInfo{
			FullName:    "owner/repo",
			Description: "A useful repository",
			Stars:       1234567,
			Forks:       42,
			HTMLURL:     "https://github.com/owner/repo",
		}

		output := stripANSI(m.renderRepositoryInfo())
		for _, want := range []string{
			"✓ starred",
			"owner/repo",
			"A useful repository",
			"1,234,567",
			"Forks: 42",
		} {
			if !strings.Contains(output, want) {
				t.Errorf("repository view missing %q", want)
			}
		}

		m.githubRepoInfo = nil
		output = stripANSI(m.renderRepositoryInfo())
		if !strings.Contains(output, "No repository information available") {
			t.Errorf("empty repository view = %q", output)
		}

		m.githubLoading = true
		output = stripANSI(m.renderRepositoryInfo())
		if !strings.Contains(output, "Loading repository information") {
			t.Errorf("loading repository view = %q", output)
		}

		m.githubLoading = false
		m.githubError = "not found"
		output = stripANSI(m.renderRepositoryInfo())
		if !strings.Contains(output, "Error: not found") {
			t.Errorf("error repository view = %q", output)
		}
	})
}

func TestViewHelpersCoverAllStates(t *testing.T) {
	helpTests := []struct {
		view viewState
		want string
	}{
		{viewBinariesList, "↑/↓: navigate • enter: versions"},
		{viewVersions, "s/enter: switch • i: install"},
		{viewAddBinaryURL, "Type URL • enter: parse"},
		{viewAddBinaryForm, "tab/shift+tab: navigate fields"},
		{viewConfiguration, "s: sync config to database"},
		{viewHelp, "switch tabs • q: quit"},
		{viewReleaseNotes, "esc: back • q: quit"},
		{viewAvailableVersions, "enter/l: release notes • i: install selected"},
		{viewRepositoryInfo, "s: star repository • esc: back"},
		{viewInstallBinary, "q: quit"},
		{viewImportBinary, "q: quit"},
		{viewState(99), "q: quit"},
	}
	for _, test := range helpTests {
		if got := getHelpText(test.view); !strings.Contains(got, test.want) {
			t.Errorf("getHelpText(%v) = %q, want substring %q", test.view, got, test.want)
		}
	}

	numberTests := map[int]string{
		0:        "0",
		12:       "12",
		1234:     "1,234",
		1234567:  "1,234,567",
		-1234567: "-1,234,567",
	}
	for input, want := range numberTests {
		if got := formatIntWithCommas(input); got != want {
			t.Errorf("formatIntWithCommas(%d) = %q, want %q", input, got, want)
		}
	}
}
