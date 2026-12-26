package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"neon-markdown/internal/config"
	"neon-markdown/internal/tui"
)

func main() {
	cfg := config.Load()
	m := tui.NewModel(cfg)

	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	finalModel, err := p.Run()
	if err != nil {
		fmt.Println("Error running TUI:", err)
		os.Exit(1)
	}
	if fm, ok := finalModel.(tui.Model); ok {
		fm.Close()
	}
}