package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	var body string
	switch m.state {
	case stateConnect:
		body = m.viewConnect()
	case stateTables:
		body = m.viewTables()
	case stateRows:
		body = m.viewRows()
	case stateDetail:
		body = m.viewDetail()
	case stateQuery:
		body = m.viewQuery()
	case stateExport:
		body = m.viewExport()
	case stateChat:
		body = m.viewChat()
	case stateModelPick:
		body = m.viewModelPick()
	}

	status := m.status
	if m.lastErr != nil {
		status = styleErr.Render(m.lastErr.Error())
	}
	if m.rowsLoad || m.tablesLoad || m.queryLoad || m.exportLoad {
		status = "loading..."
	}

	header := styleTitle.Render("Neon TUI Explorer")
	footer := styleStatus.Render(status)

	out := lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
	if m.showHelp {
		out = out + "\n" + m.helpText()
	}
	return out
}

func (m Model) viewConnect() string {
	var b strings.Builder
	b.WriteString("Connect to Neon (PostgreSQL)\n\n")
	b.WriteString(m.connectInput.View())
	b.WriteString("\n\nPress Enter to connect, Esc to quit.")
	if m.lastErr != nil {
		b.WriteString("\n" + styleErr.Render(m.lastErr.Error()))
	}
	return boxStyle(m).Render(b.String())
}

func (m Model) viewTables() string {
	var b strings.Builder
	b.WriteString(styleHeader.Render("Tables") + "\n")
	if m.tablesLoad {
		b.WriteString("Loading tables...\n")
		return boxStyle(m).Render(b.String())
	}
	if len(m.tables) == 0 {
		b.WriteString("No tables found.\n")
		return boxStyle(m).Render(b.String())
	}
	// group by schema
	start := 0
	end := len(m.tables)
	visible := m.height - 10
	if visible < 5 {
		visible = 5
	}
	if m.tableCursor >= visible {
		start = m.tableCursor - visible + 1
	}
	if start+visible < end {
		end = start + visible
	}
	currentSchema := ""
	if start > 0 {
		currentSchema = m.tables[start-1].Schema
	}
	for i := start; i < end; i++ {
		t := m.tables[i]
		if t.Schema != currentSchema {
			b.WriteString(styleSchemaHeader.Render(t.Schema) + "\n")
			currentSchema = t.Schema
		}
		line := fmt.Sprintf("%-30s %12d", t.Name, t.RowCount)
		if t.CountErr != nil {
			line = fmt.Sprintf("%-30s %12s", t.Name, "err")
		}
		if i == m.tableCursor {
			line = "> " + line
		} else {
			line = "  " + line
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\nKeys: ↑/↓ select, Enter open, r refresh, / query, e export, a AI, ? help, q quit")
	return boxStyle(m).Render(b.String())
}

func (m Model) viewRows() string {
	var b strings.Builder
	b.WriteString(styleHeader.Render(fmt.Sprintf("%s.%s", m.currentSchema, m.currentTable)) + "\n")
	if m.rowsLoad {
		b.WriteString("Loading rows...\n")
		return boxStyle(m).Render(b.String())
	}
	b.WriteString(m.tableModel.View() + "\n")
	b.WriteString(fmt.Sprintf("Page %d | %d rows total\n", m.page+1, m.totalRows))
	b.WriteString("Keys: ↑/↓ select, Enter detail, n next, p prev, r refresh, esc back, / query, e export, a AI, ? help")
	return boxStyle(m).Render(b.String())
}

func (m Model) viewDetail() string {
	var b strings.Builder
	b.WriteString(styleHeader.Render("Row Detail") + "\n")
	b.WriteString(m.detailViewport.View() + "\n")
	b.WriteString("Keys: ↑/↓ scroll, Esc back")
	return boxStyle(m).Render(b.String())
}

func (m Model) viewQuery() string {
	var b strings.Builder
	b.WriteString(styleHeader.Render("SQL Query") + "\n")
	b.WriteString(m.queryArea.View() + "\n")
	if m.lastQuery != "" {
		b.WriteString(styleSQL.Render("SQL: "+m.lastQuery) + "\n")
	}
	if m.queryLoad {
		b.WriteString("Running...\n")
	} else if m.queryErr != "" {
		b.WriteString(styleErr.Render(m.queryErr) + "\n")
	} else if len(m.queryCols) > 0 {
		b.WriteString(m.queryTable.View() + "\n")
		b.WriteString(fmt.Sprintf("Rows: %d (affected %d)\n", len(m.queryRows), m.queryAffected))
	}
	b.WriteString("Keys: Ctrl+R run, Esc back, ? help")
	return boxStyle(m).Render(b.String())
}

func (m Model) viewExport() string {
	var b strings.Builder
	format := "CSV"
	if m.exportFormat == 1 {
		format = "JSON"
	}
	b.WriteString(styleHeader.Render("Export") + "\n")
	b.WriteString(fmt.Sprintf("Target: %s\n", m.exportTarget))
	b.WriteString(fmt.Sprintf("Format: %s (Tab to toggle)\n", format))
	b.WriteString("Path:\n")
	b.WriteString(m.exportPath.View() + "\n\n")
	if m.exportLoad {
		b.WriteString("Exporting...\n")
	} else if m.exportMsg != "" {
		b.WriteString(m.exportMsg + "\n")
	}
	b.WriteString("Keys: Enter export, Esc cancel")
	return boxStyle(m).Render(b.String())
}

func (m Model) helpText() string {
	return boxStyle(m).Render(
		"Help:\n" +
			"Tables: ↑/↓ select, Enter open, r refresh, / query, e export, a AI chat, q quit\n" +
			"Rows: ↑/↓ select, Enter detail, n next page, p prev page, r refresh, esc back\n" +
			"Query: type SQL, Ctrl+R run, Esc back\n" +
			"Export: Tab toggle format, Enter export, Esc cancel\n" +
			"Detail: ↑/↓ scroll, Esc back",
	)
}

// ensure tea import used
var _ = tea.KeyMsg{}
var _ = lipgloss.NewStyle
