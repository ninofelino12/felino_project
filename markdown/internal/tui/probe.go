package tui

import (
	tea "github.com/charmbracelet/bubbletea"
)

func program(m Model) *tea.Program {
	return tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
}