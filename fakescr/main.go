package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"neon-markdown/internal/tui"
	"neon-markdown/internal/config"
)

func main() {
	cfg := config.Config{DatabaseURL: os.Getenv("DATABASE_URL")}
	m := tui.NewModel(cfg)
	p := tea.NewProgram(m, tea.WithAltScreen())
	final, err := p.Run()
	if err != nil {
		fmt.Println("ERR:", err)
		os.Exit(1)
	}
	if fm, ok := final.(tui.Model); ok {
		fm.Close()
	}
	fmt.Println("finished")
}
