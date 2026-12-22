package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"cturner8/binmate/internal/core/config"
	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/database/repository"
)

func TestScrollHelpAndReleaseNotes(t *testing.T) {
	for _, view := range []viewState{viewHelp, viewReleaseNotes} {
		t.Run(view.String(), func(t *testing.T) {
			m := initialModel(&repository.Service{}, &config.Config{})
			m.currentView = view
			m.height, m.width = 8, 80
			m.githubReleaseInfo = &githubReleaseInfo{Body: strings.Repeat("release line\n", 30) + "last release line"}
			original := m.View().Content

			updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
			m = updated.(model)
			if m.scrollOffset == 0 || m.View().Content == original {
				t.Fatal("page down did not scroll the view")
			}
			for i := 0; i < 20; i++ {
				updated, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
				m = updated.(model)
			}
			want := "Success/error messages"
			if view == viewReleaseNotes {
				want = "last release line"
			}
			if !strings.Contains(m.View().Content, want) {
				t.Fatalf("bottom of view does not contain %q", want)
			}
			if got := strings.Count(m.View().Content, "\n") + 1; got > m.height {
				t.Fatalf("view has %d lines, exceeds height %d", got, m.height)
			}

			for i := 0; i < 20; i++ {
				updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyPgUp})
				m = updated.(model)
			}
			if m.scrollOffset != 0 {
				t.Fatalf("page up offset = %d, want 0", m.scrollOffset)
			}
		})
	}
}

func TestScrollingFollowsTableSelectionsAndMouseCoordinates(t *testing.T) {
	for _, view := range []viewState{viewBinariesList, viewVersions, viewAvailableVersions} {
		t.Run(view.String(), func(t *testing.T) {
			m := initialModel(&repository.Service{}, &config.Config{})
			m.currentView, m.loading = view, false
			m.height, m.width = 8, 80
			for i := 0; i < 30; i++ {
				m.binaries = append(m.binaries, BinaryWithMetadata{Binary: &database.Binary{ID: int64(i + 1), Name: fmt.Sprintf("Binary %02d", i)}})
				m.installations = append(m.installations, &database.Installation{ID: int64(i + 1), Version: fmt.Sprintf("v%d", i)})
				m.githubAvailableVers = append(m.githubAvailableVers, githubReleaseInfo{TagName: fmt.Sprintf("v%d", i)})
			}
			for i := 0; i < 20; i++ {
				updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
				m = updated.(model)
			}
			if m.scrollOffset == 0 {
				t.Fatal("selection did not scroll")
			}
			assertActiveTargetVisible(t, m)

			layout := m.renderLayout()
			layout.crop(m.visibleOffset(layout, m.scrollOffset), m.height)
			var clicked mouseTarget
			for _, target := range layout.targets {
				if target.action.kind == mouseTargetRow && target.action.index != 20 {
					clicked = target
					break
				}
			}
			if clicked.action.kind != mouseTargetRow {
				t.Fatal("no other visible row")
			}
			cmd := m.View().OnMouse(tea.MouseClickMsg{X: clicked.startX, Y: clicked.startY, Button: tea.MouseLeft})
			if cmd == nil {
				t.Fatal("visible row click was not recognised")
			}
			updated, _ := m.Update(cmd())
			m = updated.(model)
			_, index, _ := m.activeTarget()
			if index != clicked.action.index {
				t.Fatalf("clicked row %d selected row %d", clicked.action.index, index)
			}
			assertActiveTargetVisible(t, m)

			updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
			m = updated.(model)
			assertActiveTargetVisible(t, m)
			updated, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 3})
			m = updated.(model)
			assertActiveTargetVisible(t, m)
		})
	}
}

func TestScrollingFollowsFormFocus(t *testing.T) {
	for _, view := range []viewState{viewAddBinaryForm, viewImportBinary} {
		t.Run(view.String(), func(t *testing.T) {
			m := initialModel(&repository.Service{}, &config.Config{})
			m.currentView, m.height, m.width = view, 5, 80
			if view == viewAddBinaryForm {
				m.parsedBinary = &parsedBinaryConfig{name: "Binary"}
				m.formInputs = createFormInputs(m.parsedBinary)
				m.formInputs[0].Focus()
			} else {
				m.importPathInput.Focus()
			}
			for i := 0; i < 3; i++ {
				updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
				m = updated.(model)
				assertActiveTargetVisible(t, m)
			}
			if m.scrollOffset == 0 {
				t.Fatal("focus did not scroll")
			}
			layout := m.renderLayout()
			layout.crop(m.visibleOffset(layout, m.scrollOffset), m.height)
			target := findMouseTarget(t, layout, mouseTargetInput, 3)
			cmd := m.View().OnMouse(tea.MouseClickMsg{X: target.startX, Y: target.startY, Button: tea.MouseLeft})
			if cmd == nil {
				t.Fatal("visible input click was not recognised")
			}
			updated, _ := m.Update(cmd())
			m = updated.(model)
			assertActiveTargetVisible(t, m)
			updated, _ = m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
			m = updated.(model)
			assertActiveTargetVisible(t, m)
		})
	}
}

func TestScrollResetsOnViewChangeAndNarrowResize(t *testing.T) {
	m := initialModel(&repository.Service{}, &config.Config{})
	m.currentView, m.height, m.width = viewHelp, 5, 80
	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	m = updated.(model)
	updated, _ = m.Update(tea.KeyPressMsg{Code: '2', Text: "2"})
	m = updated.(model)
	if m.currentView != viewConfiguration || m.scrollOffset != 0 {
		t.Fatalf("view change retained offset: view=%v offset=%d", m.currentView, m.scrollOffset)
	}

	for _, view := range []viewState{viewBinariesList, viewVersions} {
		m.currentView = view
		m.loading = false
		m.binaries = []BinaryWithMetadata{{Binary: &database.Binary{Name: "Binary"}}}
		m.installations = []*database.Installation{{Version: "v"}}
		for width := 1; width <= 30; width++ {
			updated, _ = m.Update(tea.WindowSizeMsg{Width: width, Height: 1})
			m = updated.(model)
			assertActiveTargetVisible(t, m)
		}
	}
}

func TestCropExcludesOffscreenMouseTargets(t *testing.T) {
	layout := newMouseLayout(viewBinariesList)
	layout.WriteClickable(mouseTargetRow, 0, "first\n")
	layout.WriteClickable(mouseTargetRow, 1, "second\n")
	layout.WriteClickable(mouseTargetRow, 2, "third")
	layout.crop(1, 1)
	if layout.String() != "second" {
		t.Fatalf("cropped content = %q", layout.String())
	}
	if len(layout.targets) != 1 || layout.targets[0].action.index != 1 || layout.targets[0].startY != 0 {
		t.Fatalf("cropped targets = %+v", layout.targets)
	}
	if _, ok := layout.actionAt(0, 1); ok {
		t.Fatal("off-screen target remained clickable")
	}
}

func assertActiveTargetVisible(t *testing.T, m model) {
	t.Helper()
	kind, index, active := m.activeTarget()
	if !active {
		t.Fatal("expected an active target")
	}
	layout := m.renderLayout()
	layout.crop(m.visibleOffset(layout, m.scrollOffset), m.height)
	target := findMouseTarget(t, layout, kind, index)
	if target.startY < 0 || target.startY >= m.height {
		t.Fatalf("active target at row %d, height %d", target.startY, m.height)
	}
}
