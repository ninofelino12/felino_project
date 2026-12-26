package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	var body string
	switch m.state {
	case stateList:
		body = m.viewList()
	case stateDetail:
		body = m.viewDetail()
	}

	status := m.status
	if m.lastErr != nil {
		status = styleErr.Render(m.lastErr.Error())
	}
	if m.loading {
		status = "loading..."
	}

	header := styleTitle.Render("Neon Markdown Notes")
	footer := styleStatus.Render(status)
	out := lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	return out
}

func (m Model) viewList() string {
	var b strings.Builder
	b.WriteString(styleHeader.Render(fmt.Sprintf("Documents (%d)", len(m.filtered))) + "\n")
	if m.loading {
		b.WriteString("Loading...\n")
		return boxStyle(m).Render(b.String())
	}
	if len(m.filtered) == 0 {
		b.WriteString("No documents found.\n")
		if m.searching {
			b.WriteString("\n" + m.searchInput.View())
		}
		return boxStyle(m).Render(b.String())
	}

	visible := m.height - 12
	if visible < 5 {
		visible = 5
	}
	start := 0
	if m.cursor >= visible {
		start = m.cursor - visible + 1
	}
	end := start + visible
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	for i := start; i < end; i++ {
		d := m.filtered[i]
		title := d.Title
		if len(title) > 60 {
			title = title[:57] + "..."
		}
		line := fmt.Sprintf("%-4d %-62s %s", d.ID, title, d.UpdatedAt.Format(time.RFC3339))
		if i == m.cursor {
			line = "> " + line
		} else {
			line = "  " + line
		}
		b.WriteString(line + "\n")
	}

	if m.searching {
		b.WriteString("\nSearch: " + m.searchInput.View())
	} else {
		b.WriteString("\nKeys: ↑/↓ select  Enter open  / search  r refresh  e export  q quit  ? help")
	}
	return boxStyle(m).Render(b.String())
}

func (m Model) viewDetail() string {
	var b strings.Builder
	b.WriteString(styleHeader.Render(m.detailDoc.Title) + "\n")
	b.WriteString(styleMuted.Render(fmt.Sprintf("id=%d  updated=%s", m.detailDoc.ID, m.detailDoc.UpdatedAt.Format(time.RFC3339))) + "\n\n")
	b.WriteString(m.detailViewport.View() + "\n")
	mode := "rendered"
	if m.detailRaw {
		mode = "raw"
	}
	b.WriteString(styleMuted.Render(fmt.Sprintf("mode=%s (r toggle)  e export  Esc back  q quit", mode)))
	return boxStyle(m).Render(b.String())
}

var _ = tea.KeyMsg{}
var _ = lipgloss.NewStyle