package tui

import "strings"

func (m model) activeTarget() (mouseTargetKind, int, bool) {
	switch m.currentView {
	case viewBinariesList:
		if m.loading || m.confirmingRemove || m.filterPanelOpen {
			break
		}
		if m.searchMode {
			return mouseTargetInput, 0, true
		}
		return mouseTargetRow, m.selectedIndex, true
	case viewVersions:
		if !m.loading {
			return mouseTargetRow, m.selectedVersionIdx, true
		}
	case viewAvailableVersions:
		if !m.githubLoading && m.githubError == "" {
			return mouseTargetRow, m.selectedAvailableVersionIdx, true
		}
	case viewAddBinaryURL, viewInstallBinary:
		return mouseTargetInput, 0, true
	case viewAddBinaryForm:
		return mouseTargetInput, m.focusedField, true
	case viewImportBinary:
		return mouseTargetInput, m.importFocusIdx, true
	}
	return 0, 0, false
}

func (m model) visibleOffset(layout *mouseLayout, offset int) int {
	if m.height <= 0 {
		return 0
	}
	offset = max(0, min(offset, max(0, strings.Count(layout.String(), "\n")+1-m.height)))
	kind, index, active := m.activeTarget()
	if active {
		for _, target := range layout.targets {
			if target.action.kind == kind && target.action.index == index {
				if target.startY < offset {
					offset = target.startY
				} else if target.startY >= offset+m.height {
					offset = target.startY - m.height + 1
				}
				break
			}
		}
	}
	return offset
}

func (m *model) keepActiveVisible() {
	layout := m.renderLayout()
	m.scrollOffset = m.visibleOffset(layout, m.scrollOffset)
}

func (m *model) scroll(delta int) {
	layout := m.renderLayout()
	offset := m.visibleOffset(layout, m.scrollOffset)
	offset = max(0, min(offset+delta, max(0, strings.Count(layout.String(), "\n")+1-m.height)))

	kind, _, active := m.activeTarget()
	if active {
		// If scrolling passes the current selection, select the closest visible
		// row or field so keyboard actions never target an off-screen item.
		currentOffset := m.visibleOffset(layout, offset)
		if currentOffset != offset {
			var nearest *mouseTarget
			for i := range layout.targets {
				target := &layout.targets[i]
				if target.action.kind != kind || target.startY < offset || target.startY >= offset+m.height {
					continue
				}
				if nearest == nil || (delta > 0 && target.startY < nearest.startY) ||
					(delta < 0 && target.startY > nearest.startY) {
					nearest = target
				}
			}
			if nearest != nil {
				if kind == mouseTargetRow {
					m.selectMouseRow(nearest.action.index)
				} else {
					m.focusMouseInput(nearest.action.index)
				}
			}
		}
	}
	m.scrollOffset = m.visibleOffset(layout, offset)
}
