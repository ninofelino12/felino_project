package tui

import "github.com/charmbracelet/lipgloss"

var (
	accentColor   = lipgloss.Color("#00E5FF")
	mutedColor    = lipgloss.Color("#7C8594")
	subtleColor   = lipgloss.Color("#313742")
	errorColor    = lipgloss.Color("#FF5C77")
	successColor  = lipgloss.Color("#4ADE80")
	warnColor     = lipgloss.Color("#FBBF24")
	textColor     = lipgloss.Color("#E6EDF3")
	selectedBg    = lipgloss.Color("#17313B")
	badgeBg       = lipgloss.Color("#1F2937")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(accentColor)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(mutedColor)

	headerBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), false, false, true, false).
			BorderForeground(subtleColor).
			Padding(0, 1)

	footerStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder(), true, false, false, false).
			BorderForeground(subtleColor).
			Foreground(mutedColor).
			Padding(0, 1)

	selectedRowStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(accentColor).
				Background(selectedBg).
				Padding(0, 1)

	normalRowStyle = lipgloss.NewStyle().
			Foreground(textColor).
			Padding(0, 1)

	columnHeaderStyle = lipgloss.NewStyle().
				Bold(true).
				Foreground(mutedColor).
				Padding(0, 1)

	errorBannerStyle = lipgloss.NewStyle().
				Foreground(errorColor).
				Bold(true)

	statusBannerStyle = lipgloss.NewStyle().
				Foreground(successColor)

	loadingStyle = lipgloss.NewStyle().
			Foreground(warnColor).
			Bold(true)

	badgeStyle = lipgloss.NewStyle().
			Foreground(accentColor).
			Background(badgeBg).
			Padding(0, 1).
			Bold(true)

	agentUserStyle = lipgloss.NewStyle().
			Foreground(accentColor).
			Bold(true)

	agentAssistantStyle = lipgloss.NewStyle().
				Foreground(textColor)

	agentMetaStyle = lipgloss.NewStyle().
			Foreground(mutedColor).
			Italic(true)

	inputBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(subtleColor).
			Padding(0, 1)

	focusedInputBoxStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(accentColor).
				Padding(0, 1)
)
