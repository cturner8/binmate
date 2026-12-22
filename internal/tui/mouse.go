package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type mouseTargetKind uint8

const (
	mouseTargetTab mouseTargetKind = iota
	mouseTargetRow
	mouseTargetInput
)

type mouseAction struct {
	kind       mouseTargetKind
	index      int
	sourceView viewState
}

type mouseActionMsg struct {
	action mouseAction
}

type mouseTarget struct {
	startX int
	startY int
	endX   int
	endY   int
	action mouseAction
}

func (t mouseTarget) contains(x, y int) bool {
	return x >= t.startX &&
		x < t.endX &&
		y >= t.startY &&
		y < t.endY
}

type mouseLayout struct {
	content    strings.Builder
	x          int
	y          int
	sourceView viewState
	targets    []mouseTarget
}

func newMouseLayout(sourceView viewState) *mouseLayout {
	return &mouseLayout{sourceView: sourceView}
}

func (l *mouseLayout) WriteString(s string) (int, error) {
	l.advance(s)
	return l.content.WriteString(s)
}

func (l *mouseLayout) WriteClickable(kind mouseTargetKind, index int, s string) (int, error) {
	l.register(kind, index, s)
	return l.WriteString(s)
}

func (l *mouseLayout) String() string {
	return l.content.String()
}

func (l *mouseLayout) crop(offset, height int) {
	if height <= 0 {
		return
	}

	lines := strings.Split(l.String(), "\n")
	offset = max(0, min(offset, max(0, len(lines)-height)))
	end := min(len(lines), offset+height)
	l.content.Reset()
	l.content.WriteString(strings.Join(lines[offset:end], "\n"))

	targets := l.targets[:0]
	for _, target := range l.targets {
		if target.startY >= offset && target.startY < end {
			target.startY -= offset
			target.endY -= offset
			targets = append(targets, target)
		}
	}
	l.targets = targets
}

func (l *mouseLayout) OnMouse(msg tea.MouseMsg) tea.Cmd {
	click, ok := msg.(tea.MouseClickMsg)
	if !ok || click.Button != tea.MouseLeft {
		return nil
	}

	action, ok := l.actionAt(click.X, click.Y)
	if !ok {
		return nil
	}

	return func() tea.Msg {
		return mouseActionMsg{action: action}
	}
}

func (l *mouseLayout) actionAt(x, y int) (mouseAction, bool) {
	for i := len(l.targets) - 1; i >= 0; i-- {
		if l.targets[i].contains(x, y) {
			return l.targets[i].action, true
		}
	}
	return mouseAction{}, false
}

func (l *mouseLayout) register(kind mouseTargetKind, index int, s string) {
	x, y := l.x, l.y
	for _, segment := range strings.SplitAfter(s, "\n") {
		line := strings.TrimSuffix(segment, "\n")
		width := lipgloss.Width(line)
		if width > 0 {
			l.targets = append(l.targets, mouseTarget{
				startX: x,
				startY: y,
				endX:   x + width,
				endY:   y + 1,
				action: mouseAction{
					kind:       kind,
					index:      index,
					sourceView: l.sourceView,
				},
			})
		}

		if strings.HasSuffix(segment, "\n") {
			x = 0
			y++
		} else {
			x += width
		}
	}
}

func (l *mouseLayout) advance(s string) {
	for _, segment := range strings.SplitAfter(s, "\n") {
		line := strings.TrimSuffix(segment, "\n")
		l.x += lipgloss.Width(line)
		if strings.HasSuffix(segment, "\n") {
			l.x = 0
			l.y++
		}
	}
}

func (m model) updateMouse(msg mouseActionMsg) (tea.Model, tea.Cmd) {
	if msg.action.sourceView != m.currentView {
		return m, nil
	}

	switch msg.action.kind {
	case mouseTargetTab:
		if msg.action.index >= 0 && msg.action.index < len(availableTabs) {
			m.currentView = availableTabs[msg.action.index].view
		}

	case mouseTargetRow:
		m.selectMouseRow(msg.action.index)

	case mouseTargetInput:
		m.focusMouseInput(msg.action.index)
	}

	return m, nil
}

func (m *model) selectMouseRow(index int) {
	if index < 0 {
		return
	}

	switch m.currentView {
	case viewBinariesList:
		if m.loading || m.confirmingRemove || m.filterPanelOpen {
			return
		}
		displayed := getDisplayBinaries(m.binaries, m.activeFilters, m.searchQuery, m.sortMode, m.sortAscending)
		if index < len(displayed) {
			m.selectedIndex = index
		}

	case viewVersions:
		if !m.loading && index < len(m.installations) {
			m.selectedVersionIdx = index
		}

	case viewAvailableVersions:
		if !m.githubLoading && m.githubError == "" && index < len(m.githubAvailableVers) {
			m.selectedAvailableVersionIdx = index
		}
	}
}

func (m *model) focusMouseInput(index int) {
	if index < 0 {
		return
	}

	valid := false
	switch m.currentView {
	case viewBinariesList:
		valid = m.searchMode && index == 0

	case viewAddBinaryURL:
		valid = index == 0

	case viewAddBinaryForm:
		valid = index < len(m.formInputs)

	case viewInstallBinary:
		valid = index == 0 && !m.installingInProgress

	case viewImportBinary:
		valid = index < 4
	}
	if !valid {
		return
	}

	m.blurAllTextInputs()
	switch m.currentView {
	case viewBinariesList:
		m.searchTextInput.Focus()

	case viewAddBinaryURL:
		m.urlTextInput.Focus()

	case viewAddBinaryForm:
		m.focusedField = index
		m.formInputs[index].Focus()

	case viewInstallBinary:
		m.installVersionInput.Focus()

	case viewImportBinary:
		m.importFocusIdx = index
		switch index {
		case 0:
			m.importPathInput.Focus()
		case 1:
			m.importNameInput.Focus()
		case 2:
			m.importURLInput.Focus()
		case 3:
			m.importVersionInput.Focus()
		}
	}
}

func (m *model) blurAllTextInputs() {
	m.searchTextInput.Blur()
	m.urlTextInput.Blur()
	m.installVersionInput.Blur()
	m.importPathInput.Blur()
	m.importNameInput.Blur()
	m.importURLInput.Blur()
	m.importVersionInput.Blur()
	for i := range m.formInputs {
		m.formInputs[i].Blur()
	}
}
