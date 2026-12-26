package tui

import (
	"os"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"

	"neon-markdown/internal/db"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.detailViewport.Width = m.width - 6
		m.detailViewport.Height = m.height - 8
		if m.state == stateDetail {
			m = m.renderDetail()
		}
		return m, nil

	case connectMsg:
		if msg.err != nil {
			m.lastErr = msg.err
			m.loading = false
			return m, nil
		}
		m.pool = msg.pool
		m.store = db.New(msg.pool)
		m.loading = true
		return m, listCmd(m.store, "")

	case listMsg:
		m.loading = false
		if msg.err != nil {
			m.lastErr = msg.err
			return m, nil
		}
		m.docs = msg.docs
		m.filtered = msg.docs
		if m.cursor >= len(m.filtered) {
			m.cursor = 0
		}
		m.lastErr = nil
		return m, nil

	case detailMsg:
		m.loading = false
		if msg.err != nil {
			m.lastErr = msg.err
			return m, nil
		}
		m.detailDoc = msg.doc
		m.detailRaw = false
		m = m.renderDetail()
		m.state = stateDetail
		m.lastErr = nil
		return m, nil

	case tea.KeyMsg:
		if m.searching {
			return m.handleSearchKey(msg)
		}
		switch m.state {
		case stateList:
			return m.handleListKey(msg)
		case stateDetail:
			return m.handleDetailKey(msg)
		}
	}
	return m, nil
}

func (m Model) handleListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.filtered)-1 {
			m.cursor++
		}
	case "enter":
		if len(m.filtered) == 0 {
			return m, nil
		}
		m.loading = true
		return m, detailCmd(m.store, m.filtered[m.cursor].ID)
	case "/":
		m.searching = true
		m.searchInput.Focus()
		m.searchInput.SetValue("")
		return m, textinput.Blink
	case "r":
		m.loading = true
		q := ""
		if m.searching {
			q = m.searchInput.Value()
		}
		return m, listCmd(m.store, q)
	case "?":
		m.status = "↑/↓ select  Enter open  / search  r refresh  e export  q quit"
	}
	return m, nil
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.searching = false
		m.searchInput.Blur()
		m.filtered = m.docs
		m.cursor = 0
		return m, nil
	case "enter":
		m.searching = false
		m.searchInput.Blur()
		q := m.searchInput.Value()
		m.loading = true
		return m, listCmd(m.store, q)
	}
	var cmd tea.Cmd
	m.searchInput, cmd = m.searchInput.Update(msg)
	// live filter locally
	q := strings.ToLower(m.searchInput.Value())
	if q == "" {
		m.filtered = m.docs
	} else {
		var out []db.Doc
		for _, d := range m.docs {
			if strings.Contains(strings.ToLower(d.Title), q) ||
				strings.Contains(strings.ToLower(d.Content), q) {
				out = append(out, d)
			}
		}
		m.filtered = out
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = 0
	}
	return m, cmd
}

func (m Model) handleDetailKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "esc", "backspace":
		m.state = stateList
		m.detailDoc = db.Doc{}
		return m, nil
	case "r":
		m.detailRaw = !m.detailRaw
		m = m.renderDetail()
		return m, nil
	case "e":
		// export current doc to a file named after its title
		path := sanitizeFilename(m.detailDoc.Title) + ".md"
		if err := writeFile(path, m.detailDoc.Content); err != nil {
			m.lastErr = err
		} else {
			m.status = "exported to " + path
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.detailViewport, cmd = m.detailViewport.Update(msg)
	return m, cmd
}

func (m Model) renderDetail() Model {
	width := m.detailViewport.Width
	if width < 20 {
		width = 80
	}
	if m.detailRaw {
		m.detailSource = m.detailDoc.Content
	} else {
		r, err := glamour.NewTermRenderer(glamour.WithAutoStyle(), glamour.WithWordWrap(width))
		if err != nil {
			m.detailSource = m.detailDoc.Content
		} else {
			out, err := r.Render(m.detailDoc.Content)
			if err != nil {
				m.detailSource = m.detailDoc.Content
			} else {
				m.detailSource = out
			}
		}
	}
	m.detailViewport.SetContent(m.detailSource)
	m.detailViewport.GotoTop()
	return m
}

func sanitizeFilename(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		s = "note"
	}
	// remove path separators and control chars
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			b.WriteRune('_')
		default:
			if r < 0x20 {
				b.WriteRune('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	res := strings.TrimSpace(b.String())
	if res == "" {
		res = "note"
	}
	// strip trailing .md duplication later handled by caller adding .md; remove existing
	res = strings.TrimSuffix(res, ".md")
	return res
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}