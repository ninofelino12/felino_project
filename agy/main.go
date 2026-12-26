package main

import (
	"context"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"neon-markdown-notes/internal/ai"
	"neon-markdown-notes/internal/config"
	"neon-markdown-notes/internal/db"
	"neon-markdown-notes/internal/tui"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}

	var (
		store      db.Store
		connectErr error
	)
	if cfg.DatabaseURL != "" {
		pgStore, dbErr := db.Connect(context.Background(), cfg.DatabaseURL)
		if dbErr != nil {
			connectErr = dbErr
		} else {
			store = pgStore
			defer pgStore.Close()
		}
	}

	toolbox, err := ai.NewToolbox(cfg.WorkspaceDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init workspace toolbox: %v\n", err)
		os.Exit(1)
	}

	client := ai.NewOpenRouterClient(cfg.OpenRouterAPIKey, cfg.OpenRouterURL)
	agent := ai.NewAgent(client, cfg.OpenRouterModel, toolbox)

	model := tui.NewModel(tui.Options{
		Store:       store,
		DatabaseURL: cfg.DatabaseURL,
		ConnectErr:  connectErr,
		Agent:       agent,
		ModelLister: client,
		AIModel:     cfg.OpenRouterModel,
		AIEnabled:   cfg.OpenRouterAPIKey != "",
		ExportDir:   cfg.WorkspaceDir,
	})

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "run app: %v\n", err)
		os.Exit(1)
	}
}
