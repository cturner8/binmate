package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestBinariesListFilterPanelTransitions(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.filterPanelOpen = true
	state.bulkSelectMode = true
	state.selectedBinaries[0] = true

	updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: '1', Text: "1"})
	state = updated.(model)
	if state.activeFilters["provider"] != "github" {
		t.Errorf("provider filter = %q, want github", state.activeFilters["provider"])
	}
	if len(state.selectedBinaries) != 0 {
		t.Error("provider filter did not clear bulk selections")
	}

	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '2', Text: "2"})
	state = updated.(model)
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '2', Text: "2"})
	state = updated.(model)
	if state.activeFilters["format"] != ".zip" {
		t.Errorf("format filter = %q, want .zip", state.activeFilters["format"])
	}

	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '3', Text: "3"})
	state = updated.(model)
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: '3', Text: "3"})
	state = updated.(model)
	if state.activeFilters["status"] != "not-installed" {
		t.Errorf("status filter = %q, want not-installed", state.activeFilters["status"])
	}

	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: 'c', Text: "c"})
	state = updated.(model)
	if len(state.activeFilters) != 0 || state.successMessage != "All filters cleared" {
		t.Errorf("clear filters state = filters %+v message %q", state.activeFilters, state.successMessage)
	}
}

func TestBinariesListSearchTransition(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.binaries = metadataFixture()
	state.searchMode = true
	state.searchTextInput.SetValue("alpha")

	updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: tea.KeyEnter})
	state = updated.(model)
	if state.searchMode {
		t.Error("search mode remained active")
	}
	if state.searchQuery != "alpha" || len(state.filteredBinaries) != 2 {
		t.Errorf("search state = query %q results %d", state.searchQuery, len(state.filteredBinaries))
	}

	state.searchMode = true
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: tea.KeyEsc})
	state = updated.(model)
	if state.searchMode || state.searchQuery != "" || len(state.filteredBinaries) != 0 {
		t.Errorf("search cancel state = mode %v query %q results %d", state.searchMode, state.searchQuery, len(state.filteredBinaries))
	}
}

func TestBinariesListSortAndBulkTransitions(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.binaries = metadataFixture()
	state.bulkSelectMode = true
	state.selectedBinaries[0] = true

	updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: 'n', Text: "n"})
	state = updated.(model)
	if state.sortMode != "provider" {
		t.Errorf("sort mode = %q, want provider", state.sortMode)
	}
	if len(state.selectedBinaries) != 0 {
		t.Error("sort mode change retained bulk selections")
	}
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: 'o', Text: "o"})
	state = updated.(model)
	if state.sortAscending {
		t.Error("sort order remained ascending")
	}

	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: ' ', Text: " "})
	state = updated.(model)
	if !state.selectedBinaries[0] {
		t.Error("bulk selection did not toggle current index")
	}
	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: 'b', Text: "b"})
	state = updated.(model)
	if state.bulkSelectMode || len(state.selectedBinaries) != 0 {
		t.Errorf("bulk mode exit state = enabled %v selected %v", state.bulkSelectMode, state.selectedBinaries)
	}
}

func TestBulkUpdateCompletesByReloadingBinaries(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.binaries = metadataFixture()[:1]

	updated, command := state.updateBinariesList(tea.KeyPressMsg{Code: 'U', Text: "U"})
	state = updated.(model)
	if command == nil || !state.bulkOperationInProgress || !state.loading {
		t.Errorf("bulk start state = command %v in progress %v loading %v", command, state.bulkOperationInProgress, state.loading)
	}

	updated, reloadCommand := state.Update(successMsg{message: "Updated 1 binaries (0 failed)"})
	state = updated.(model)
	if reloadCommand == nil || state.bulkOperationInProgress || !state.loading {
		t.Errorf("bulk completion state = reload %v in progress %v loading %v", reloadCommand, state.bulkOperationInProgress, state.loading)
	}
}

func TestBinariesListActionTransitions(t *testing.T) {
	service := testutil.NewRepositoryService(t)
	state := initialModel(service, &config.Config{})
	state.binaries = []BinaryWithMetadata{
		{Binary: &database.Binary{ID: 1, UserID: "tool", Name: "Tool", Provider: "github"}},
	}

	updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: 'i', Text: "i"})
	installState := updated.(model)
	if installState.currentView != viewInstallBinary || installState.installBinaryID != "tool" {
		t.Errorf("install state = view %v binary %q", installState.currentView, installState.installBinaryID)
	}

	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: 'm', Text: "m"})
	importState := updated.(model)
	if importState.currentView != viewImportBinary {
		t.Errorf("import view = %v", importState.currentView)
	}

	updated, _ = state.updateBinariesList(tea.KeyPressMsg{Code: 'r', Text: "r"})
	removeState := updated.(model)
	if !removeState.confirmingRemove || removeState.removeBinaryID != "tool" {
		t.Errorf("remove state = confirming %v binary %q", removeState.confirmingRemove, removeState.removeBinaryID)
	}
}

func TestAddBinaryURLAndFormTransitions(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.currentView = viewAddBinaryURL

	updated, _ := state.updateAddBinaryURL(tea.KeyPressMsg{Code: tea.KeyEnter})
	result := updated.(model)
	if result.errorMessage != "Please enter a URL" {
		t.Errorf("empty URL error = %q", result.errorMessage)
	}

	result.urlTextInput.SetValue("not-a-url")
	updated, _ = result.updateAddBinaryURL(tea.KeyPressMsg{Code: tea.KeyEnter})
	result = updated.(model)
	if !strings.Contains(result.errorMessage, "Invalid URL") {
		t.Errorf("invalid URL error = %q", result.errorMessage)
	}

	result.urlTextInput.SetValue("https://github.com/owner/repo/releases/download/v1.2.3/tool_linux_amd64.zip")
	updated, _ = result.updateAddBinaryURL(tea.KeyPressMsg{Code: tea.KeyEnter})
	result = updated.(model)
	if result.currentView != viewAddBinaryForm || result.parsedBinary == nil || len(result.formInputs) != 9 {
		t.Errorf("valid URL state = view %v parsed %+v fields %d", result.currentView, result.parsedBinary, len(result.formInputs))
	}

	result.focusedField = 0
	updated, _ = result.updateAddBinaryForm(tea.KeyPressMsg{Code: tea.KeyTab})
	result = updated.(model)
	if result.focusedField != 1 {
		t.Errorf("focused field = %d, want 1", result.focusedField)
	}
	updated, _ = result.updateAddBinaryForm(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	result = updated.(model)
	if result.focusedField != 0 {
		t.Errorf("focused field after shift-tab = %d, want 0", result.focusedField)
	}
}

func TestAddBinaryURLAcceptsPastedURL(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	updated, _ := state.updateBinariesList(tea.KeyPressMsg{Code: 'a', Text: "a"})
	state = updated.(model)

	url := "https://github.com/owner/repo/releases/download/v1.2.3/tool_linux_amd64.zip"
	updated, _ = state.Update(tea.PasteMsg{Content: url})
	result := updated.(model)

	if result.urlTextInput.Value() != url {
		t.Errorf("pasted URL = %q, want %q", result.urlTextInput.Value(), url)
	}

	updated, _ = result.updateAddBinaryURL(tea.KeyPressMsg{Code: tea.KeyEnter})
	if updated.(model).currentView != viewAddBinaryForm {
		t.Errorf("view after submitting pasted URL = %v, want %v", updated.(model).currentView, viewAddBinaryForm)
	}
}

func TestInstallAndImportTransitions(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.currentView = viewInstallBinary
	state.installBinaryID = "tool"
	state.installReturnView = viewVersions
	state.installVersionInput.SetValue("v1.2.3")
	state.installVersionInput.Focus()

	updated, command := state.updateInstallBinary(tea.KeyPressMsg{Code: tea.KeyEnter})
	result := updated.(model)
	if command == nil || !result.installingInProgress {
		t.Errorf("install state = command %v progress %v", command, result.installingInProgress)
	}
	updated, command = result.updateInstallBinary(tea.KeyPressMsg{Code: 'x', Text: "x"})
	result = updated.(model)
	if command != nil || !result.installingInProgress {
		t.Error("in-progress install should ignore text input")
	}
	updated, _ = result.Update(tea.PasteMsg{Content: "v9.9.9"})
	result = updated.(model)
	if result.installVersionInput.Value() != "v1.2.3" {
		t.Errorf("in-progress install version after paste = %q, want %q", result.installVersionInput.Value(), "v1.2.3")
	}

	importState := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	importState.currentView = viewImportBinary
	updated, _ = importState.updateImportBinary(tea.KeyPressMsg{Code: tea.KeyEnter})
	result = updated.(model)
	if result.errorMessage != "Binary path is required" {
		t.Errorf("empty import path error = %q", result.errorMessage)
	}
	result.importPathInput.SetValue("/tmp/tool")
	updated, _ = result.updateImportBinary(tea.KeyPressMsg{Code: tea.KeyEnter})
	result = updated.(model)
	if result.errorMessage != "Either binary name or GitHub URL is required" {
		t.Errorf("empty import identity error = %q", result.errorMessage)
	}
}

func TestGitHubViewNavigation(t *testing.T) {
	state := initialModel(testutil.NewRepositoryService(t), &config.Config{})
	state.currentView = viewAvailableVersions
	state.selectedBinary = &database.Binary{ID: 1, UserID: "tool", Provider: "github"}
	state.githubAvailableVers = []githubReleaseInfo{{TagName: "v1"}, {TagName: "v2"}}

	updated, _ := state.updateGitHubView(tea.KeyPressMsg{Code: tea.KeyDown})
	state = updated.(model)
	if state.selectedAvailableVersionIdx != 1 {
		t.Errorf("selected release = %d, want 1", state.selectedAvailableVersionIdx)
	}
	updated, _ = state.updateGitHubView(tea.KeyPressMsg{Code: 'i', Text: "i"})
	state = updated.(model)
	if state.currentView != viewInstallBinary || state.installVersionInput.Value() != "v2" {
		t.Errorf("GitHub install state = view %v version %q", state.currentView, state.installVersionInput.Value())
	}
}
