package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"

	"neon-markdown-notes/internal/ai"
	"neon-markdown-notes/internal/db"
)

const (
	defaultWidth  = 96
	defaultHeight = 28
	notConnected  = "not connected to database"
)

type viewMode int

const (
	viewList viewMode = iota
	viewDetail
	viewEditor
	viewAgent
	viewModelPicker
	viewRunPRD
)

// AgentRunner abstracts the AI agent for easy testing in the TUI.
type AgentRunner interface {
	Run(ctx context.Context, history []ai.Message, userPrompt string) (ai.RunResult, error)
	SetModel(model string)
}

// Options configures the Bubble Tea model.
type Options struct {
	Store       db.Store
	DatabaseURL string
	ConnectErr  error
	Agent       AgentRunner
	ModelLister ai.ModelLister
	AIModel     string
	AIEnabled   bool
	ExportDir   string
}

type notesLoadedMsg struct {
	notes       []db.Note
	err         error
	fromSearch  bool
	searchQuery string
}

type noteLoadedMsg struct {
	note   db.Note
	err    error
	runPRD bool
}

type noteSavedMsg struct {
	note    db.Note
	created bool
	err     error
}

type agentReplyMsg struct {
	result ai.RunResult
	err    error
}

type freeModelsLoadedMsg struct {
	models   []ai.ModelOption
	fallback bool
	err      error
}

type chatEntry struct {
	role string
	text string
	meta string
}

// Model is the root Bubble Tea model for Neon Markdown Notes.
type Model struct {
	store       db.Store
	databaseURL string
	connectErr  error
	agent       AgentRunner
	modelLister ai.ModelLister
	aiModel     string
	aiEnabled   bool
	exportDir   string

	view         viewMode
	previousView viewMode
	width        int
	height       int

	// List & search state
	allNotes    []db.Note
	notes       []db.Note
	cursor      int
	listOffset  int
	searching   bool
	searchInput textinput.Model
	activeQuery string

	// Detail state
	currentNote db.Note
	rawMode     bool
	detailView  viewport.Model

	// Editor state
	editorIsNew   bool
	editorNoteID  string
	editorFocus   int // 0 = title, 1 = content
	titleInput    textinput.Model
	contentEditor textarea.Model

	// AI agent state
	agentHistory    []ai.Message
	agentTranscript []chatEntry
	agentInput      textinput.Model
	agentViewport   viewport.Model
	agentLoading    bool

	// Free model picker state
	allModels      []ai.ModelOption
	filteredModels []ai.ModelOption
	modelCursor    int
	modelOffset    int
	modelFilter    textinput.Model
	modelsLoading  bool
	modelsLoaded   bool
	modelsFallback bool
	modelReturnTo  viewMode

	// Run PRD from database note state
	prdNote        db.Note
	prdSaveToFile  bool
	prdExtraInput  textinput.Model
	prdReturnTo    viewMode

	// Shared status state
	loading   bool
	statusMsg string
	errMsg    string
}

// NewModel creates a ready-to-run Bubble Tea model.
func NewModel(opts Options) Model {
	searchIn := textinput.New()
	searchIn.Placeholder = "search title or content..."
	searchIn.CharLimit = 200
	searchIn.Prompt = "/ "

	titleIn := textinput.New()
	titleIn.Placeholder = "Note title..."
	titleIn.CharLimit = 200
	titleIn.Prompt = "Title: "

	contentEd := textarea.New()
	contentEd.Placeholder = "Write Markdown content here..."
	contentEd.ShowLineNumbers = true

	agentIn := textinput.New()
	agentIn.Placeholder = "Ask the AI agent about this project..."
	agentIn.CharLimit = 1000
	agentIn.Prompt = "You > "

	modelFilterIn := textinput.New()
	modelFilterIn.Placeholder = "filter free models by id or name..."
	modelFilterIn.CharLimit = 200
	modelFilterIn.Prompt = "Filter: "

	prdExtraIn := textinput.New()
	prdExtraIn.Placeholder = "optional extra instructions (e.g. 'use Go', 'skip tests')..."
	prdExtraIn.CharLimit = 500
	prdExtraIn.Prompt = "Instructions: "

	exportDir := strings.TrimSpace(opts.ExportDir)
	if exportDir == "" {
		exportDir = "workspace"
	}

	m := Model{
		store:         opts.Store,
		databaseURL:   strings.TrimSpace(opts.DatabaseURL),
		connectErr:    opts.ConnectErr,
		agent:         opts.Agent,
		modelLister:   opts.ModelLister,
		aiModel:       opts.AIModel,
		aiEnabled:     opts.AIEnabled,
		exportDir:     exportDir,
		view:          viewList,
		previousView:  viewList,
		modelReturnTo: viewList,
		width:         defaultWidth,
		height:        defaultHeight,
		searchInput:   searchIn,
		titleInput:    titleIn,
		contentEditor: contentEd,
		agentInput:    agentIn,
		modelFilter:   modelFilterIn,
		prdExtraInput: prdExtraIn,
		prdReturnTo:   viewList,
		detailView:    viewport.New(defaultWidth-2, defaultHeight-6),
		agentViewport: viewport.New(defaultWidth-4, defaultHeight-10),
	}

	if m.databaseURL == "" && m.store == nil {
		m.errMsg = notConnected
	} else if m.connectErr != nil {
		m.errMsg = m.connectErr.Error()
	}

	return m
}

// Init kicks off the initial database load when connected.
func (m Model) Init() tea.Cmd {
	if m.store == nil {
		return nil
	}
	return m.loadNotesCmd()
}

// Update handles Bubble Tea messages and keyboard navigation.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeComponents()
		if m.view == viewDetail {
			m.refreshDetailContent()
		}
		if m.view == viewAgent {
			m.refreshAgentTranscript(false)
		}
		return m, nil

	case notesLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.errMsg = ""
		if msg.fromSearch {
			m.notes = append([]db.Note(nil), msg.notes...)
			m.activeQuery = msg.searchQuery
			if msg.searchQuery == "" {
				m.allNotes = append([]db.Note(nil), msg.notes...)
				m.statusMsg = fmt.Sprintf("Loaded %d notes", len(m.notes))
			} else {
				m.statusMsg = fmt.Sprintf("Server search %q: %d matches", msg.searchQuery, len(m.notes))
			}
		} else {
			m.allNotes = append([]db.Note(nil), msg.notes...)
			if m.activeQuery != "" {
				m.applyLocalFilter(m.activeQuery)
			} else {
				m.notes = append([]db.Note(nil), msg.notes...)
			}
			m.statusMsg = fmt.Sprintf("Loaded %d notes", len(m.allNotes))
		}
		m.clampCursor()
		return m, nil

	case noteLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.errMsg = ""
		m.currentNote = msg.note
		if msg.runPRD {
			return m, m.openRunPRD(msg.note)
		}
		m.rawMode = false
		m.view = viewDetail
		m.resizeComponents()
		m.refreshDetailContent()
		m.detailView.GotoTop()
		return m, nil

	case noteSavedMsg:
		m.loading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			return m, nil
		}
		m.errMsg = ""
		m.upsertNote(msg.note)
		m.currentNote = msg.note
		if msg.created {
			m.statusMsg = fmt.Sprintf("Created note #%s", msg.note.ID)
		} else {
			m.statusMsg = fmt.Sprintf("Updated note #%s", msg.note.ID)
		}
		m.view = viewDetail
		m.rawMode = false
		m.resizeComponents()
		m.refreshDetailContent()
		m.detailView.GotoTop()
		return m, nil

	case agentReplyMsg:
		m.agentLoading = false
		if msg.err != nil {
			m.errMsg = msg.err.Error()
			m.agentTranscript = append(m.agentTranscript, chatEntry{
				role: "error",
				text: msg.err.Error(),
			})
			m.refreshAgentTranscript(true)
			return m, nil
		}
		m.errMsg = ""
		m.agentHistory = msg.result.Messages
		meta := fmt.Sprintf("%d tool rounds", msg.result.RoundsUsed)
		if msg.result.HitRoundLimit {
			meta += " (limit reached)"
		}
		m.agentTranscript = append(m.agentTranscript, chatEntry{
			role: "assistant",
			text: msg.result.Reply,
			meta: meta,
		})
		m.refreshAgentTranscript(true)
		return m, nil

	case freeModelsLoadedMsg:
		m.modelsLoading = false
		m.modelsLoaded = true
		m.modelsFallback = msg.fallback
		m.allModels = append([]ai.ModelOption(nil), msg.models...)
		m.applyModelFilter(m.modelFilter.Value())
		m.selectActiveModelCursor()
		if msg.err != nil && msg.fallback {
			m.errMsg = ""
			m.statusMsg = fmt.Sprintf("Using fallback free models (%s)", msg.err.Error())
		} else if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else {
			m.errMsg = ""
			m.statusMsg = fmt.Sprintf("Loaded %d free models from OpenRouter", len(m.allModels))
		}
		return m, nil

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		switch m.view {
		case viewList:
			return m.updateList(msg)
		case viewDetail:
			return m.updateDetail(msg)
		case viewEditor:
			return m.updateEditor(msg)
		case viewAgent:
			return m.updateAgent(msg)
		case viewModelPicker:
			return m.updateModelPicker(msg)
		case viewRunPRD:
			return m.updateRunPRD(msg)
		}
	}

	return m, nil
}

func (m Model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.searching {
		switch msg.Type {
		case tea.KeyEsc:
			m.searching = false
			m.searchInput.Blur()
			m.searchInput.SetValue("")
			m.activeQuery = ""
			m.notes = append([]db.Note(nil), m.allNotes...)
			m.clampCursor()
			m.statusMsg = "Search cleared"
			return m, nil

		case tea.KeyEnter:
			query := strings.TrimSpace(m.searchInput.Value())
			m.searching = false
			m.searchInput.Blur()
			m.activeQuery = query
			if m.store == nil {
				m.applyLocalFilter(query)
				m.clampCursor()
				if query == "" {
					m.statusMsg = "Showing all notes"
				} else {
					m.errMsg = notConnected
				}
				return m, nil
			}
			m.loading = true
			m.errMsg = ""
			m.statusMsg = "Searching server..."
			return m, m.searchNotesCmd(query)
		}

		var cmd tea.Cmd
		m.searchInput, cmd = m.searchInput.Update(msg)
		q := m.searchInput.Value()
		m.activeQuery = q
		m.applyLocalFilter(q)
		m.clampCursor()
		return m, cmd
	}

	switch msg.String() {
	case "q":
		return m, tea.Quit

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
			m.ensureCursorVisible()
		}
		return m, nil

	case "down", "j":
		if m.cursor < len(m.notes)-1 {
			m.cursor++
			m.ensureCursorVisible()
		}
		return m, nil

	case "g":
		m.cursor = 0
		m.listOffset = 0
		return m, nil

	case "G":
		if len(m.notes) > 0 {
			m.cursor = len(m.notes) - 1
			m.ensureCursorVisible()
		}
		return m, nil

	case "/":
		m.searching = true
		m.searchInput.SetValue("")
		m.searchInput.Focus()
		m.activeQuery = ""
		m.notes = append([]db.Note(nil), m.allNotes...)
		m.clampCursor()
		m.statusMsg = ""
		return m, textinput.Blink

	case "esc":
		if m.activeQuery != "" {
			m.activeQuery = ""
			m.searchInput.SetValue("")
			m.notes = append([]db.Note(nil), m.allNotes...)
			m.clampCursor()
			m.statusMsg = "Search cleared"
		}
		return m, nil

	case "r":
		if m.store == nil {
			if m.connectErr != nil {
				m.errMsg = m.connectErr.Error()
			} else {
				m.errMsg = notConnected
			}
			return m, nil
		}
		m.loading = true
		m.errMsg = ""
		m.statusMsg = "Reloading notes..."
		return m, m.loadNotesCmd()

	case "enter":
		if len(m.notes) == 0 {
			return m, nil
		}
		selected := m.notes[m.cursor]
		if m.store != nil {
			m.loading = true
			m.errMsg = ""
			m.statusMsg = "Opening note..."
			return m, m.loadNoteCmd(selected.ID, false)
		}
		m.currentNote = selected
		m.rawMode = false
		m.view = viewDetail
		m.resizeComponents()
		m.refreshDetailContent()
		m.detailView.GotoTop()
		return m, nil

	case "n":
		if m.store == nil {
			m.errMsg = notConnected
			return m, nil
		}
		m.openEditor(true, db.Note{})
		return m, textinput.Blink

	case "a":
		m.openAgent()
		return m, textinput.Blink

	case "m":
		return m, m.openModelPicker(false)

	case "p":
		if len(m.notes) == 0 {
			return m, nil
		}
		selected := m.notes[m.cursor]
		if m.store != nil {
			m.loading = true
			m.errMsg = ""
			m.statusMsg = "Loading note for PRD run..."
			return m, m.loadNoteCmd(selected.ID, true)
		}
		return m, m.openRunPRD(selected)
	}

	return m, nil
}

func (m Model) updateDetail(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc, tea.KeyBackspace:
		m.view = viewList
		m.errMsg = ""
		return m, nil
	}

	switch msg.String() {
	case "r":
		m.rawMode = !m.rawMode
		m.refreshDetailContent()
		if m.rawMode {
			m.statusMsg = "Switched to raw Markdown"
		} else {
			m.statusMsg = "Switched to rendered Markdown"
		}
		return m, nil

	case "e":
		outPath, err := ExportNote(m.exportDir, m.currentNote)
		if err != nil {
			m.errMsg = err.Error()
		} else {
			m.errMsg = ""
			m.statusMsg = fmt.Sprintf("Exported to %s", outPath)
		}
		return m, nil

	case "i":
		if m.store == nil {
			m.errMsg = notConnected
			return m, nil
		}
		m.openEditor(false, m.currentNote)
		return m, textinput.Blink

	case "m":
		return m, m.openModelPicker(false)

	case "p":
		return m, m.openRunPRD(m.currentNote)

	case "a":
		m.openAgent()
		return m, textinput.Blink

	case "up", "k":
		m.detailView.ScrollUp(1)
		return m, nil

	case "down", "j":
		m.detailView.ScrollDown(1)
		return m, nil

	case "pgup", "u":
		m.detailView.HalfPageUp()
		return m, nil

	case "pgdown", "d":
		m.detailView.HalfPageDown()
		return m, nil

	case "g":
		m.detailView.GotoTop()
		return m, nil

	case "G":
		m.detailView.GotoBottom()
		return m, nil
	}

	var cmd tea.Cmd
	m.detailView, cmd = m.detailView.Update(msg)
	return m, cmd
}

func (m Model) updateEditor(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.view = m.previousView
		m.titleInput.Blur()
		m.contentEditor.Blur()
		m.errMsg = ""
		m.statusMsg = "Edit cancelled"
		return m, nil

	case tea.KeyTab:
		if m.editorFocus == 0 {
			m.editorFocus = 1
			m.titleInput.Blur()
			m.contentEditor.Focus()
		} else {
			m.editorFocus = 0
			m.contentEditor.Blur()
			m.titleInput.Focus()
		}
		return m, nil

	case tea.KeyCtrlS:
		if m.store == nil {
			m.errMsg = notConnected
			return m, nil
		}
		title := strings.TrimSpace(m.titleInput.Value())
		if title == "" {
			m.errMsg = "Title cannot be empty"
			return m, nil
		}
		content := m.contentEditor.Value()
		m.loading = true
		m.errMsg = ""
		m.statusMsg = "Saving note..."
		return m, m.saveNoteCmd(m.editorIsNew, m.editorNoteID, title, content)
	}

	var cmd tea.Cmd
	if m.editorFocus == 0 {
		m.titleInput, cmd = m.titleInput.Update(msg)
	} else {
		m.contentEditor, cmd = m.contentEditor.Update(msg)
	}
	return m, cmd
}

func (m Model) updateAgent(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.view = m.previousView
		m.agentInput.Blur()
		return m, nil

	case tea.KeyPgUp:
		m.agentViewport.HalfPageUp()
		return m, nil

	case tea.KeyPgDown:
		m.agentViewport.HalfPageDown()
		return m, nil

	case tea.KeyEnter:
		if m.agentLoading {
			return m, nil
		}
		prompt := strings.TrimSpace(m.agentInput.Value())
		if prompt == "" {
			return m, nil
		}
		if prompt == "/model" || prompt == "/models" {
			m.agentInput.SetValue("")
			return m, m.openModelPicker(false)
		}
		if m.agent == nil || !m.aiEnabled {
			m.errMsg = "OPENROUTER_API_KEY is not configured"
			return m, nil
		}
		m.agentInput.SetValue("")
		m.errMsg = ""
		m.agentLoading = true
		m.agentTranscript = append(m.agentTranscript, chatEntry{
			role: "user",
			text: prompt,
		})
		m.refreshAgentTranscript(true)
		return m, m.runAgentCmd(prompt)

	case tea.KeyCtrlK:
		return m, m.openModelPicker(false)
	}

	var cmd tea.Cmd
	m.agentInput, cmd = m.agentInput.Update(msg)
	return m, cmd
}

// View renders the active view.
func (m Model) View() string {
	switch m.view {
	case viewDetail:
		return m.renderDetailView()
	case viewEditor:
		return m.renderEditorView()
	case viewAgent:
		return m.renderAgentView()
	case viewModelPicker:
		return m.renderModelPickerView()
	case viewRunPRD:
		return m.renderRunPRDView()
	default:
		return m.renderListView()
	}
}

func (m Model) renderListView() string {
	var b strings.Builder

	headerRight := ""
	if m.loading {
		headerRight = loadingStyle.Render("loading...")
	} else if m.store != nil {
		headerRight = subtitleStyle.Render(fmt.Sprintf("%d notes", len(m.notes)))
	}
	headerLeft := titleStyle.Render("Neon Markdown Notes")
	if m.activeQuery != "" && !m.searching {
		headerLeft += subtitleStyle.Render(fmt.Sprintf("  filter: %q", m.activeQuery))
	}
	b.WriteString(headerBoxStyle.Width(m.width).Render(joinSpaceBetween(headerLeft, headerRight, m.width-2)))
	b.WriteString("\n")

	if m.searching {
		b.WriteString(focusedInputBoxStyle.Width(maxInt(20, m.width-2)).Render(m.searchInput.View()))
		b.WriteString("\n")
	}

	if m.errMsg != "" {
		b.WriteString(" " + errorBannerStyle.Render(m.errMsg))
		b.WriteString("\n")
	} else if m.statusMsg != "" {
		b.WriteString(" " + statusBannerStyle.Render(m.statusMsg))
		b.WriteString("\n")
	}

	listHeight := m.listVisibleRows()
	if len(m.notes) == 0 {
		msg := "No notes found."
		if m.loading {
			msg = "loading..."
		} else if m.store == nil && m.databaseURL == "" {
			msg = notConnected
		} else if m.activeQuery != "" {
			msg = fmt.Sprintf("No notes matching %q.", m.activeQuery)
		}
		b.WriteString("\n " + subtitleStyle.Render(msg) + "\n")
	} else {
		idW := 6
		timeW := 16
		titleW := m.width - idW - timeW - 8
		if titleW < 12 {
			titleW = 12
		}

		header := fmt.Sprintf("%-*s  %-*s  %-*s", idW, "ID", titleW, "TITLE", timeW, "UPDATED")
		b.WriteString(columnHeaderStyle.Width(m.width).Render(header))
		b.WriteString("\n")

		end := m.listOffset + listHeight
		if end > len(m.notes) {
			end = len(m.notes)
		}
		for i := m.listOffset; i < end; i++ {
			n := m.notes[i]
			row := fmt.Sprintf("%-*s  %-*s  %-*s",
				idW, truncateText(n.ID, idW),
				titleW, truncateText(n.Title, titleW),
				timeW, formatTime(n.UpdatedAt),
			)
			if i == m.cursor {
				b.WriteString(selectedRowStyle.Width(m.width).Render(row))
			} else {
				b.WriteString(normalRowStyle.Width(m.width).Render(row))
			}
			b.WriteString("\n")
		}
	}

	help := "↑/↓ j/k move · enter open · / search · r reload · n new · p run PRD · m model · a AI · q quit"
	if m.searching {
		help = "type to filter locally · enter server search · esc clear & close"
	}
	return padToFooter(b.String(), footerStyle.Width(m.width).Render(help), m.height)
}

func (m Model) renderDetailView() string {
	var b strings.Builder

	modeLabel := "RENDERED"
	if m.rawMode {
		modeLabel = "RAW"
	}
	title := titleStyle.Render(m.currentNote.Title)
	right := badgeStyle.Render(modeLabel)
	if m.loading {
		right = loadingStyle.Render("loading...") + "  " + right
	}
	meta := subtitleStyle.Render(fmt.Sprintf("ID: %s  ·  Updated: %s", m.currentNote.ID, formatTime(m.currentNote.UpdatedAt)))
	header := joinSpaceBetween(title, right, m.width-2) + "\n" + meta
	b.WriteString(headerBoxStyle.Width(m.width).Render(header))
	b.WriteString("\n")

	if m.errMsg != "" {
		b.WriteString(" " + errorBannerStyle.Render(m.errMsg) + "\n")
	} else if m.statusMsg != "" {
		b.WriteString(" " + statusBannerStyle.Render(m.statusMsg) + "\n")
	}

	b.WriteString(m.detailView.View())
	b.WriteString("\n")

	pct := int(m.detailView.ScrollPercent() * 100)
	help := fmt.Sprintf("↑/↓ j/k scroll (%d%%) · r raw · e export · i edit · p run PRD · m model · a AI · esc/bksp back", pct)
	return padToFooter(b.String(), footerStyle.Width(m.width).Render(help), m.height)
}

func (m Model) renderEditorView() string {
	var b strings.Builder

	heading := "New Note"
	if !m.editorIsNew {
		heading = fmt.Sprintf("Edit Note #%s", m.editorNoteID)
	}
	right := ""
	if m.loading {
		right = loadingStyle.Render("loading...")
	}
	b.WriteString(headerBoxStyle.Width(m.width).Render(joinSpaceBetween(titleStyle.Render(heading), right, m.width-2)))
	b.WriteString("\n")

	if m.errMsg != "" {
		b.WriteString(" " + errorBannerStyle.Render(m.errMsg) + "\n")
	}

	titleBox := inputBoxStyle
	contentBox := inputBoxStyle
	if m.editorFocus == 0 {
		titleBox = focusedInputBoxStyle
	} else {
		contentBox = focusedInputBoxStyle
	}

	boxWidth := maxInt(24, m.width-2)
	b.WriteString(titleBox.Width(boxWidth).Render(m.titleInput.View()))
	b.WriteString("\n")
	b.WriteString(contentBox.Width(boxWidth).Render(m.contentEditor.View()))
	b.WriteString("\n")

	help := "tab switch field · ctrl+s save · esc cancel"
	return padToFooter(b.String(), footerStyle.Width(m.width).Render(help), m.height)
}

func (m Model) renderAgentView() string {
	var b strings.Builder

	modelLabel := m.aiModel
	if modelLabel == "" {
		modelLabel = "unconfigured"
	}
	right := subtitleStyle.Render(modelLabel)
	if m.agentLoading {
		right = loadingStyle.Render("loading...") + "  " + right
	}
	b.WriteString(headerBoxStyle.Width(m.width).Render(joinSpaceBetween(titleStyle.Render("AI Agent"), right, m.width-2)))
	b.WriteString("\n")

	if !m.aiEnabled {
		b.WriteString(" " + errorBannerStyle.Render("OPENROUTER_API_KEY is not set — set it in .env to enable the AI agent.") + "\n")
	} else if m.errMsg != "" {
		b.WriteString(" " + errorBannerStyle.Render(m.errMsg) + "\n")
	} else if m.statusMsg != "" {
		b.WriteString(" " + statusBannerStyle.Render(m.statusMsg) + "\n")
	}

	b.WriteString(m.agentViewport.View())
	b.WriteString("\n")

	boxWidth := maxInt(24, m.width-2)
	b.WriteString(focusedInputBoxStyle.Width(boxWidth).Render(m.agentInput.View()))
	b.WriteString("\n")

	help := "enter send · ctrl+k or /model choose free model · pgup/pgdown scroll · esc back"
	return padToFooter(b.String(), footerStyle.Width(m.width).Render(help), m.height)
}

func (m *Model) openEditor(isNew bool, note db.Note) {
	m.previousView = m.view
	m.view = viewEditor
	m.editorIsNew = isNew
	m.editorNoteID = note.ID
	m.editorFocus = 0
	m.errMsg = ""
	m.statusMsg = ""

	m.titleInput.SetValue(note.Title)
	m.titleInput.Focus()
	m.contentEditor.SetValue(note.Content)
	m.contentEditor.Blur()
	m.resizeComponents()
}

func (m *Model) openAgent() {
	m.previousView = m.view
	m.view = viewAgent
	m.errMsg = ""
	m.agentInput.Focus()
	m.resizeComponents()
	if len(m.agentTranscript) == 0 {
		m.agentViewport.SetContent(subtitleStyle.Render("Ask the agent to inspect, edit, or run checks in the workspace."))
	} else {
		m.refreshAgentTranscript(true)
	}
}

func (m *Model) resizeComponents() {
	w := maxInt(40, m.width)
	h := maxInt(16, m.height)

	m.searchInput.Width = maxInt(20, w-8)
	m.titleInput.Width = maxInt(20, w-14)
	m.contentEditor.SetWidth(maxInt(24, w-6))
	m.contentEditor.SetHeight(maxInt(6, h-11))
	m.agentInput.Width = maxInt(20, w-12)
	m.modelFilter.Width = maxInt(20, w-14)
	m.prdExtraInput.Width = maxInt(20, w-18)

	m.detailView.Width = maxInt(20, w-2)
	m.detailView.Height = maxInt(5, h-6)

	m.agentViewport.Width = maxInt(20, w-2)
	m.agentViewport.Height = maxInt(5, h-8)
}

func (m *Model) openRunPRD(note db.Note) tea.Cmd {
	if m.view != viewRunPRD && m.view != viewModelPicker {
		m.prdReturnTo = m.view
	}
	m.view = viewRunPRD
	m.prdNote = note
	m.prdSaveToFile = false
	m.prdExtraInput.SetValue("")
	m.prdExtraInput.Focus()
	m.errMsg = ""
	m.statusMsg = ""
	m.resizeComponents()
	return textinput.Blink
}

func (m Model) updateRunPRD(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.view = m.prdReturnTo
		m.prdExtraInput.Blur()
		m.errMsg = ""
		m.statusMsg = "PRD run cancelled"
		return m, nil

	case tea.KeyTab:
		m.prdSaveToFile = !m.prdSaveToFile
		return m, nil

	case tea.KeyCtrlK:
		return m, m.openModelPicker(false)

	case tea.KeyEnter:
		if m.agentLoading {
			return m, nil
		}
		if m.agent == nil || !m.aiEnabled {
			m.errMsg = "OPENROUTER_API_KEY is not configured — set it in .env to run a PRD"
			return m, nil
		}

		savedPath := ""
		if m.prdSaveToFile {
			p, err := WritePRDFile(m.exportDir, m.prdNote)
			if err != nil {
				m.errMsg = err.Error()
				return m, nil
			}
			savedPath = p
		}

		extra := strings.TrimSpace(m.prdExtraInput.Value())
		prompt := BuildPRDPrompt(m.prdNote, extra, m.prdSaveToFile)

		label := fmt.Sprintf("Run PRD from DB note #%s: %s", m.prdNote.ID, m.prdNote.Title)
		if extra != "" {
			label += "\nInstructions: " + extra
		}
		if savedPath != "" {
			label += "\nSaved to: " + savedPath
		}

		m.prdExtraInput.Blur()
		m.previousView = m.prdReturnTo
		m.view = viewAgent
		m.agentInput.Focus()
		m.agentHistory = nil
		m.agentTranscript = []chatEntry{
			{role: "user", text: label},
		}
		m.agentLoading = true
		m.errMsg = ""
		if savedPath != "" {
			m.statusMsg = fmt.Sprintf("Saved %s and running PRD...", savedPath)
		} else {
			m.statusMsg = fmt.Sprintf("Running PRD #%s with %s...", m.prdNote.ID, m.aiModel)
		}
		m.resizeComponents()
		m.refreshAgentTranscript(true)
		return m, m.runAgentCmd(prompt)
	}

	var cmd tea.Cmd
	m.prdExtraInput, cmd = m.prdExtraInput.Update(msg)
	return m, cmd
}

func (m Model) renderRunPRDView() string {
	var b strings.Builder

	modelLabel := m.aiModel
	if modelLabel == "" {
		modelLabel = "unconfigured"
	}
	right := subtitleStyle.Render(modelLabel)
	b.WriteString(headerBoxStyle.Width(m.width).Render(joinSpaceBetween(titleStyle.Render("Run PRD from Database Note"), right, m.width-2)))
	b.WriteString("\n")

	if !m.aiEnabled {
		b.WriteString(" " + errorBannerStyle.Render("OPENROUTER_API_KEY is not set — set it in .env to run a PRD.") + "\n")
	} else if m.errMsg != "" {
		b.WriteString(" " + errorBannerStyle.Render(m.errMsg) + "\n")
	}

	lines := 0
	if m.prdNote.Content != "" {
		lines = strings.Count(m.prdNote.Content, "\n") + 1
	}
	meta := fmt.Sprintf(" Note #%s: %s  (%d lines, %d chars, updated %s)",
		m.prdNote.ID, m.prdNote.Title, lines, len([]rune(m.prdNote.Content)), formatTime(m.prdNote.UpdatedAt))
	b.WriteString(columnHeaderStyle.Width(m.width).Render(meta))
	b.WriteString("\n")

	check := "[ ]"
	saveNote := "run directly from database note (existing PRD.md untouched)"
	if m.prdSaveToFile {
		check = "[x]"
		saveNote = fmt.Sprintf("also save note content to %s", filepath.Join(m.exportDir, "PRD.md"))
	}
	b.WriteString(" " + selectedRowStyle.Render(check+" Save to workspace PRD.md") + "  " + subtitleStyle.Render(saveNote))
	b.WriteString("\n\n")

	preview := previewLines(m.prdNote.Content, maxInt(3, m.height-14), maxInt(30, m.width-4))
	b.WriteString(inputBoxStyle.Width(maxInt(24, m.width-2)).Render(preview))
	b.WriteString("\n")

	b.WriteString(focusedInputBoxStyle.Width(maxInt(24, m.width-2)).Render(m.prdExtraInput.View()))
	b.WriteString("\n")

	help := "enter run PRD · tab toggle save PRD.md · ctrl+k choose free model · esc cancel"
	return padToFooter(b.String(), footerStyle.Width(m.width).Render(help), m.height)
}

func previewLines(content string, maxLines, maxWidth int) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return subtitleStyle.Render("(empty note)")
	}
	raw := strings.Split(trimmed, "\n")
	limit := len(raw)
	truncated := false
	if limit > maxLines {
		limit = maxLines
		truncated = true
	}
	out := make([]string, 0, limit+1)
	for i := 0; i < limit; i++ {
		out = append(out, truncateText(raw[i], maxWidth))
	}
	if truncated {
		out = append(out, subtitleStyle.Render(fmt.Sprintf("... (%d more lines)", len(raw)-limit)))
	}
	return strings.Join(out, "\n")
}

func (m *Model) openModelPicker(forceRefresh bool) tea.Cmd {
	if m.view != viewModelPicker {
		m.modelReturnTo = m.view
	}
	m.view = viewModelPicker
	m.modelFilter.SetValue("")
	m.modelFilter.Focus()
	m.errMsg = ""
	m.resizeComponents()

	if m.modelsLoaded && !forceRefresh {
		m.applyModelFilter("")
		m.selectActiveModelCursor()
		return textinput.Blink
	}

	m.modelsLoading = true
	m.statusMsg = "Fetching free models from OpenRouter..."
	return tea.Batch(textinput.Blink, m.loadFreeModelsCmd())
}

func (m Model) updateModelPicker(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.view = m.modelReturnTo
		m.modelFilter.Blur()
		switch m.view {
		case viewAgent:
			m.agentInput.Focus()
		case viewRunPRD:
			m.prdExtraInput.Focus()
		}
		return m, nil

	case tea.KeyUp:
		if m.modelCursor > 0 {
			m.modelCursor--
			m.ensureModelCursorVisible()
		}
		return m, nil

	case tea.KeyDown:
		if m.modelCursor < len(m.filteredModels)-1 {
			m.modelCursor++
			m.ensureModelCursorVisible()
		}
		return m, nil

	case tea.KeyCtrlR:
		m.modelsLoading = true
		m.errMsg = ""
		m.statusMsg = "Refreshing free models..."
		return m, m.loadFreeModelsCmd()

	case tea.KeyEnter:
		if len(m.filteredModels) == 0 {
			return m, nil
		}
		chosen := m.filteredModels[m.modelCursor]
		m.aiModel = chosen.ID
		if m.agent != nil {
			m.agent.SetModel(chosen.ID)
		}
		m.statusMsg = fmt.Sprintf("Model switched to %s", chosen.ID)
		m.errMsg = ""
		m.modelFilter.Blur()
		m.view = m.modelReturnTo
		switch m.view {
		case viewAgent:
			m.agentInput.Focus()
		case viewRunPRD:
			m.prdExtraInput.Focus()
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.modelFilter, cmd = m.modelFilter.Update(msg)
	m.applyModelFilter(m.modelFilter.Value())
	m.clampModelCursor()
	return m, cmd
}

func (m Model) renderModelPickerView() string {
	var b strings.Builder

	right := badgeStyle.Render("FREE ONLY")
	if m.modelsLoading {
		right = loadingStyle.Render("loading...") + "  " + right
	} else if m.modelsFallback {
		right = subtitleStyle.Render("fallback list") + "  " + right
	} else if len(m.allModels) > 0 {
		right = subtitleStyle.Render(fmt.Sprintf("%d free", len(m.filteredModels))) + "  " + right
	}
	b.WriteString(headerBoxStyle.Width(m.width).Render(joinSpaceBetween(titleStyle.Render("Choose OpenRouter Model"), right, m.width-2)))
	b.WriteString("\n")

	b.WriteString(focusedInputBoxStyle.Width(maxInt(24, m.width-2)).Render(m.modelFilter.View()))
	b.WriteString("\n")

	if m.errMsg != "" {
		b.WriteString(" " + errorBannerStyle.Render(m.errMsg) + "\n")
	} else if m.statusMsg != "" {
		b.WriteString(" " + statusBannerStyle.Render(m.statusMsg) + "\n")
	}

	rowsVisible := m.modelVisibleRows()
	if len(m.filteredModels) == 0 {
		msg := "No matching free models."
		if m.modelsLoading {
			msg = "loading..."
		}
		b.WriteString("\n " + subtitleStyle.Render(msg) + "\n")
	} else {
		ctxW := 7
		activeW := 8
		idW := (m.width - ctxW - activeW - 10) / 2
		if idW < 24 {
			idW = 24
		}
		nameW := m.width - idW - ctxW - activeW - 10
		if nameW < 10 {
			nameW = 10
		}

		header := fmt.Sprintf("%-*s  %-*s  %-*s  %-*s", idW, "MODEL ID", nameW, "NAME", ctxW, "CTX", activeW, "STATUS")
		b.WriteString(columnHeaderStyle.Width(m.width).Render(header))
		b.WriteString("\n")

		end := m.modelOffset + rowsVisible
		if end > len(m.filteredModels) {
			end = len(m.filteredModels)
		}
		for i := m.modelOffset; i < end; i++ {
			opt := m.filteredModels[i]
			status := "FREE"
			if opt.ID == m.aiModel {
				status = "* ACTIVE"
			}
			row := fmt.Sprintf("%-*s  %-*s  %-*s  %-*s",
				idW, truncateText(opt.ID, idW),
				nameW, truncateText(opt.Name, nameW),
				ctxW, formatContextLength(opt.ContextLength),
				activeW, status,
			)
			if i == m.modelCursor {
				b.WriteString(selectedRowStyle.Width(m.width).Render(row))
			} else {
				b.WriteString(normalRowStyle.Width(m.width).Render(row))
			}
			b.WriteString("\n")
		}
	}

	help := "type to filter · ↑/↓ move · enter select · ctrl+r refresh · esc cancel"
	return padToFooter(b.String(), footerStyle.Width(m.width).Render(help), m.height)
}

func (m *Model) applyModelFilter(query string) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		m.filteredModels = append([]ai.ModelOption(nil), m.allModels...)
		return
	}
	filtered := make([]ai.ModelOption, 0, len(m.allModels))
	for _, opt := range m.allModels {
		if strings.Contains(strings.ToLower(opt.ID), q) ||
			strings.Contains(strings.ToLower(opt.Name), q) {
			filtered = append(filtered, opt)
		}
	}
	m.filteredModels = filtered
}

func (m *Model) selectActiveModelCursor() {
	m.modelCursor = 0
	for i, opt := range m.filteredModels {
		if opt.ID == m.aiModel {
			m.modelCursor = i
			break
		}
	}
	m.clampModelCursor()
}

func (m *Model) modelVisibleRows() int {
	reserved := 9
	if m.errMsg != "" || m.statusMsg != "" {
		reserved++
	}
	return maxInt(3, m.height-reserved)
}

func (m *Model) clampModelCursor() {
	if len(m.filteredModels) == 0 {
		m.modelCursor = 0
		m.modelOffset = 0
		return
	}
	if m.modelCursor >= len(m.filteredModels) {
		m.modelCursor = len(m.filteredModels) - 1
	}
	if m.modelCursor < 0 {
		m.modelCursor = 0
	}
	m.ensureModelCursorVisible()
}

func (m *Model) ensureModelCursorVisible() {
	visible := m.modelVisibleRows()
	if m.modelCursor < m.modelOffset {
		m.modelOffset = m.modelCursor
	}
	if m.modelCursor >= m.modelOffset+visible {
		m.modelOffset = m.modelCursor - visible + 1
	}
	if m.modelOffset < 0 {
		m.modelOffset = 0
	}
}

func (m Model) loadFreeModelsCmd() tea.Cmd {
	lister := m.modelLister
	return func() tea.Msg {
		if lister == nil {
			fallback := append([]ai.ModelOption(nil), ai.DefaultFreeModels...)
			return freeModelsLoadedMsg{models: fallback, fallback: true}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		models, err := lister.ListFreeModels(ctx)
		if err != nil {
			fallback := append([]ai.ModelOption(nil), ai.DefaultFreeModels...)
			return freeModelsLoadedMsg{models: fallback, fallback: true, err: err}
		}
		return freeModelsLoadedMsg{models: models, fallback: false}
	}
}

func formatContextLength(n int) string {
	if n <= 0 {
		return "auto"
	}
	if n >= 1000 {
		return fmt.Sprintf("%dk", n/1000)
	}
	return fmt.Sprintf("%d", n)
}

func (m *Model) refreshDetailContent() {
	if m.rawMode {
		m.detailView.SetContent(m.currentNote.Content)
		return
	}
	wrapWidth := maxInt(24, m.detailView.Width-2)
	rendered, err := renderMarkdown(m.currentNote.Content, wrapWidth)
	if err != nil {
		m.detailView.SetContent(m.currentNote.Content)
		return
	}
	m.detailView.SetContent(rendered)
}

func (m *Model) refreshAgentTranscript(gotoBottom bool) {
	var b strings.Builder
	wrapWidth := maxInt(24, m.agentViewport.Width-2)
	for i, entry := range m.agentTranscript {
		if i > 0 {
			b.WriteString("\n\n")
		}
		switch entry.role {
		case "user":
			b.WriteString(agentUserStyle.Render("You: ") + entry.text)
		case "assistant":
			header := badgeStyle.Render("Agent")
			if entry.meta != "" {
				header += " " + agentMetaStyle.Render("("+entry.meta+")")
			}
			body := entry.text
			if rendered, err := renderMarkdown(entry.text, wrapWidth); err == nil {
				body = strings.TrimSpace(rendered)
			}
			b.WriteString(header + "\n" + agentAssistantStyle.Render(body))
		case "error":
			b.WriteString(errorBannerStyle.Render("Error: " + entry.text))
		}
	}
	m.agentViewport.SetContent(b.String())
	if gotoBottom {
		m.agentViewport.GotoBottom()
	}
}

func (m *Model) applyLocalFilter(query string) {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		m.notes = append([]db.Note(nil), m.allNotes...)
		return
	}
	filtered := make([]db.Note, 0, len(m.allNotes))
	for _, n := range m.allNotes {
		if strings.Contains(strings.ToLower(n.Title), q) ||
			strings.Contains(strings.ToLower(n.Content), q) {
			filtered = append(filtered, n)
		}
	}
	m.notes = filtered
}

func (m *Model) upsertNote(note db.Note) {
	updated := false
	for i := range m.allNotes {
		if m.allNotes[i].ID == note.ID {
			m.allNotes[i] = note
			updated = true
			break
		}
	}
	if !updated {
		m.allNotes = append([]db.Note{note}, m.allNotes...)
	}
	m.applyLocalFilter(m.activeQuery)
	m.clampCursor()
}

func (m *Model) listVisibleRows() int {
	reserved := 6
	if m.searching {
		reserved += 3
	}
	if m.errMsg != "" || m.statusMsg != "" {
		reserved++
	}
	return maxInt(3, m.height-reserved)
}

func (m *Model) clampCursor() {
	if len(m.notes) == 0 {
		m.cursor = 0
		m.listOffset = 0
		return
	}
	if m.cursor >= len(m.notes) {
		m.cursor = len(m.notes) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.ensureCursorVisible()
}

func (m *Model) ensureCursorVisible() {
	visible := m.listVisibleRows()
	if m.cursor < m.listOffset {
		m.listOffset = m.cursor
	}
	if m.cursor >= m.listOffset+visible {
		m.listOffset = m.cursor - visible + 1
	}
	if m.listOffset < 0 {
		m.listOffset = 0
	}
}

func (m Model) loadNotesCmd() tea.Cmd {
	store := m.store
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		notes, err := store.List(ctx)
		return notesLoadedMsg{notes: notes, err: err}
	}
}

func (m Model) searchNotesCmd(query string) tea.Cmd {
	store := m.store
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		notes, err := store.Search(ctx, query)
		return notesLoadedMsg{
			notes:       notes,
			err:         err,
			fromSearch:  true,
			searchQuery: query,
		}
	}
}

func (m Model) loadNoteCmd(id string, runPRD bool) tea.Cmd {
	store := m.store
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		note, err := store.Get(ctx, id)
		return noteLoadedMsg{note: note, err: err, runPRD: runPRD}
	}
}

func (m Model) saveNoteCmd(isNew bool, id, title, content string) tea.Cmd {
	store := m.store
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var (
			note db.Note
			err  error
		)
		if isNew {
			note, err = store.Create(ctx, title, content)
		} else {
			note, err = store.Update(ctx, id, title, content)
		}
		return noteSavedMsg{note: note, created: isNew, err: err}
	}
}

func (m Model) runAgentCmd(prompt string) tea.Cmd {
	agent := m.agent
	history := append([]ai.Message(nil), m.agentHistory...)
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		res, err := agent.Run(ctx, history, prompt)
		return agentReplyMsg{result: res, err: err}
	}
}

func renderMarkdown(content string, wrapWidth int) (string, error) {
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(wrapWidth),
	)
	if err != nil {
		return "", err
	}
	return renderer.Render(content)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}

func truncateText(s string, maxLen int) string {
	runes := []rune(s)
	if maxLen <= 0 {
		return ""
	}
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-1]) + "…"
}

func joinSpaceBetween(left, right string, width int) string {
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 2 {
		return left + "  " + right
	}
	return left + strings.Repeat(" ", gap) + right
}

func padToFooter(body, footer string, totalHeight int) string {
	bodyLines := strings.Count(body, "\n")
	footerLines := strings.Count(footer, "\n") + 1
	pad := totalHeight - bodyLines - footerLines
	if pad > 0 {
		body += strings.Repeat("\n", pad)
	}
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return body + footer
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
