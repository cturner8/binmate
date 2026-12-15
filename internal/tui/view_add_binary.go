package tui

import (
	"fmt"
)

// renderAddBinaryURL renders the add binary URL input view
func (m model) renderAddBinaryURL() string {
	layout := newMouseLayout(m.currentView)
	m.renderAddBinaryURLInto(layout)
	return layout.String()
}

func (m model) renderAddBinaryURLInto(b *mouseLayout) {

	b.WriteString(titleStyle.Render("➕ Add Binary - Enter GitHub Release URL"))
	b.WriteString("\n\n")

	if m.errorMessage != "" {
		b.WriteString(errorStyle.Render("Error: " + m.errorMessage))
		b.WriteString("\n\n")
	}

	b.WriteString("Enter the GitHub release URL for the binary you want to add:\n")
	b.WriteString("\n")
	b.WriteString("Example: https://github.com/owner/repo/releases/download/v1.0.0/binary.tar.gz\n")
	b.WriteString("\n")
	b.WriteString(formLabelStyle.Render("URL: "))
	b.WriteString("\n")
	b.WriteClickable(mouseTargetInput, 0, m.urlTextInput.View())
	b.WriteString("\n\n")
	b.WriteString(helpStyle.Render(getHelpText(m.currentView)))

}

// renderAddBinaryForm renders the add binary configuration form view
func (m model) renderAddBinaryForm() string {
	layout := newMouseLayout(m.currentView)
	m.renderAddBinaryFormInto(layout)
	return layout.String()
}

func (m model) renderAddBinaryFormInto(b *mouseLayout) {

	b.WriteString(titleStyle.Render("➕ Add Binary - Configuration"))
	b.WriteString("\n\n")

	if m.errorMessage != "" {
		b.WriteString(errorStyle.Render("Error: " + m.errorMessage))
		b.WriteString("\n\n")
	}

	if m.parsedBinary == nil {
		b.WriteString(emptyStateStyle.Render("No binary data available"))
		b.WriteString("\n\n")
		b.WriteString(helpStyle.Render(getHelpText(m.currentView)))
		return
	}

	b.WriteString("Configure the binary details:\n")
	b.WriteString("\n")

	// Field labels
	fieldLabels := []string{
		"User ID",
		"Name",
		"Provider",
		"Path",
		"Format",
		"Install Path",
		"Asset Regex",
		"Release Regex",
		"Authenticated",
	}

	// Render each form field
	for i, label := range fieldLabels {
		labelStr := formLabelStyle.Render(fmt.Sprintf("%-15s: ", label))
		b.WriteString(labelStr)

		if i < len(m.formInputs) {
			b.WriteClickable(mouseTargetInput, i, m.formInputs[i].View())
		}
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(helpStyle.Render(getHelpText(m.currentView)))

}
