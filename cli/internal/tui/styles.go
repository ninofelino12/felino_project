package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorPrimary  = lipgloss.Color("#2563EB")
	colorMuted   = lipgloss.Color("#6B7280")
	colorError   = lipgloss.Color("#EF4444")
	colorSuccess = lipgloss.Color("#10B981")

	styleTitle = lipgloss.NewStyle().Bold(true).Foreground(colorPrimary)
	styleMuted = lipgloss.NewStyle().Foreground(colorMuted)
	styleErr   = lipgloss.NewStyle().Foreground(colorError)
	styleOk    = lipgloss.NewStyle().Foreground(colorSuccess)
styleSQL   = lipgloss.NewStyle().Foreground(colorPrimary).Bold(true)

	styleHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#1F2937"))
styleSchemaHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(colorPrimary).Padding(0, 1)
	styleBox    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(1, 2)
	styleStatus = lipgloss.NewStyle().Foreground(colorMuted).Italic(true)
)

func boxStyle(m Model) lipgloss.Style {
	w := m.width - 4
	h := m.height - 4
	if w < 20 {
		w = 20
	}
	if h < 5 {
		h = 5
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(1, 2).
		Width(w).
		Height(h)
}
