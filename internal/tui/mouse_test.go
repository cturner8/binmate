package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
)

func TestMouseLayoutTracksTerminalCellWidths(t *testing.T) {
	layout := newMouseLayout(viewBinariesList)
	layout.WriteString("title\n")
	text := lipgloss.NewStyle().Foreground(lipgloss.Color("#F97316")).Render("📦 binary")
	layout.WriteClickable(mouseTargetRow, 2, text)

	target := findMouseTarget(t, layout, mouseTargetRow, 2)
	if target.startX != 0 {
		t.Errorf("target startX = %d, want 0", target.startX)
	}
	if target.startY != 1 {
		t.Errorf("target startY = %d, want 1", target.startY)
	}
	if target.endX != lipgloss.Width(text) {
		t.Errorf("target endX = %d, want %d", target.endX, lipgloss.Width(text))
	}

	action, ok := layout.actionAt(target.endX-1, target.startY)
	if !ok {
		t.Fatal("actionAt() did not find the target's last cell")
	}
	if action.index != 2 {
		t.Errorf("actionAt() index = %d, want 2", action.index)
	}
	if _, ok := layout.actionAt(target.endX, target.startY); ok {
		t.Error("actionAt() found a target at the exclusive end boundary")
	}
}

func TestMouseViewEnablesCellMotion(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})

	view := m.View()

	if view.MouseMode != tea.MouseModeCellMotion {
		t.Errorf("View().MouseMode = %v, want %v", view.MouseMode, tea.MouseModeCellMotion)
	}
	if !view.AltScreen {
		t.Error("View().AltScreen should be true so mouse coordinates match the view")
	}
	if view.OnMouse == nil {
		t.Fatal("View().OnMouse should not be nil")
	}
}

func TestMouseLayoutIgnoresUnsupportedEvents(t *testing.T) {
	layout := newMouseLayout(viewBinariesList)
	layout.WriteClickable(mouseTargetRow, 0, "row")

	events := []tea.MouseMsg{
		tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseRight},
		tea.MouseReleaseMsg{X: 0, Y: 0, Button: tea.MouseLeft},
		tea.MouseWheelMsg{X: 0, Y: 0, Button: tea.MouseWheelUp},
		tea.MouseClickMsg{X: 100, Y: 100, Button: tea.MouseLeft},
	}
	for _, event := range events {
		if cmd := layout.OnMouse(event); cmd != nil {
			t.Errorf("OnMouse(%T) returned an unexpected command", event)
		}
	}
}

func TestMouseTabClickChangesView(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.loading = false
	m.binaries = []BinaryWithMetadata{
		{Binary: &database.Binary{ID: 1, Name: "Binary"}},
	}

	updated := clickMouseTarget(t, m, mouseTargetTab, 2)

	if updated.currentView != viewHelp {
		t.Errorf("tab click currentView = %v, want %v", updated.currentView, viewHelp)
	}
}

func TestMouseRowClickOnlyChangesSelection(t *testing.T) {
	t.Run("binaries", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.loading = false
		m.binaries = []BinaryWithMetadata{
			{Binary: &database.Binary{ID: 1, Name: "Alpha", Provider: "github"}},
			{Binary: &database.Binary{ID: 2, Name: "Beta", Provider: "github"}},
		}

		updated := clickMouseTarget(t, m, mouseTargetRow, 1)

		if updated.selectedIndex != 1 {
			t.Errorf("selectedIndex = %d, want 1", updated.selectedIndex)
		}
		if updated.currentView != viewBinariesList {
			t.Errorf("row click changed view to %v", updated.currentView)
		}
		if updated.selectedBinary != nil {
			t.Error("row click should not activate the binary")
		}
	})

	t.Run("filtered binaries", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.loading = false
		m.binaries = []BinaryWithMetadata{
			{Binary: &database.Binary{ID: 1, Name: "Alpha", Provider: "github"}},
			{Binary: &database.Binary{ID: 2, Name: "Beta", Provider: "gitlab"}},
		}
		m.activeFilters["provider"] = "github"

		updated := clickMouseTarget(t, m, mouseTargetRow, 0)

		if updated.selectedIndex != 0 {
			t.Errorf("selectedIndex = %d, want 0", updated.selectedIndex)
		}
		if target, ok := m.renderLayout().actionAt(100, 100); ok {
			t.Errorf("unexpected target at out-of-range position: %+v", target)
		}
	})

	t.Run("installed versions", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewVersions
		m.installations = []*database.Installation{
			{ID: 1, Version: "v1"},
			{ID: 2, Version: "v2"},
		}
		m.loading = false

		updated := clickMouseTarget(t, m, mouseTargetRow, 1)

		if updated.selectedVersionIdx != 1 {
			t.Errorf("selectedVersionIdx = %d, want 1", updated.selectedVersionIdx)
		}
	})

	t.Run("available versions", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewAvailableVersions
		m.githubAvailableVers = []githubReleaseInfo{
			{TagName: "v1"},
			{TagName: "v2"},
		}
		m.githubLoading = false

		updated := clickMouseTarget(t, m, mouseTargetRow, 1)

		if updated.selectedAvailableVersionIdx != 1 {
			t.Errorf("selectedAvailableVersionIdx = %d, want 1", updated.selectedAvailableVersionIdx)
		}
	})
}

func TestMouseTextFieldClickChangesFocusOnly(t *testing.T) {
	t.Run("search", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.loading = false
		m.searchMode = true
		m.binaries = []BinaryWithMetadata{
			{Binary: &database.Binary{ID: 1, Name: "Binary"}},
		}

		updated := clickMouseTarget(t, m, mouseTargetInput, 0)

		if !updated.searchTextInput.Focused() {
			t.Error("search input should be focused")
		}
	})

	t.Run("add URL", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewAddBinaryURL
		m.urlTextInput.SetValue("https://example.test/binary.tar.gz")
		m.urlTextInput.SetCursor(3)

		updated := clickMouseTarget(t, m, mouseTargetInput, 0)

		if !updated.urlTextInput.Focused() {
			t.Error("URL input should be focused")
		}
		if updated.urlTextInput.Position() != 3 {
			t.Errorf("URL cursor position = %d, want 3", updated.urlTextInput.Position())
		}
	})

	t.Run("add form", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewAddBinaryForm
		m.parsedBinary = &parsedBinaryConfig{name: "Binary"}
		m.formInputs = createFormInputs(m.parsedBinary)
		m.focusedField = 0
		m.formInputs[0].Focus()

		updated := clickMouseTarget(t, m, mouseTargetInput, 4)

		if updated.focusedField != 4 {
			t.Errorf("focusedField = %d, want 4", updated.focusedField)
		}
		if updated.formInputs[0].Focused() {
			t.Error("previous form input should be blurred")
		}
		if !updated.formInputs[4].Focused() {
			t.Error("clicked form input should be focused")
		}
	})

	t.Run("install", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewInstallBinary
		m.installBinaryID = "binary"

		updated := clickMouseTarget(t, m, mouseTargetInput, 0)

		if !updated.installVersionInput.Focused() {
			t.Error("install version input should be focused")
		}
	})

	t.Run("import", func(t *testing.T) {
		m := initialModel(&repository.Service{}, &config.Config{})
		m.currentView = viewImportBinary
		m.importPathInput.Focus()
		m.importFocusIdx = 0

		updated := clickMouseTarget(t, m, mouseTargetInput, 3)

		if updated.importFocusIdx != 3 {
			t.Errorf("importFocusIdx = %d, want 3", updated.importFocusIdx)
		}
		if updated.importPathInput.Focused() {
			t.Error("previous import input should be blurred")
		}
		if !updated.importVersionInput.Focused() {
			t.Error("clicked import input should be focused")
		}
	})
}

func TestMouseActionFromPreviousViewIsIgnored(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.currentView = viewHelp

	updated, cmd := m.Update(mouseActionMsg{
		action: mouseAction{
			kind:       mouseTargetTab,
			index:      0,
			sourceView: viewBinariesList,
		},
	})
	changed := updated.(model)

	if changed.currentView != viewHelp {
		t.Errorf("stale mouse action changed currentView to %v", changed.currentView)
	}
	if cmd != nil {
		t.Error("stale mouse action returned a command")
	}
}

func clickMouseTarget(t *testing.T, m model, kind mouseTargetKind, index int) model {
	t.Helper()

	layout := m.renderLayout()
	target := findMouseTarget(t, layout, kind, index)
	view := m.View()
	cmd := view.OnMouse(tea.MouseClickMsg{
		X:      target.startX,
		Y:      target.startY,
		Button: tea.MouseLeft,
	})
	if cmd == nil {
		t.Fatal("mouse click did not produce an action command")
	}

	updated, actionCmd := m.Update(cmd())
	if actionCmd != nil {
		t.Fatal("mouse action returned an unexpected command")
	}
	return updated.(model)
}

func findMouseTarget(t *testing.T, layout *mouseLayout, kind mouseTargetKind, index int) mouseTarget {
	t.Helper()

	for _, target := range layout.targets {
		if target.action.kind == kind && target.action.index == index {
			return target
		}
	}
	t.Fatalf("mouse target kind %d index %d was not registered", kind, index)
	return mouseTarget{}
}
