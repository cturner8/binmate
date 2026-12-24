package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestUpdateRoutesEveryKeyView(t *testing.T) {
	views := []viewState{
		viewBinariesList,
		viewVersions,
		viewAddBinaryURL,
		viewAddBinaryForm,
		viewInstallBinary,
		viewImportBinary,
		viewConfiguration,
		viewHelp,
		viewReleaseNotes,
		viewAvailableVersions,
		viewRepositoryInfo,
	}
	for _, view := range views {
		t.Run(view.String(), func(t *testing.T) {
			state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
			state.currentView = view
			_, command := state.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
			if command == nil {
				t.Error("quit key was not routed by Update")
			}
		})
	}
}

func TestBinariesListTransitionsAndBulkState(t *testing.T) {
	base := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	base.binaries = metadataFixture()[:2]

	for _, test := range []struct {
		name  string
		key   tea.KeyPressMsg
		check func(*testing.T, model, tea.Cmd)
	}{
		{
			name: "navigate down",
			key:  tea.KeyPressMsg{Code: tea.KeyDown},
			check: func(t *testing.T, state model, command tea.Cmd) {
				if state.selectedIndex != 1 || command != nil {
					t.Errorf("selected=%d command=%v", state.selectedIndex, command)
				}
			},
		},
		{
			name: "navigate up",
			key:  tea.KeyPressMsg{Code: tea.KeyUp},
			check: func(t *testing.T, state model, command tea.Cmd) {
				state.selectedIndex = 1
				updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: tea.KeyUp})
				result := updated.(model)
				if result.selectedIndex != 0 || command != nil {
					t.Errorf("selected=%d command=%v", result.selectedIndex, command)
				}
			},
		},
		{
			name: "open selected versions",
			key:  tea.KeyPressMsg{Code: tea.KeyEnter},
			check: func(t *testing.T, state model, command tea.Cmd) {
				if state.currentView != viewVersions || state.selectedBinary == nil || command == nil || !state.loading {
					t.Errorf("view=%v selected=%v loading=%v command=%v", state.currentView, state.selectedBinary, state.loading, command)
				}
			},
		},
		{
			name: "open add",
			key:  tea.KeyPressMsg{Code: 'a', Text: "a"},
			check: func(t *testing.T, state model, command tea.Cmd) {
				if state.currentView != viewAddBinaryURL || !state.urlTextInput.Focused() || command != nil {
					t.Errorf("view=%v focused=%v command=%v", state.currentView, state.urlTextInput.Focused(), command)
				}
			},
		},
		{
			name: "open install",
			key:  tea.KeyPressMsg{Code: 'i', Text: "i"},
			check: func(t *testing.T, state model, command tea.Cmd) {
				if state.currentView != viewInstallBinary || state.installBinaryID == "" || command != nil {
					t.Errorf("view=%v binary=%q command=%v", state.currentView, state.installBinaryID, command)
				}
			},
		},
		{
			name: "open import",
			key:  tea.KeyPressMsg{Code: 'm', Text: "m"},
			check: func(t *testing.T, state model, command tea.Cmd) {
				if state.currentView != viewImportBinary || !state.importPathInput.Focused() || command != nil {
					t.Errorf("view=%v focused=%v command=%v", state.currentView, state.importPathInput.Focused(), command)
				}
			},
		},
		{
			name: "open search",
			key:  tea.KeyPressMsg{Code: '/', Text: "/"},
			check: func(t *testing.T, state model, command tea.Cmd) {
				if !state.searchMode || !state.searchTextInput.Focused() || command != nil {
					t.Errorf("search=%v focused=%v command=%v", state.searchMode, state.searchTextInput.Focused(), command)
				}
			},
		},
		{
			name: "toggle filter",
			key:  tea.KeyPressMsg{Code: 'f', Text: "f"},
			check: func(t *testing.T, state model, command tea.Cmd) {
				if !state.filterPanelOpen || command != nil {
					t.Errorf("filter=%v command=%v", state.filterPanelOpen, command)
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := base
			updated, command := state.updateBinariesList(test.key)
			test.check(t, updated.(model), command)
		})
	}

	t.Run("bulk selection and update", func(t *testing.T) {
		state := base
		updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: 'b', Text: "b"})
		state = updated.(model)
		updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: ' ', Text: " "})
		state = updated.(model)
		if !state.selectedBinaries[0] {
			t.Fatal("space did not select the current binary")
		}
		updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: 'u', Text: "u"})
		state = updated.(model)
		if command == nil || !state.loading || !state.bulkOperationInProgress {
			t.Errorf("bulk update loading=%v inProgress=%v command=%v", state.loading, state.bulkOperationInProgress, command)
		}
	})

	t.Run("bulk remove confirmation", func(t *testing.T) {
		state := base
		state.bulkSelectMode = true
		state.selectedBinaries = map[int]bool{0: true}
		updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: 'r', Text: "r"})
		state = updated.(model)
		if !state.confirmingRemove || state.bulkRemoveCount != 1 || state.removeBinaryID != "" {
			t.Errorf("bulk remove state = confirm %v count %d id %q", state.confirmingRemove, state.bulkRemoveCount, state.removeBinaryID)
		}
	})
}

func TestBinariesListFiltersSearchAndSorting(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.binaries = metadataFixture()[:2]
	state.filterPanelOpen = true
	state.bulkSelectMode = true
	state.selectedBinaries = map[int]bool{0: true}

	updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: 'c', Text: "c"})
	result := updated.(model)
	if len(result.activeFilters) != 0 || len(result.selectedBinaries) != 0 ||
		!strings.Contains(result.successMessage, "filters cleared") {
		t.Errorf("clear filters state = filters %v selections %v message %q",
			result.activeFilters, result.selectedBinaries, result.successMessage)
	}

	state.filterPanelOpen = false
	state.searchMode = true
	state.searchTextInput.SetValue("second")
	state.selectedBinaries = map[int]bool{0: true}
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: tea.KeyEnter})
	result = updated.(model)
	if result.searchMode || result.searchQuery != "second" || result.selectedIndex != 0 ||
		len(result.selectedBinaries) != 0 {
		t.Errorf("applied search state = mode %v query %q selected %d selections %v",
			result.searchMode, result.searchQuery, result.selectedIndex, result.selectedBinaries)
	}

	state.searchMode = true
	state.searchTextInput.SetValue("ignored")
	state.searchQuery = "previous"
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: tea.KeyEsc})
	result = updated.(model)
	if result.searchMode || result.searchQuery != "" || len(result.filteredBinaries) != 0 {
		t.Errorf("cancelled search state = mode %v query %q filtered %d",
			result.searchMode, result.searchQuery, len(result.filteredBinaries))
	}

	state.searchMode = false
	for _, test := range []struct {
		initial string
		want    string
	}{
		{"name", "provider"},
		{"provider", "count"},
		{"count", "updated"},
		{"updated", "name"},
		{"unknown", "name"},
	} {
		state.sortMode = test.initial
		state.bulkSelectMode = true
		state.selectedBinaries = map[int]bool{0: true}
		updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: 'n', Text: "n"})
		result = updated.(model)
		if result.sortMode != test.want || len(result.selectedBinaries) != 0 {
			t.Errorf("sort %q = %q selections %v, want %q", test.initial, result.sortMode, result.selectedBinaries, test.want)
		}
	}

	state.sortAscending = true
	state.selectedBinaries = map[int]bool{0: true}
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: 'o', Text: "o"})
	result = updated.(model)
	if result.sortAscending || !strings.Contains(result.successMessage, "descending") ||
		len(result.selectedBinaries) != 0 {
		t.Errorf("sort order state = asc %v selections %v message %q",
			result.sortAscending, result.selectedBinaries, result.successMessage)
	}
}

func TestRenderBranchesAndViewNames(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	if program := InitProgram(state.dbService, state.config); program == nil {
		t.Error("InitProgram returned nil")
	}
	unknown := viewState(99)
	if got := getNextTab(unknown); got != availableTabs[0].view {
		t.Errorf("next tab for unknown view = %v", got)
	}
	if got := getPreviousTab(unknown); got != availableTabs[len(availableTabs)-1].view {
		t.Errorf("previous tab for unknown view = %v", got)
	}
	for _, test := range []struct {
		view viewState
		want string
	}{
		{viewBinariesList, "Binaries List"},
		{viewVersions, "Versions"},
		{viewAddBinaryURL, "Add Binary - URL"},
		{viewAddBinaryForm, "Add Binary - Configuration"},
		{viewInstallBinary, "Install Binary"},
		{viewImportBinary, "Import Binary"},
		{viewConfiguration, "Configuration"},
		{viewHelp, "Help"},
		{viewReleaseNotes, "Release Notes"},
		{viewAvailableVersions, "Available Versions"},
		{viewRepositoryInfo, "Repository Info"},
		{viewState(99), "Unknown"},
	} {
		if got := test.view.String(); got != test.want {
			t.Errorf("%d.String() = %q, want %q", test.view, got, test.want)
		}
	}

	state.errorMessage = "failed"
	state.successMessage = "saved"
	if output := state.renderDownloads(); !strings.Contains(output, "failed") || !strings.Contains(output, "saved") {
		t.Errorf("downloads messages missing: %q", output)
	}
	state.loading = true
	if output := state.renderDownloads(); !strings.Contains(output, "Loading downloads") {
		t.Errorf("downloads loading missing: %q", output)
	}

	state.loading = false
	state.currentView = viewConfiguration
	state.config = nil
	state.errorMessage = "config failed"
	state.successMessage = "config saved"
	if output := state.renderConfiguration(); !strings.Contains(output, "config failed") ||
		!strings.Contains(output, "config saved") || !strings.Contains(output, "No configuration loaded") {
		t.Errorf("configuration messages missing: %q", output)
	}
	state.loading = true
	if output := state.renderConfiguration(); !strings.Contains(output, "Syncing configuration") {
		t.Errorf("configuration loading missing: %q", output)
	}
}

func TestSaveBinaryValidationAndOptionalFields(t *testing.T) {
	newState := func(t *testing.T) model {
		t.Helper()
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.parsedBinary = &parsedBinaryConfig{
			userID:        "tool",
			name:          "tool",
			provider:      "github",
			path:          "owner/repo",
			format:        ".tar.gz",
			installPath:   "/tmp/bin",
			assetRegex:    "tool.*",
			releaseRegex:  "^v",
			authenticated: true,
		}
		state.formInputs = createFormInputs(state.parsedBinary)
		return state
	}

	t.Run("no parsed data", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		message := saveBinary(state)().(binarySavedMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "no binary data") {
			t.Errorf("saveBinary error = %v", message.err)
		}
	})

	for _, test := range []struct {
		name  string
		field int
		error string
	}{
		{"user ID", 0, "user ID"},
		{"name", 1, "name"},
		{"provider", 2, "provider"},
		{"path", 3, "path"},
		{"format", 4, "format"},
	} {
		t.Run("required "+test.name, func(t *testing.T) {
			state := newState(t)
			state.formInputs[test.field].SetValue("")
			message := saveBinary(state)().(binarySavedMsg)
			if message.err == nil || !strings.Contains(message.err.Error(), test.error) {
				t.Errorf("saveBinary error = %v", message.err)
			}
		})
	}

	t.Run("database error", func(t *testing.T) {
		state := newState(t)
		if err := state.dbService.Close(); err != nil {
			t.Fatal(err)
		}
		message := saveBinary(state)().(binarySavedMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "checking for existing binary") {
			t.Errorf("saveBinary error = %v", message.err)
		}
	})

	t.Run("duplicate", func(t *testing.T) {
		state := newState(t)
		testutil.NewBinary(t, state.dbService, func(binary *database.Binary) {
			binary.UserID = "tool"
		})
		message := saveBinary(state)().(binarySavedMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "already exists") {
			t.Errorf("saveBinary error = %v", message.err)
		}
	})

	t.Run("success", func(t *testing.T) {
		state := newState(t)
		state.formInputs[8].SetValue("yes")
		message := saveBinary(state)().(binarySavedMsg)
		if message.err != nil {
			t.Fatal(message.err)
		}
		binary := message.binary
		if !binary.Authenticated || binary.InstallPath == nil || binary.AssetRegex == nil ||
			binary.ReleaseRegex == nil {
			t.Errorf("optional fields = %+v", binary)
		}
	})
}

func TestAsyncCommandErrorMessages(t *testing.T) {
	service := testutil.NewRepositoryService(t)

	t.Run("delete version", func(t *testing.T) {
		message := deleteVersion(service, &database.Installation{ID: 999})().(versionDeletedMsg)
		if message.err == nil {
			t.Error("deleteVersion should report a missing installation")
		}
	})

	t.Run("install binary", func(t *testing.T) {
		message := installBinary(service, "missing", "v1")().(binaryInstalledMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "failed to install binary") {
			t.Errorf("install message = %+v", message)
		}
	})

	t.Run("import binary", func(t *testing.T) {
		message := importBinaryWithOptions(service, "/missing/tool", "tool", "", "")().(binaryImportedMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "failed to import binary") {
			t.Errorf("import message = %+v", message)
		}
	})

	t.Run("sync config", func(t *testing.T) {
		closed := testutil.NewRepositoryService(t)
		if err := closed.Close(); err != nil {
			t.Fatal(err)
		}
		message := syncConfig(closed, &config.Config{})().(configSyncedMsg)
		if message.err == nil || !strings.Contains(message.err.Error(), "failed to sync config") {
			t.Errorf("sync message = %+v", message)
		}
	})
}

func TestInstallAndImportInteractionGuards(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	state := initialModel(service, &config.Config{})

	state.currentView = viewInstallBinary
	state.installingInProgress = true
	updated, command := state.updateInstallBinary(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if command != nil || !updated.(model).installingInProgress {
		t.Errorf("install guard state=%+v command=%v", updated, command)
	}
	_, command = state.updateInstallBinary(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if command == nil {
		t.Error("install guard should allow quit")
	}

	state = initialModel(service, &config.Config{})
	state.currentView = viewImportBinary
	updated, command = state.updateImportBinary(tea.KeyPressMsg{Code: tea.KeyEnter})
	if command != nil || updated.(model).errorMessage != "Binary path is required" {
		t.Errorf("empty import path state=%+v command=%v", updated, command)
	}
	state.importPathInput.SetValue("/tmp/tool")
	updated, command = state.updateImportBinary(tea.KeyPressMsg{Code: tea.KeyEnter})
	if command != nil || !strings.Contains(updated.(model).errorMessage, "name or GitHub URL") {
		t.Errorf("empty import identity state=%+v command=%v", updated, command)
	}
}

func TestGitHubViewSurfacesAuthenticationFailures(t *testing.T) {
	testutil.ClearGitHubAuth(t)
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.selectedBinary = &database.Binary{
		UserID:        "private",
		Name:          "private",
		Provider:      "github",
		ProviderPath:  "owner/private",
		Authenticated: true,
	}

	for _, test := range []struct {
		name string
		view viewState
		key  tea.KeyPressMsg
	}{
		{"notes", viewReleaseNotes, tea.KeyPressMsg{Code: 'l', Text: "l"}},
		{"repository", viewRepositoryInfo, tea.KeyPressMsg{Code: 'g', Text: "g"}},
		{"versions", viewAvailableVersions, tea.KeyPressMsg{Code: 'v', Text: "v"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			versionState := state
			versionState.currentView = viewVersions
			updated, command := versionState.updateVersions(test.key)
			result := updated.(model)
			if command != nil || result.githubError == "" {
				t.Errorf("authentication failure command=%v error=%q", command, result.githubError)
			}
		})
	}

	state.currentView = viewRepositoryInfo
	updated, command := state.updateGitHubView(tea.KeyPressMsg{Code: 's', Text: "s"})
	if command != nil || updated.(model).githubError == "" {
		t.Errorf("star authentication command=%v error=%q", command, updated.(model).githubError)
	}
}

func TestUpdateAllBinariesAndMessageReloadBranches(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	state := initialModel(service, &config.Config{})
	state.binaries = metadataFixture()[:1]
	updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: 'U'})
	result := updated.(model)
	if command == nil || !result.loading || !result.bulkOperationInProgress {
		t.Errorf("update all state loading=%v inProgress=%v command=%v",
			result.loading, result.bulkOperationInProgress, command)
	}

	state.currentView = viewVersions
	state.selectedBinary = &database.Binary{ID: 1, UserID: "tool"}
	updated, command = state.Update(binaryUpdatedMsg{binaryID: "tool", oldVersion: "v1", newVersion: "v2"})
	result = updated.(model)
	if command == nil || !result.loading || result.currentView != viewVersions {
		t.Errorf("version update reload state=%+v command=%v", result, command)
	}

	state.installReturnView = viewState(0)
	updated, command = state.Update(binaryInstalledMsg{
		binary:       state.selectedBinary,
		installation: &database.Installation{Version: "v1"},
	})
	result = updated.(model)
	if command == nil || result.currentView != viewBinariesList {
		t.Errorf("default install return view=%v command=%v", result.currentView, command)
	}
}

func TestRemainingUpdateAndRenderBranches(t *testing.T) {
	t.Run("global and paste fallbacks", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.currentView = viewState(99)
		updated, command := state.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
		if command != nil || updated.(model).currentView != viewState(99) {
			t.Errorf("unknown key state=%+v command=%v", updated, command)
		}
		_, command = state.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
		if command == nil {
			t.Error("unknown view did not use the global quit handler")
		}

		state.currentView = viewBinariesList
		updated, _ = state.updatePaste(tea.PasteMsg{Content: "ignored"})
		if updated.(model).searchTextInput.Value() != "" {
			t.Error("paste changed a non-searching binaries list")
		}
		state.currentView = viewInstallBinary
		state.installingInProgress = true
		updated, _ = state.updatePaste(tea.PasteMsg{Content: "ignored"})
		if updated.(model).installVersionInput.Value() != "" {
			t.Error("paste changed an in-progress install")
		}
	})

	t.Run("single remove variants", func(t *testing.T) {
		for _, key := range []string{"y", "Y", "n"} {
			state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
			state.confirmingRemove = true
			state.removeBinaryID = "missing"
			updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: rune(key[0]), Text: key})
			result := updated.(model)
			if result.confirmingRemove || result.removeBinaryID != "" {
				t.Errorf("%s remove state was not reset", key)
			}
			if key == "n" && command != nil {
				t.Error("cancel remove returned a command")
			}
			if key != "n" && command == nil {
				t.Errorf("%s remove did not return a command", key)
			}
		}
	})

	t.Run("URL and form text branches", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.currentView = viewAddBinaryURL
		updated, command := state.updateAddBinaryURL(tea.KeyPressMsg{Code: tea.KeyEnter})
		if command != nil || updated.(model).errorMessage != "Please enter a URL" {
			t.Errorf("empty URL state=%+v command=%v", updated, command)
		}
		state.urlTextInput.SetValue("not-a-url")
		updated, _ = state.updateAddBinaryURL(tea.KeyPressMsg{Code: tea.KeyEnter})
		if !strings.Contains(updated.(model).errorMessage, "Invalid URL") {
			t.Errorf("invalid URL state=%+v", updated)
		}
		_, quit := state.updateAddBinaryURL(tea.KeyPressMsg{Code: 'q', Text: "q"})
		if quit == nil {
			t.Error("URL view quit did not return a command")
		}
		parsed := &parsedBinaryConfig{userID: "tool", name: "tool"}
		state.currentView = viewAddBinaryForm
		state.parsedBinary = parsed
		state.formInputs = createFormInputs(parsed)
		state.formInputs[0].Focus()
		updated, _ = state.updateAddBinaryForm(tea.KeyPressMsg{Code: 'x', Text: "x"})
		if updated.(model).formInputs[0].Value() != "toolx" {
			t.Errorf("form input value = %q", updated.(model).formInputs[0].Value())
		}
		_, quit = state.updateAddBinaryForm(tea.KeyPressMsg{Code: 'q', Text: "q"})
		if quit == nil {
			t.Error("form view quit did not return a command")
		}
	})

	t.Run("async command failures", func(t *testing.T) {
		service := testutil.NewRepositoryService(t)
		message := switchVersion(service, &database.Binary{UserID: "missing"}, &database.Installation{Version: "v1"})().(versionSwitchedMsg)
		if message.err == nil {
			t.Error("switchVersion should report a missing binary")
		}
		messageRemoved := removeBinary(service, "missing", false)().(binaryRemovedMsg)
		if messageRemoved.err == nil {
			t.Error("removeBinary should report a missing binary")
		}

		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.parsedBinary = &parsedBinaryConfig{userID: "tool", name: "tool", provider: "github", path: "owner/repo", format: ".zip"}
		state.formInputs = createFormInputs(state.parsedBinary)
		if _, err := state.dbService.DB.Exec(`
CREATE TRIGGER prevent_tui_binary_create
BEFORE INSERT ON binaries
BEGIN
	SELECT RAISE(FAIL, 'tui create blocked');
END
`); err != nil {
			t.Fatal(err)
		}
		saved := saveBinary(state)().(binarySavedMsg)
		if saved.err == nil || !strings.Contains(saved.err.Error(), "tui create blocked") {
			t.Errorf("saveBinary error = %v", saved.err)
		}
	})

	t.Run("install and import text input", func(t *testing.T) {
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.currentView = viewInstallBinary
		state.installVersionInput.Focus()
		updated, _ := state.updateInstallBinary(tea.KeyPressMsg{Code: 'v', Text: "v"})
		if updated.(model).installVersionInput.Value() != "v" {
			t.Errorf("install input = %q", updated.(model).installVersionInput.Value())
		}
		state.currentView = viewImportBinary
		for index := 0; index < 4; index++ {
			state.importFocusIdx = index
			updated, _ = state.updateImportBinary(tea.KeyPressMsg{Code: 'x', Text: "x"})
			state = updated.(model)
		}
	})

	t.Run("available versions client failure", func(t *testing.T) {
		testutil.ClearGitHubAuth(t)
		state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
		state.currentView = viewAvailableVersions
		state.selectedBinary = &database.Binary{
			UserID:        "private",
			Provider:      "github",
			ProviderPath:  "owner/private",
			Authenticated: true,
		}
		state.githubAvailableVers = []githubReleaseInfo{{TagName: "v1"}}
		updated, command := state.updateGitHubView(tea.KeyPressMsg{Code: tea.KeyEnter})
		if command != nil || updated.(model).githubError == "" {
			t.Errorf("GitHub release transition command=%v error=%q", command, updated.(model).githubError)
		}
	})
}

func TestRemainingRenderingBranches(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.currentView = viewAddBinaryForm
	if output := state.renderAddBinaryForm(); !strings.Contains(output, "No binary data") {
		t.Errorf("missing form data output = %q", output)
	}

	state.currentView = viewBinariesList
	state.loading = false
	state.searchMode = true
	state.searchQuery = "tool"
	state.filterPanelOpen = true
	state.activeFilters = map[string]string{"provider": "github"}
	state.binaries = metadataFixture()[:1]
	output := stripANSI(state.renderBinariesList())
	if !strings.Contains(output, "Search Binaries") || !strings.Contains(output, "Active filters") {
		t.Errorf("search/filter output = %q", output)
	}
	state.searchMode = false
	state.filterPanelOpen = false
	state.sortAscending = false
	state.bulkSelectMode = true
	state.selectedBinaries = map[int]bool{0: true}
	state.binaries = metadataFixture()[:1]
	output = stripANSI(state.renderBinariesList())
	if !strings.Contains(output, "Bulk Mode") || !strings.Contains(output, "Sort: name ↓") {
		t.Errorf("indicator output = %q", output)
	}

	state.githubReleaseInfo = &githubReleaseInfo{
		TagName:    "v1",
		Name:       "First",
		Prerelease: true,
		HTMLURL:    "https://example.test/release",
	}
	state.currentView = viewReleaseNotes
	if output := stripANSI(state.renderReleaseNotes()); !strings.Contains(output, "Pre-release") {
		t.Errorf("release notes output = %q", output)
	}

	state.currentView = viewVersions
	state.selectedBinary = &database.Binary{ID: 1, Name: "tool", Provider: "github", ProviderPath: "owner/repo", Format: ".zip"}
	state.installations = []*database.Installation{{
		ID:          1,
		BinaryID:    1,
		Version:     "v1",
		InstalledAt: 1,
	}}
	state.errorMessage = "version failed"
	state.successMessage = "version saved"
	state.loading = false
	state.width = 20
	output = stripANSI(state.renderVersions())
	if !strings.Contains(output, "version failed") || !strings.Contains(output, "version saved") {
		t.Errorf("versions messages output = %q", output)
	}
}

func TestLastTUIControlBranches(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})

	state.currentView = viewInstallBinary
	state.installVersionInput.Focus()
	updated, _ := state.updatePaste(tea.PasteMsg{Content: "v2"})
	if updated.(model).installVersionInput.Value() != "v2" {
		t.Errorf("install paste = %q", updated.(model).installVersionInput.Value())
	}

	state.currentView = viewBinariesList
	state.confirmingRemove = true
	state.bulkSelectMode = true
	state.selectedBinaries = map[int]bool{9: true}
	updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: 'Y', Text: "Y"})
	if command != nil || updated.(model).confirmingRemove {
		t.Errorf("invalid bulk remove command=%v state=%+v", command, updated)
	}

	state.confirmingRemove = true
	state.bulkSelectMode = false
	state.removeBinaryID = "tool"
	updated, command = state.updateBinariesList(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if command != nil || !updated.(model).confirmingRemove {
		t.Errorf("unknown confirmation command=%v state=%+v", command, updated)
	}

	state.confirmingRemove = false
	state.filterPanelOpen = true
	updated, command = state.updateBinariesList(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if command != nil || !updated.(model).filterPanelOpen {
		t.Errorf("unknown filter command=%v state=%+v", command, updated)
	}

	state.filterPanelOpen = false
	state.searchMode = true
	state.searchTextInput.Focus()
	updated, command = state.updateBinariesList(tea.KeyPressMsg{Code: 'x', Text: "x"})
	if updated.(model).searchTextInput.Value() != "x" {
		t.Errorf("search input = %q", updated.(model).searchTextInput.Value())
	}

	state.searchMode = false
	updated, command = state.updateBinariesList(tea.KeyPressMsg{Code: tea.KeyTab})
	if updated.(model).currentView != viewConfiguration || command != nil {
		t.Errorf("tab cycle view=%v command=%v", updated.(model).currentView, command)
	}

	state.currentView = viewBinariesList
	state.bulkSelectMode = true
	state.binaries = metadataFixture()[:1]
	state.selectedIndex = 0
	state.selectedBinaries = map[int]bool{0: true}
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: ' ', Text: " "})
	if updated.(model).selectedBinaries[0] {
		t.Error("space did not deselect the current binary")
	}

	state.bulkSelectMode = false
	state.searchQuery = "existing"
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '/', Text: "/"})
	if !updated.(model).searchMode || updated.(model).searchTextInput.Value() != "existing" {
		t.Errorf("search restoration value=%q mode=%v",
			updated.(model).searchTextInput.Value(), updated.(model).searchMode)
	}

	state.currentView = viewAddBinaryURL
	state.urlTextInput.SetValue("url")
	state.errorMessage = "old error"
	updated, command = state.updateAddBinaryURL(tea.KeyPressMsg{Code: tea.KeyEsc})
	result := updated.(model)
	if command != nil || result.currentView != viewBinariesList || result.urlTextInput.Value() != "" ||
		result.errorMessage != "" {
		t.Errorf("URL cancel state=%+v command=%v", result, command)
	}
}
