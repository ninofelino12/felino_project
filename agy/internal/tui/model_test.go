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

type fakeStore struct {
	notes       []db.Note
	searchCalls []string
	nextID      int
}

func (f *fakeStore) List(_ context.Context) ([]db.Note, error) {
	out := make([]db.Note, len(f.notes))
	copy(out, f.notes)
	return out, nil
}

func (f *fakeStore) Get(_ context.Context, id string) (db.Note, error) {
	for _, n := range f.notes {
		if n.ID == id {
			return n, nil
		}
	}
	return db.Note{}, db.ErrNotFound
}

func (f *fakeStore) Search(_ context.Context, query string) ([]db.Note, error) {
	f.searchCalls = append(f.searchCalls, query)
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return f.List(context.Background())
	}
	var out []db.Note
	for _, n := range f.notes {
		if strings.Contains(strings.ToLower(n.Title), q) ||
			strings.Contains(strings.ToLower(n.Content), q) {
			out = append(out, n)
		}
	}
	return out, nil
}

func (f *fakeStore) Create(_ context.Context, title, content string) (db.Note, error) {
	f.nextID++
	n := db.Note{
		ID:        string(rune('0' + f.nextID)),
		Title:     title,
		Content:   content,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	f.notes = append([]db.Note{n}, f.notes...)
	return n, nil
}

func (f *fakeStore) Update(_ context.Context, id, title, content string) (db.Note, error) {
	for i := range f.notes {
		if f.notes[i].ID == id {
			f.notes[i].Title = title
			f.notes[i].Content = content
			f.notes[i].UpdatedAt = time.Now()
			return f.notes[i], nil
		}
	}
	return db.Note{}, db.ErrNotFound
}

func (f *fakeStore) Close() {}

type fakeAgent struct {
	reply string
	model string
}

func (a *fakeAgent) Run(_ context.Context, _ []ai.Message, prompt string) (ai.RunResult, error) {
	return ai.RunResult{
		Reply:      a.reply + ": " + prompt,
		RoundsUsed: 1,
	}, nil
}

func (a *fakeAgent) SetModel(model string) {
	a.model = model
}

type fakeModelLister struct {
	models []ai.ModelOption
	err    error
}

func (l fakeModelLister) ListFreeModels(_ context.Context) ([]ai.ModelOption, error) {
	return l.models, l.err
}

func runCmd(m Model, cmd tea.Cmd) Model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	next, _ := m.Update(msg)
	return next.(Model)
}

func TestEmptyDatabaseURLShowsNotice(t *testing.T) {
	m := NewModel(Options{DatabaseURL: ""})
	view := m.View()
	if !strings.Contains(view, "not connected to database") {
		t.Fatalf("expected 'not connected to database' in view, got:\n%s", view)
	}
}

func TestListSearchDetailRawAndExport(t *testing.T) {
	exportDir := t.TempDir()
	now := time.Date(2026, 12, 27, 5, 30, 0, 0, time.UTC)
	store := &fakeStore{
		nextID: 2,
		notes: []db.Note{
			{ID: "1", Title: "Alpha: Notes / v1", Content: "# Alpha Heading\n\nBody **bold** text", CreatedAt: now, UpdatedAt: now},
			{ID: "2", Title: "Beta Plan", Content: "Contains secret keyword neon", CreatedAt: now, UpdatedAt: now},
		},
	}

	m := NewModel(Options{
		Store:       store,
		DatabaseURL: "postgres://fake/db",
		Agent:       &fakeAgent{reply: "ok"},
		AIModel:     "test-model",
		AIEnabled:   true,
		ExportDir:   exportDir,
	})

	// Initial load.
	m = runCmd(m, m.Init())
	if len(m.notes) != 2 {
		t.Fatalf("expected 2 notes loaded, got %d", len(m.notes))
	}

	// Start search with '/'.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = next.(Model)
	if !m.searching {
		t.Fatalf("expected searching=true after '/'")
	}

	// Type "neon" -> local filter matches note #2 by content.
	for _, r := range "neon" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	if len(m.notes) != 1 || m.notes[0].ID != "2" {
		t.Fatalf("expected local filter to match note #2, got %+v", m.notes)
	}

	// Press Enter -> server search called with "neon".
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = runCmd(next.(Model), cmd)
	if len(store.searchCalls) != 1 || store.searchCalls[0] != "neon" {
		t.Fatalf("expected server search for 'neon', got %+v", store.searchCalls)
	}

	// Press Esc -> clears filter and restores all notes.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if len(m.notes) != 2 {
		t.Fatalf("expected 2 notes after Esc, got %d", len(m.notes))
	}

	// Open first note with Enter.
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = runCmd(next.(Model), cmd)
	if m.view != viewDetail || m.currentNote.ID != "1" {
		t.Fatalf("expected detail view for note #1, got view=%d id=%q", m.view, m.currentNote.ID)
	}
	if m.rawMode {
		t.Fatalf("expected rendered mode initially")
	}

	// Toggle raw Markdown with 'r'.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m = next.(Model)
	if !m.rawMode {
		t.Fatalf("expected rawMode=true after 'r'")
	}
	if !strings.Contains(m.detailView.View(), "# Alpha Heading") {
		t.Errorf("expected raw markdown in detail view, got:\n%s", m.detailView.View())
	}

	// Export note with 'e'.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	m = next.(Model)
	expectedPath := filepath.Join(exportDir, "Alpha_Notes_v1.md")
	data, err := os.ReadFile(expectedPath)
	if err != nil {
		t.Fatalf("expected exported file at %s: %v", expectedPath, err)
	}
	if !strings.Contains(string(data), "# Alpha Heading") {
		t.Errorf("unexpected exported content: %q", string(data))
	}

	// Back to list with Backspace.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	m = next.(Model)
	if m.view != viewList {
		t.Fatalf("expected viewList after Backspace, got %d", m.view)
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"Hello World!":      "Hello_World.md",
		"a/b\\c:d*e?f":      "a_b_c_d_e_f.md",
		"   ":               "note.md",
		"already-clean.md":  "already-clean.md",
	}
	for in, want := range cases {
		if got := SanitizeFilename(in); got != want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestModelPickerFiltersAndSwitchesAgentModel(t *testing.T) {
	agent := &fakeAgent{reply: "ok", model: "openrouter/free"}
	lister := fakeModelLister{
		models: []ai.ModelOption{
			{ID: "openrouter/free", Name: "Free Router", ContextLength: 0, IsFree: true},
			{ID: "google/gemma-3-27b-it:free", Name: "Gemma 3 27B", ContextLength: 131072, IsFree: true},
			{ID: "qwen/qwen-2.5-coder-32b-instruct:free", Name: "Qwen Coder 32B", ContextLength: 32768, IsFree: true},
		},
	}

	m := NewModel(Options{
		Agent:       agent,
		ModelLister: lister,
		AIModel:     "openrouter/free",
		AIEnabled:   true,
	})

	// Open AI agent view, then type /model and hit Enter.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m = next.(Model)
	for _, r := range "/model" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.view != viewModelPicker {
		t.Fatalf("expected viewModelPicker, got %d", m.view)
	}

	// Execute async batch command (skipping blink) to load free models.
	if cmd != nil {
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, sub := range batch {
				if sub == nil {
					continue
				}
				subMsg := sub()
				if _, isModels := subMsg.(freeModelsLoadedMsg); isModels {
					next, _ = m.Update(subMsg)
					m = next.(Model)
				}
			}
		} else {
			next, _ = m.Update(msg)
			m = next.(Model)
		}
	}
	if len(m.filteredModels) != 3 {
		t.Fatalf("expected 3 free models loaded, got %d", len(m.filteredModels))
	}

	// Filter for "gemma".
	for _, r := range "gemma" {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	if len(m.filteredModels) != 1 || m.filteredModels[0].ID != "google/gemma-3-27b-it:free" {
		t.Fatalf("unexpected filtered models: %+v", m.filteredModels)
	}

	// Press Enter to select and switch model.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.view != viewAgent {
		t.Fatalf("expected return to viewAgent, got %d", m.view)
	}
	if m.aiModel != "google/gemma-3-27b-it:free" || agent.model != "google/gemma-3-27b-it:free" {
		t.Fatalf("expected model switched to gemma, got ui=%q agent=%q", m.aiModel, agent.model)
	}
}
