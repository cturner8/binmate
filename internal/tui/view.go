package tui

import tea "charm.land/bubbletea/v2"

func (m model) View() tea.View {
	layout := m.renderLayout()
	layout.crop(m.visibleOffset(layout, m.scrollOffset), m.height)
	v := tea.NewView(layout.String())
	v.WindowTitle = "binmate"
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.OnMouse = layout.OnMouse
	return v
}

func (m model) renderLayout() *mouseLayout {
	layout := newMouseLayout(m.currentView)
	switch m.currentView {
	case viewBinariesList:
		m.renderBinariesListInto(layout)
	case viewVersions:
		m.renderVersionsInto(layout)
	case viewAddBinaryURL:
		m.renderAddBinaryURLInto(layout)
	case viewAddBinaryForm:
		m.renderAddBinaryFormInto(layout)
	case viewInstallBinary:
		m.renderInstallBinaryInto(layout)
	case viewImportBinary:
		m.renderImportBinaryInto(layout)
	case viewConfiguration:
		m.renderConfigurationInto(layout)
	case viewHelp:
		m.renderHelpInto(layout)
	case viewReleaseNotes:
		layout.WriteString(m.renderReleaseNotes())
	case viewAvailableVersions:
		m.renderAvailableVersionsInto(layout)
	case viewRepositoryInfo:
		layout.WriteString(m.renderRepositoryInfo())
	default:
		layout.WriteString("Unknown view")
	}
	return layout
}
