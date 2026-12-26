package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"neon-markdown-notes/internal/ai"
	"neon-markdown-notes/internal/db"
)

type recordingAgent struct {
	lastHistory []ai.Message
	lastPrompt  string
	model       string
	calls       int
}

func (a *recordingAgent) Run(_ context.Context, history []ai.Message, prompt string) (ai.RunResult, error) {
	a.calls++
	a.lastHistory = append([]ai.Message(nil), history...)
	a.lastPrompt = prompt
	return ai.RunResult{
		Reply:      "PRD executed",
		RoundsUsed: 2,
	}, nil
}

func (a *recordingAgent) SetModel(model string) {
	a.model = model
}

func TestBuildPRDPromptAndWritePRDFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "workspace")
	note := db.Note{
		ID:      "42",
		Title:   "Todo CLI PRD",
		Content: "# Todo CLI\nBuild a CLI app.",
	}

	outPath, err := WritePRDFile(dir, note)
	if err != nil {
		t.Fatalf("WritePRDFile failed: %v", err)
	}
	if outPath != filepath.Join(dir, "PRD.md") {
		t.Fatalf("expected %q, got %q", filepath.Join(dir, "PRD.md"), outPath)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read written PRD.md: %v", err)
	}
	if string(data) != "# Todo CLI\nBuild a CLI app.\n" {
		t.Fatalf("unexpected PRD.md content: %q", string(data))
	}

	prompt := BuildPRDPrompt(note, "use Go stdlib only", true)
	for _, want := range []string{
		"ID=42",
		`Title="Todo CLI PRD"`,
		"use Go stdlib only",
		"saved to PRD.md",
		"# Todo CLI\nBuild a CLI app.",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("expected prompt to contain %q, got:\n%s", want, prompt)
		}
	}
}

func TestRunPRDFromDatabaseList(t *testing.T) {
	workspace := t.TempDir()
	now := time.Date(2026, 12, 27, 6, 15, 0, 0, time.UTC)
	store := &fakeStore{
		notes: []db.Note{
			{ID: "7", Title: "Mini PRD", Content: "# Mini App\nSay hello.", CreatedAt: now, UpdatedAt: now},
		},
	}
	agent := &recordingAgent{model: "openrouter/free"}

	m := NewModel(Options{
		Store:       store,
		DatabaseURL: "postgres://fake/db",
		Agent:       agent,
		AIModel:     "openrouter/free",
		AIEnabled:   true,
		ExportDir:   workspace,
	})

	// Load notes from fake DB.
	m = runCmd(m, m.Init())
	// Seed non-empty agent history to verify PRD run starts cleanly.
	m.agentHistory = []ai.Message{{Role: "user", Content: "old chat"}}

	// Press 'p' on selected note -> loads full note and opens viewRunPRD.
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	m = runCmd(next.(Model), cmd)
	if m.view != viewRunPRD {
		t.Fatalf("expected viewRunPRD, got %d", m.view)
	}
	if m.prdSaveToFile {
		t.Fatalf("expected prdSaveToFile default false")
	}

	// Toggle save to ./PRD.md with Tab.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if !m.prdSaveToFile {
		t.Fatalf("expected prdSaveToFile=true after Tab")
	}

	// Type optional extra instructions.
	for _, r := range "keep it simple" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}

	// Press Enter -> writes PRD.md and launches agent run.
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = runCmd(next.(Model), cmd)
	if m.view != viewAgent {
		t.Fatalf("expected viewAgent after starting PRD run, got %d", m.view)
	}
	if agent.calls != 1 {
		t.Fatalf("expected agent to be called once, got %d", agent.calls)
	}
	if len(agent.lastHistory) != 0 {
		t.Fatalf("expected fresh history for PRD run, got %d messages", len(agent.lastHistory))
	}
	if !strings.Contains(agent.lastPrompt, "# Mini App") || !strings.Contains(agent.lastPrompt, "keep it simple") {
		t.Fatalf("unexpected PRD prompt sent to agent:\n%s", agent.lastPrompt)
	}
	saved, err := os.ReadFile(filepath.Join(workspace, "PRD.md"))
	if err != nil {
		t.Fatalf("expected PRD.md to be written: %v", err)
	}
	if !strings.Contains(string(saved), "# Mini App") {
		t.Fatalf("unexpected PRD.md content: %q", string(saved))
	}
	if len(m.agentTranscript) < 2 || m.agentTranscript[1].role != "assistant" || m.agentTranscript[1].text != "PRD executed" {
		t.Errorf("expected assistant reply 'PRD executed' in transcript, got %+v", m.agentTranscript)
	}
	if !strings.Contains(m.agentViewport.View(), "Run PRD from DB note #7") {
		t.Errorf("expected run label in viewport, got:\n%s", m.agentViewport.View())
	}
}

func TestRunPRDBlockedWithoutAPIKey(t *testing.T) {
	m := NewModel(Options{
		AIModel:   "openrouter/free",
		AIEnabled: false,
	})
	m.notes = []db.Note{{ID: "1", Title: "Some PRD", Content: "# Spec"}}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	m = next.(Model)
	if m.view != viewRunPRD {
		t.Fatalf("expected viewRunPRD, got %d", m.view)
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if cmd != nil {
		t.Fatalf("expected no command when AI is disabled")
	}
	if !strings.Contains(m.errMsg, "OPENROUTER_API_KEY") {
		t.Fatalf("expected OPENROUTER_API_KEY error, got %q", m.errMsg)
	}
}
