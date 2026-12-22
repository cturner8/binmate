package tui

import (
	"charm.land/lipgloss/v2"
)

// Tab styles
var (
	activeTabStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(primaryColor).
			Padding(0, 2).
			Bold(true)

	inactiveTabStyle = lipgloss.NewStyle().
				Foreground(mutedColor).
				Background(lipgloss.Color("#1F2937")).
				Padding(0, 2)

	tabGapStyle = lipgloss.NewStyle().
			Foreground(mutedColor)
)

// tabDefinition represents a tab in the UI
type tabDefinition struct {
	view  viewState
	label string
}

// availableTabs returns the list of tabs available in the main views
var availableTabs = []tabDefinition{
	{viewBinariesList, "📦 Binaries"},
	{viewConfiguration, "⚙️  Config"},
	{viewHelp, "❓ Help"},
}

// renderTabs renders the tab bar
func (m model) renderTabs() string {
	layout := newMouseLayout(m.currentView)
	m.renderTabsInto(layout)
	return layout.String()
}

func (m model) renderTabsInto(layout *mouseLayout) {
	// Don't show tabs in add binary or versions views
	if m.currentView == viewAddBinaryURL || m.currentView == viewAddBinaryForm || m.currentView == viewVersions {
		return
	}

	for i, tab := range availableTabs {
		var style lipgloss.Style
		if m.currentView == tab.view {
			style = activeTabStyle
		} else {
			style = inactiveTabStyle
		}
		layout.WriteClickable(mouseTargetTab, i, style.Render(tab.label))
	}

	layout.WriteString("\n\n")
}

// getTabForKey returns the view state for a given key press
func getTabForKey(key string) (viewState, bool) {
	switch key {
	case "1":
		return viewBinariesList, true
	case "2":
		return viewConfiguration, true
	case "3":
		return viewHelp, true
	default:
		return viewBinariesList, false
	}
}

// getNextTab returns the next tab in the sequence
func getNextTab(current viewState) viewState {
	for i, tab := range availableTabs {
		if tab.view == current {
			// Return next tab, wrapping around to the beginning
			nextIndex := (i + 1) % len(availableTabs)
			return availableTabs[nextIndex].view
		}
	}
	// Default to first tab if current not found
	return availableTabs[0].view
}

// getPreviousTab returns the previous tab in the sequence
func getPreviousTab(current viewState) viewState {
	for i, tab := range availableTabs {
		if tab.view == current {
			// Return previous tab, wrapping around to the end
			prevIndex := (i - 1 + len(availableTabs)) % len(availableTabs)
			return availableTabs[prevIndex].view
		}
	}
	// Default to last tab if current not found
	return availableTabs[len(availableTabs)-1].view
}

// handleTabCycling handles shift+tab and ctrl+shift+tab for cycling between tabs
// Returns true if a tab cycle key was pressed, along with the updated model
func handleTabCycling(m model, key string) (model, bool) {
	switch key {
	case keyTab:
		m.currentView = getNextTab(m.currentView)
		return m, true
	case keyShiftTab:
		m.currentView = getPreviousTab(m.currentView)
		return m, true
	}
	return m, false
}
