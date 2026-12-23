package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestBinariesListBulkAndFilterBranches(t *testing.T) {
	t.Run("bulk remove confirmation", func(t *testing.T) {
		for _, key := range []string{"y", "Y"} {
			t.Run(key, func(t *testing.T) {
				state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
				state.binaries = metadataFixture()[:2]
				state.bulkSelectMode = true
				state.selectedBinaries = map[int]bool{0: true, 1: true}
				state.confirmingRemove = true
				state.removeBinaryID = "stale"

				updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: rune(key[0]), Text: key})
				result := updated.(model)
				if result.confirmingRemove || result.bulkSelectMode || result.removeBinaryID != "" ||
					len(result.selectedBinaries) != 0 {
					t.Errorf("bulk remove state was not reset: %+v", result)
				}
				batch, ok := command().(tea.BatchMsg)
				if !ok || len(batch) != 2 {
					t.Errorf("bulk remove command = %T %v, want batch of 2", command(), command)
				}
			})
		}
	})

	t.Run("bulk remove ignores invalid indexes", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.binaries = metadataFixture()[:1]
		state.bulkSelectMode = true
		state.selectedBinaries = map[int]bool{9: true}
		state.confirmingRemove = true

		updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: 'y', Text: "y"})
		if command != nil {
			t.Error("bulk remove with no valid selections returned a command")
		}
		result := updated.(model)
		if result.confirmingRemove || result.bulkSelectMode || len(result.selectedBinaries) != 0 {
			t.Errorf("invalid bulk remove state = confirming %v bulk %v selected %v",
				result.confirmingRemove, result.bulkSelectMode, result.selectedBinaries)
		}
	})

	t.Run("filter toggle and close branches", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.filterPanelOpen = true
		state.activeFilters = map[string]string{
			"provider": "github",
			"format":   ".tar.gz",
			"status":   "installed",
		}

		updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: '1', Text: "1"})
		state = updated.(model)
		updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '2', Text: "2"})
		state = updated.(model)
		updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '2', Text: "2"})
		state = updated.(model)
		updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '3', Text: "3"})
		state = updated.(model)
		updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '3', Text: "3"})
		state = updated.(model)
		updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: tea.KeyEsc})
		state = updated.(model)

		if state.filterPanelOpen {
			t.Error("escape did not close the filter panel")
		}
		if _, ok := state.activeFilters["provider"]; ok {
			t.Error("provider filter remained enabled")
		}
		if _, ok := state.activeFilters["format"]; ok {
			t.Error("format filter remained enabled")
		}
		if _, ok := state.activeFilters["status"]; ok {
			t.Error("status filter remained enabled")
		}
	})
}

func TestBinariesListActionAndBoundaryBranches(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.binaries = metadataFixture()
	state.selectedIndex = 0

	actions := []struct {
		name  string
		key   tea.KeyPressMsg
		check func(t *testing.T, before, after model, command tea.Cmd)
	}{
		{
			name: "tab switch",
			key:  tea.KeyPressMsg{Code: '2', Text: "2"},
			check: func(t *testing.T, _, after model, command tea.Cmd) {
				if command != nil || after.currentView != viewConfiguration {
					t.Errorf("tab switch view=%v command=%v", after.currentView, command)
				}
			},
		},
		{
			name: "single update",
			key:  tea.KeyPressMsg{Code: 'u', Text: "u"},
			check: func(t *testing.T, _, after model, command tea.Cmd) {
				if command == nil || after.errorMessage != "" || after.successMessage != "" {
					t.Errorf("single update state message=%q success=%q command=%v",
						after.errorMessage, after.successMessage, command)
				}
			},
		},
		{
			name: "bulk update",
			key:  tea.KeyPressMsg{Code: 'U', Text: "U"},
			check: func(t *testing.T, _, after model, command tea.Cmd) {
				if command == nil || !after.loading || !after.bulkOperationInProgress {
					t.Errorf("bulk update loading=%v inProgress=%v command=%v",
						after.loading, after.bulkOperationInProgress, command)
				}
			},
		},
		{
			name: "check updates",
			key:  tea.KeyPressMsg{Code: 'c', Text: "c"},
			check: func(t *testing.T, _, after model, command tea.Cmd) {
				if command == nil || !after.loading {
					t.Errorf("check updates loading=%v command=%v", after.loading, command)
				}
			},
		},
		{
			name: "search",
			key:  tea.KeyPressMsg{Code: '/', Text: "/"},
			check: func(t *testing.T, _, after model, command tea.Cmd) {
				if command != nil || !after.searchMode || !after.searchTextInput.Focused() {
					t.Errorf("search mode=%v focused=%v command=%v",
						after.searchMode, after.searchTextInput.Focused(), command)
				}
			},
		},
		{
			name: "filter",
			key:  tea.KeyPressMsg{Code: 'f', Text: "f"},
			check: func(t *testing.T, before, after model, command tea.Cmd) {
				if command != nil || after.filterPanelOpen == before.filterPanelOpen {
					t.Errorf("filter open=%v before=%v command=%v",
						after.filterPanelOpen, before.filterPanelOpen, command)
				}
			},
		},
		{
			name: "bulk selection",
			key:  tea.KeyPressMsg{Code: ' ', Text: " "},
			check: func(t *testing.T, _, after model, command tea.Cmd) {
				if command != nil || after.selectedIndex != 0 {
					t.Errorf("plain space moved selection to %d or returned %v",
						after.selectedIndex, command)
				}
			},
		},
		{
			name: "quit",
			key:  tea.KeyPressMsg{Code: 'q', Text: "q"},
			check: func(t *testing.T, _, _ model, command tea.Cmd) {
				if command == nil {
					t.Error("quit did not return a command")
				}
			},
		},
	}

	for _, test := range actions {
		t.Run(test.name, func(t *testing.T) {
			updated, command := state.updateBinariesList(test.key)
			test.check(t, state, updated.(model), command)
		})
	}

	state.sortMode = "name"
	for _, want := range []string{"provider", "count", "updated", "name", "provider"} {
		updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: 'n', Text: "n"})
		state = updated.(model)
		if state.sortMode != want {
			t.Errorf("sort mode = %q, want %q", state.sortMode, want)
		}
	}

	state.binaries = metadataFixture()
	state.searchQuery = "does-not-match"
	updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: tea.KeyEnter})
	if command != nil || updated.(model).currentView != viewBinariesList {
		t.Errorf("empty display enter changed view or returned command: view=%v command=%v",
			updated.(model).currentView, command)
	}
}

func TestVersionsInteractionBranches(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	binary := &database.Binary{
		ID:           1,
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
		Version:           "v1.0.0",
		InstalledPath:     "/tmp/tool",
		Checksum:          "checksum",
		ChecksumAlgorithm: "SHA256",
	}
	if err := service.Installations.Create(installation); err != nil {
		t.Fatalf("create installation: %v", err)
	}
	if err := service.Versions.Set(binary.ID, installation.ID, ""); err != nil {
		t.Fatalf("set active version: %v", err)
	}

	base := initialModel(service, &config.Config{})
	base.currentView = viewVersions
	base.selectedBinary = binary
	base.installations = []*database.Installation{installation}

	t.Run("actions", func(t *testing.T) {
		for _, test := range []struct {
			name string
			key  tea.KeyPressMsg
		}{
			{"switch", tea.KeyPressMsg{Code: 's', Text: "s"}},
			{"install", tea.KeyPressMsg{Code: 'i', Text: "i"}},
			{"update", tea.KeyPressMsg{Code: 'u', Text: "u"}},
			{"check", tea.KeyPressMsg{Code: 'c', Text: "c"}},
			{"release notes", tea.KeyPressMsg{Code: 'l', Text: "l"}},
			{"repository", tea.KeyPressMsg{Code: 'g', Text: "g"}},
			{"available versions", tea.KeyPressMsg{Code: 'v', Text: "v"}},
		} {
			t.Run(test.name, func(t *testing.T) {
				updated, command := base.updateVersions(test.key)
				result := updated.(model)
				switch test.name {
				case "switch", "update", "check", "release notes", "repository", "available versions":
					if command == nil {
						t.Error("action did not return a command")
					}
				case "install":
					if command != nil || result.currentView != viewInstallBinary ||
						result.installReturnView != viewVersions {
						t.Errorf("install transition view=%v return=%v command=%v",
							result.currentView, result.installReturnView, command)
					}
				}
			})
		}
	})

	t.Run("delete active and inactive versions", func(t *testing.T) {
		updated, command := base.updateVersions(tea.KeyPressMsg{Code: 'd', Text: "d"})
		result := updated.(model)
		if command != nil || !strings.Contains(result.errorMessage, "Cannot delete active version") {
			t.Errorf("active delete command=%v error=%q", command, result.errorMessage)
		}

		inactive := &database.Installation{
			BinaryID:          binary.ID,
			Version:           "v0.9.0",
			InstalledPath:     "/tmp/tool-old",
			Checksum:          "old",
			ChecksumAlgorithm: "SHA256",
		}
		if err := service.Installations.Create(inactive); err != nil {
			t.Fatalf("create inactive installation: %v", err)
		}
		base.installations = []*database.Installation{inactive}
		updated, command = base.updateVersions(tea.KeyPressMsg{Code: tea.KeyDelete})
		if command == nil || updated.(model).errorMessage != "" {
			t.Errorf("inactive delete command=%v error=%q", command, updated.(model).errorMessage)
		}
	})

	t.Run("unsupported providers", func(t *testing.T) {
		nonGitHub := base
		nonGitHub.selectedBinary = &database.Binary{
			ID:       binary.ID,
			Provider: "local",
		}
		for _, key := range []tea.KeyPressMsg{
			{Code: 'l', Text: "l"},
			{Code: 'g', Text: "g"},
			{Code: 'v', Text: "v"},
		} {
			updated, command := nonGitHub.updateVersions(key)
			if command != nil || updated.(model).currentView != viewVersions {
				t.Errorf("unsupported provider key %q changed state", key.String())
			}
		}
	})
}

func TestFormInstallImportAndPlaceholderInteractions(t *testing.T) {
	t.Run("paste routes to each text input", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.searchMode = true
		state.searchTextInput.Focus()
		updated, _ := state.Update(tea.PasteMsg{Content: "search"})
		if updated.(model).searchTextInput.Value() != "search" {
			t.Error("paste did not reach search input")
		}

		state.currentView = viewAddBinaryURL
		state.urlTextInput.Focus()
		updated, _ = state.Update(tea.PasteMsg{Content: "https://example.com"})
		if updated.(model).urlTextInput.Value() != "https://example.com" {
			t.Error("paste did not reach URL input")
		}

		state.currentView = viewAddBinaryForm
		state.parsedBinary = &parsedBinaryConfig{}
		state.formInputs = createFormInputs(state.parsedBinary)
		state.focusedField = 1
		state.formInputs[1].Focus()
		updated, _ = state.Update(tea.PasteMsg{Content: "renamed"})
		if updated.(model).formInputs[1].Value() != "renamed" {
			t.Error("paste did not reach focused form input")
		}

		state.currentView = viewImportBinary
		for index, input := range []struct {
			index int
			value func(model) string
		}{
			{0, func(m model) string { return m.importPathInput.Value() }},
			{1, func(m model) string { return m.importNameInput.Value() }},
			{2, func(m model) string { return m.importURLInput.Value() }},
			{3, func(m model) string { return m.importVersionInput.Value() }},
		} {
			state.importFocusIdx = index
			state.importPathInput.Focus()
			if index == 1 {
				state.importPathInput.Blur()
				state.importNameInput.Focus()
			} else if index == 2 {
				state.importNameInput.Blur()
				state.importURLInput.Focus()
			} else if index == 3 {
				state.importURLInput.Blur()
				state.importVersionInput.Focus()
			}
			updated, _ = state.Update(tea.PasteMsg{Content: "value"})
			state = updated.(model)
			if got := input.value(state); got != "value" {
				t.Errorf("import paste field %d = %q", index, got)
			}
		}
	})

	t.Run("form cancellation and save", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.currentView = viewAddBinaryForm
		state.parsedBinary = &parsedBinaryConfig{
			userID:   "tool",
			name:     "Tool",
			provider: "github",
			path:     "owner/repo",
			format:   ".zip",
		}
		state.formInputs = createFormInputs(state.parsedBinary)

		updated, command := state.updateAddBinaryForm(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
		if command == nil || updated.(model).parsedBinary == nil {
			t.Errorf("save command=%v parsed=%v", command, updated.(model).parsedBinary)
		}

		updated, command = state.updateAddBinaryForm(tea.KeyPressMsg{Code: tea.KeyEsc})
		result := updated.(model)
		if command != nil || result.currentView != viewBinariesList ||
			result.parsedBinary != nil || len(result.formInputs) != 0 {
			t.Errorf("form cancel state view=%v parsed=%v fields=%d command=%v",
				result.currentView, result.parsedBinary, len(result.formInputs), command)
		}
	})

	t.Run("install cancellation and default version", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.currentView = viewInstallBinary
		state.installBinaryID = "tool"
		state.installReturnView = viewVersions

		updated, command := state.updateInstallBinary(tea.KeyPressMsg{Code: tea.KeyEnter})
		if command == nil || !updated.(model).installingInProgress {
			t.Errorf("default install command=%v progress=%v", command, updated.(model).installingInProgress)
		}

		state.installReturnView = viewState(0)
		updated, command = state.updateInstallBinary(tea.KeyPressMsg{Code: tea.KeyEsc})
		result := updated.(model)
		if command != nil || result.currentView != viewBinariesList || result.installBinaryID != "" {
			t.Errorf("install cancel view=%v binary=%q command=%v",
				result.currentView, result.installBinaryID, command)
		}
	})

	t.Run("import navigation validation and cancel", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.currentView = viewImportBinary

		for index := 1; index <= 4; index++ {
			updated, _ := state.updateImportBinary(tea.KeyPressMsg{Code: tea.KeyTab})
			state = updated.(model)
			if state.importFocusIdx != index%4 {
				t.Errorf("forward focus = %d, want %d", state.importFocusIdx, index%4)
			}
		}
		for index := 3; index >= 0; index-- {
			updated, _ := state.updateImportBinary(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
			state = updated.(model)
			if state.importFocusIdx != index {
				t.Errorf("backward focus = %d, want %d", state.importFocusIdx, index)
			}
		}

		state.importPathInput.SetValue("/tmp/tool")
		state.importNameInput.SetValue("tool")
		updated, command := state.updateImportBinary(tea.KeyPressMsg{Code: tea.KeyEnter})
		if command == nil || updated.(model).errorMessage != "" {
			t.Errorf("valid import command=%v error=%q", command, updated.(model).errorMessage)
		}

		state.errorMessage = "error"
		state.successMessage = "success"
		updated, _ = state.updateImportBinary(tea.KeyPressMsg{Code: tea.KeyEsc})
		result := updated.(model)
		if result.currentView != viewBinariesList || result.errorMessage != "" ||
			result.successMessage != "" || result.importFocusIdx != 0 {
			t.Errorf("import cancel state = view %v error %q success %q focus %d",
				result.currentView, result.errorMessage, result.successMessage, result.importFocusIdx)
		}
	})

	t.Run("placeholder and tab actions", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.currentView = viewConfiguration

		updated, command := state.updatePlaceholderView(tea.KeyPressMsg{Code: 's', Text: "s"})
		result := updated.(model)
		if command == nil || !result.loading || result.errorMessage != "" || result.successMessage != "" {
			t.Errorf("sync action loading=%v error=%q success=%q command=%v",
				result.loading, result.errorMessage, result.successMessage, command)
		}

		updated, command = result.updatePlaceholderView(tea.KeyPressMsg{Code: '3', Text: "3"})
		if command != nil || updated.(model).currentView != viewHelp {
			t.Errorf("placeholder tab view=%v command=%v", updated.(model).currentView, command)
		}
		updated, command = updated.(model).updatePlaceholderView(
			tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift},
		)
		if command != nil || updated.(model).currentView != viewConfiguration {
			t.Errorf("placeholder cycle view=%v command=%v", updated.(model).currentView, command)
		}
		updated, command = updated.(model).updatePlaceholderView(
			tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl},
		)
		if command == nil {
			t.Error("placeholder quit did not return a command")
		}
	})
}

func TestGitHubInteractionBranches(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.currentView = viewAvailableVersions
	state.selectedBinary = &database.Binary{
		UserID:       "tool",
		Provider:     "github",
		ProviderPath: "owner/repo",
	}
	state.githubAvailableVers = []githubReleaseInfo{
		{TagName: "v1.0.0"},
		{TagName: ""},
	}

	updated, command := state.updateGitHubView(tea.KeyPressMsg{Code: tea.KeyUp})
	if command != nil || updated.(model).selectedAvailableVersionIdx != 0 {
		t.Errorf("up at first item index=%d command=%v",
			updated.(model).selectedAvailableVersionIdx, command)
	}
	updated, _ = state.updateGitHubView(tea.KeyPressMsg{Code: tea.KeyDown})
	state = updated.(model)
	updated, command = state.updateGitHubView(tea.KeyPressMsg{Code: tea.KeyEnter})
	state = updated.(model)
	if command == nil || state.currentView != viewReleaseNotes ||
		!state.githubLoading || state.githubReleaseInfo != nil {
		t.Errorf("release notes transition view=%v loading=%v command=%v release=%v",
			state.currentView, state.githubLoading, command, state.githubReleaseInfo)
	}

	updated, command = state.updateGitHubView(tea.KeyPressMsg{Code: tea.KeyEsc})
	state = updated.(model)
	if command != nil || state.currentView != viewAvailableVersions || state.githubReleaseInfo != nil {
		t.Errorf("release notes back transition view=%v command=%v", state.currentView, command)
	}

	updated, command = state.updateGitHubView(tea.KeyPressMsg{Code: 'i', Text: "i"})
	state = updated.(model)
	if command != nil || state.currentView != viewInstallBinary ||
		state.installVersionInput.Value() != "latest" {
		t.Errorf("GitHub latest install view=%v version=%q command=%v",
			state.currentView, state.installVersionInput.Value(), command)
	}

	state.currentView = viewRepositoryInfo
	updated, command = state.updateGitHubView(tea.KeyPressMsg{Code: 's', Text: "s"})
	state = updated.(model)
	if command == nil || state.errorMessage != "" || state.successMessage != "" {
		t.Errorf("star repository command=%v error=%q success=%q",
			command, state.errorMessage, state.successMessage)
	}

	state.githubReleaseInfo = &githubReleaseInfo{TagName: "v1"}
	state.githubAvailableVers = []githubReleaseInfo{{TagName: "v1"}}
	state.githubRepoInfo = &githubRepositoryInfo{FullName: "owner/repo"}
	updated, command = state.updateGitHubView(tea.KeyPressMsg{Code: tea.KeyEsc})
	state = updated.(model)
	if command != nil || state.currentView != viewVersions ||
		state.githubReleaseInfo != nil || state.githubAvailableVers != nil ||
		state.githubRepoInfo != nil || state.selectedAvailableVersionIdx != 0 {
		t.Errorf("GitHub reset state=%+v command=%v", state, command)
	}

	updated, command = state.updateGitHubView(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if command == nil {
		t.Error("GitHub quit did not return a command")
	}
	_ = updated
}

func TestUpdateGitHubFailureMessages(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.githubLoading = true
	state.successMessage = "previous success"
	state.githubRepoInfo = &githubRepositoryInfo{FullName: "old/repo"}
	state.githubAvailableVers = []githubReleaseInfo{{TagName: "old"}}
	state.githubReleaseInfo = &githubReleaseInfo{TagName: "old"}

	for _, test := range []struct {
		name        string
		msg         tea.Msg
		wantLoading bool
		wantSuccess string
	}{
		{"repository", githubRepoInfoMsg{err: errors.New("repo failed")}, false, "previous success"},
		{"versions", githubAvailableVersionsMsg{err: errors.New("versions failed")}, false, "previous success"},
		{"notes", githubReleaseNotesMsg{err: errors.New("notes failed")}, false, "previous success"},
		{"star", githubRepoStarredMsg{err: errors.New("star failed")}, true, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			updated, command := state.Update(test.msg)
			result := updated.(model)
			if command != nil || result.githubLoading != test.wantLoading ||
				result.githubError == "" || result.successMessage != test.wantSuccess {
				t.Errorf("failure state loading=%v error=%q success=%q command=%v",
					result.githubLoading, result.githubError, result.successMessage, command)
			}
		})
	}

	updated, _ := state.Update(githubTokenResolvedMsg{err: errors.New("no token")})
	result := updated.(model)
	if !result.githubTokenResolved || result.resolvedGithubToken != "" {
		t.Errorf("failed token state resolved=%v token=%q",
			result.githubTokenResolved, result.resolvedGithubToken)
	}
}

func TestAdditionalAsyncStateTransitions(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	state := initialModel(service, &config.Config{})
	state.currentView = viewVersions
	state.selectedBinary = &database.Binary{ID: 1, UserID: "tool"}
	state.installReturnView = viewState(0)
	state.installingInProgress = true
	state.successMessage = "old"

	updated, command := state.Update(binaryInstalledMsg{
		binary:       state.selectedBinary,
		installation: &database.Installation{Version: "v2"},
	})
	result := updated.(model)
	if command == nil || result.currentView != viewBinariesList ||
		result.installingInProgress || !result.loading {
		t.Errorf("default install return view=%v progress=%v loading=%v command=%v",
			result.currentView, result.installingInProgress, result.loading, command)
	}

	updated, _ = state.Update(updateCheckMsg{err: errors.New("check failed")})
	result = updated.(model)
	if result.loading || result.errorMessage != "check failed" || result.successMessage != "" {
		t.Errorf("update check failure loading=%v error=%q success=%q",
			result.loading, result.errorMessage, result.successMessage)
	}

	updated, _ = state.Update(configSyncedMsg{err: errors.New("sync failed")})
	result = updated.(model)
	if result.loading || result.errorMessage != "sync failed" || result.successMessage != "" {
		t.Errorf("config sync failure loading=%v error=%q success=%q",
			result.loading, result.errorMessage, result.successMessage)
	}
}
