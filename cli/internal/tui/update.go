package tui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"

	"neon-tui/internal/ai"
	"neon-tui/internal/db"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resize()
		return m, nil

	case connectMsg:
		if msg.err != nil {
			m.lastErr = msg.err
			m.status = "connect failed"
			m.state = stateConnect
			m.connectInput.Focus()
			return m, textinput.Blink
		}
		m.pool = msg.pool
		m.explorer = db.New(m.pool)
		m.state = stateTables
		m.tablesLoad = true
		m.status = "connected"
		return m, loadTablesCmd(m.explorer)

	case tablesMsg:
		m.tablesLoad = false
		if msg.err != nil {
			m.lastErr = msg.err
			m.status = "load tables failed"
			return m, nil
		}
		m.tables = msg.tables
		m.tableCursor = 0
		m.status = fmt.Sprintf("loaded %d tables", len(m.tables))
		return m, nil

	case rowsMsg:
		m.rowsLoad = false
		if msg.err != nil {
			m.lastErr = msg.err
			m.status = "load rows failed"
			return m, nil
		}
		m.columns = msg.cols
		m.rawRows = msg.rows
		m.totalRows = msg.total
		m.refreshTableModel()
		m.status = fmt.Sprintf("rows %d-%d of %d", m.page*m.pageSize+1, m.page*m.pageSize+len(m.rawRows), m.totalRows)
		return m, nil

	case queryMsg:
		m.queryLoad = false
		if msg.err != nil {
			m.lastErr = msg.err
			m.queryErr = msg.err.Error()
			m.status = "query failed"
			return m, nil
		}
		m.queryErr = ""
		m.queryCols = msg.cols
		m.queryRows = msg.rows
		m.queryAffected = msg.affected
		m.refreshQueryTable()
		if msg.cols == nil {
			m.status = fmt.Sprintf("executed, rows affected: %d", msg.affected)
		} else {
			m.status = fmt.Sprintf("query returned %d rows", len(msg.rows))
		}
		return m, nil

	case chatResponseMsg:
		m.chatLoading = false
		if msg.err != nil {
			m.chatErr = msg.err
			m.renderChat()
			return m, nil
		}
		m.chatErr = nil
		m.chatMessages = append(m.chatMessages, ai.Message{Role: "assistant", Content: msg.reply})
		m.renderChat()
		return m, nil

	case modelsMsg:
		if msg.err != nil {
			m.chatErr = msg.err
			m.renderChat()
			return m, nil
		}
		m.modelList = msg.models
		m.state = stateModelPick
		return m, nil

	case exportMsg:
		m.exportLoad = false
		if msg.err != nil {
			m.lastErr = msg.err
			m.exportMsg = "export failed: " + msg.err.Error()
			m.status = "export failed"
			return m, nil
		}
		m.exportMsg = "exported to " + msg.path
		m.status = "export done"
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	// delegate to focused components
	switch m.state {
	case stateConnect:
		var cmd tea.Cmd
		m.connectInput, cmd = m.connectInput.Update(msg)
		return m, cmd
	case stateQuery:
		var cmd tea.Cmd
		m.queryArea, cmd = m.queryArea.Update(msg)
		return m, cmd
	case stateExport:
		var cmd tea.Cmd
		m.exportPath, cmd = m.exportPath.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) resize() {
	if m.width <= 0 || m.height <= 0 {
		return
	}
	h := m.height - 6
	if h < 5 {
		h = 5
	}
	m.tableModel.SetWidth(m.width - 4)
	m.tableModel.SetHeight(h)
	m.queryTable.SetWidth(m.width - 4)
	m.queryTable.SetHeight(h)
	m.detailViewport.Width = m.width - 4
	m.detailViewport.Height = h
	m.connectInput.Width = m.width - 10
	m.exportPath.Width = m.width - 10
	m.chatInput.Width = m.width - 10
	m.chatViewport.Width = m.width - 4
	m.chatViewport.Height = m.height - 8
	m.queryArea.SetWidth(m.width - 4)
	m.queryArea.SetHeight(h / 2)
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// global quit
	isTyping := false
	if m.state == stateConnect {
		isTyping = true
	}
	if m.state == stateQuery {
		isTyping = true
	}
	if m.state == stateExport && m.exportPath.Focused() {
		isTyping = true
	}
	if !isTyping && key == "q" {
		return m, tea.Quit
	}
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.state {
	case stateConnect:
		if key == "enter" {
			url := strings.TrimSpace(m.connectInput.Value())
			if url == "" {
				url = m.dbURL
			}
			if url == "" {
				m.lastErr = fmt.Errorf("database URL is empty")
				return m, nil
			}
			m.dbURL = url
			m.tablesLoad = true
			m.status = "connecting..."
			return m, connectCmd(url)
		}
		if key == "esc" {
			return m, tea.Quit
		}
		var cmd tea.Cmd
		m.connectInput, cmd = m.connectInput.Update(msg)
		return m, cmd

	case stateTables:
		switch key {
		case "up", "k":
			if m.tableCursor > 0 {
				m.tableCursor--
			}
		case "down", "j":
			if m.tableCursor < len(m.tables)-1 {
				m.tableCursor++
			}
		case "enter":
			if len(m.tables) == 0 {
				return m, nil
			}
			t := m.tables[m.tableCursor]
			m.currentSchema = t.Schema
			m.currentTable = t.Name
			m.page = 0
			m.rowsLoad = true
			m.state = stateRows
			m.status = "loading rows..."
			return m, loadRowsCmd(m.explorer, t.Schema, t.Name, m.pageSize, 0)
		case "r":
			m.tablesLoad = true
			m.status = "refreshing tables..."
			return m, loadTablesCmd(m.explorer)
		case "/":
			m.state = stateQuery
			m.queryArea.Focus()
			return m, textarea.Blink
		case "e":
			if len(m.tables) == 0 {
				return m, nil
			}
			t := m.tables[m.tableCursor]
			m.currentSchema = t.Schema
			m.currentTable = t.Name
			m.exportTarget = "table"
			m.exportPrevState = stateTables
			m.exportPath.SetValue(fmt.Sprintf("%s_%s_export.csv", t.Schema, t.Name))
			m.exportPath.Focus()
			m.state = stateExport
			return m, textinput.Blink
		case "?":
			m.showHelp = !m.showHelp
		case "a":
			return m.openChat(stateTables)
		case "esc":
			return m, tea.Quit
		}
		return m, nil

	case stateRows:
		// table navigation
		var cmd tea.Cmd
		m.tableModel, cmd = m.tableModel.Update(msg)

		switch key {
		case "enter":
			row := m.tableModel.SelectedRow()
			if row == nil {
				return m, cmd
			}
			idx := m.tableModel.Cursor()
			if idx >= 0 && idx < len(m.rawRows) {
				m.detailContent = m.formatDetail(m.rawRows[idx])
				m.detailViewport.SetContent(m.detailContent)
				m.detailViewport.GotoTop()
				m.state = stateDetail
			}
			return m, cmd
		case "n":
			if (m.page+1)*m.pageSize < int(m.totalRows) {
				m.page++
				m.rowsLoad = true
				m.status = "loading..."
				return m, loadRowsCmd(m.explorer, m.currentSchema, m.currentTable, m.pageSize, m.page*m.pageSize)
			}
			return m, cmd
		case "p":
			if m.page > 0 {
				m.page--
				m.rowsLoad = true
				m.status = "loading..."
				return m, loadRowsCmd(m.explorer, m.currentSchema, m.currentTable, m.pageSize, m.page*m.pageSize)
			}
			return m, cmd
		case "r":
			m.rowsLoad = true
			m.status = "refreshing..."
			return m, loadRowsCmd(m.explorer, m.currentSchema, m.currentTable, m.pageSize, m.page*m.pageSize)
		case "esc":
			m.state = stateTables
			m.status = ""
			return m, nil
		case "/":
			m.state = stateQuery
			m.queryArea.Focus()
			return m, textarea.Blink
		case "a":
			return m.openChat(stateRows)
		case "e":
			m.exportTarget = "table"
			m.exportPrevState = stateRows
			m.exportPath.SetValue(fmt.Sprintf("%s_%s_export.csv", m.currentSchema, m.currentTable))
			m.exportPath.Focus()
			m.state = stateExport
			return m, textinput.Blink
		case "?":
			m.showHelp = !m.showHelp
		}
		return m, cmd

	case stateDetail:
		switch key {
		case "esc":
			m.state = stateRows
			return m, nil
		case "up", "k":
			m.detailViewport.LineUp(1)
		case "down", "j":
			m.detailViewport.LineDown(1)
		case "pgup", "b":
			m.detailViewport.ViewUp()
		case "pgdown", " ":
			m.detailViewport.ViewDown()
		}
		var cmd tea.Cmd
		m.detailViewport, cmd = m.detailViewport.Update(msg)
		return m, cmd

	case stateQuery:
		switch key {
		case "ctrl+r", "f5":
			sql := strings.TrimSpace(m.queryArea.Value())
			if sql == "" {
				return m, nil
			}
			m.lastQuery = sql
			m.queryLoad = true
			m.queryErr = ""
			m.status = "running query..."
			return m, runQueryCmd(m.explorer, sql)
		case "esc":
			m.state = stateTables
			m.queryArea.Blur()
			return m, nil
		case "?":
			m.showHelp = !m.showHelp
		}
		var cmd tea.Cmd
		m.queryArea, cmd = m.queryArea.Update(msg)
		return m, cmd

	case stateExport:
		switch key {
		case "tab":
			m.exportFormat = (m.exportFormat + 1) % 2
		case "enter":
			path := strings.TrimSpace(m.exportPath.Value())
			if path == "" {
				m.exportMsg = "path is empty"
				return m, nil
			}
			format := "csv"
			if m.exportFormat == 1 {
				format = "json"
			}
			m.exportLoad = true
			m.exportMsg = "exporting..."
			m.status = "exporting..."
			schema := m.currentSchema
			table := m.currentTable
			var query string
			if m.exportTarget == "query" {
				query = strings.TrimSpace(m.queryArea.Value())
			}
			return m, exportCmd(m.explorer, m.exportTarget, format, path, schema, table, query)
		case "esc":
			m.state = m.exportPrevState
			m.exportPath.Blur()
			return m, nil
		}
		var cmd tea.Cmd
		m.exportPath, cmd = m.exportPath.Update(msg)
		return m, cmd
	}

	switch m.state {
	case stateChat:
		key := msg.String()
		if key == "esc" {
			m.state = m.chatPrevState
			m.chatInput.Blur()
			return m, nil
		}
		if key == "enter" {
			text := strings.TrimSpace(m.chatInput.Value())
			if text == "" {
				return m, nil
			}
			m.chatInput.SetValue("")
			if strings.HasPrefix(text, "/") {
				fields := strings.Fields(text)
				cmdName := strings.ToLower(fields[0])
				switch cmdName {
				case "/help":
					m.chatMessages = append(m.chatMessages, ai.Message{Role: "assistant", Content: "Commands: /model (pick model), /model <id>, /clear, /exit"})
					m.renderChat()
					return m, nil
				case "/clear":
					m.chatMessages = nil
					m.renderChat()
					return m, nil
				case "/exit", "/back":
					m.state = m.chatPrevState
					m.chatInput.Blur()
					return m, nil
				case "/model":
					if len(fields) > 1 {
						m.aiModel = fields[1]
						if m.aiClient != nil {
							m.aiClient.Model = m.aiModel
						}
						m.chatMessages = append(m.chatMessages, ai.Message{Role: "assistant", Content: "Model set to " + m.aiModel})
						m.renderChat()
						return m, nil
					}
					return m, fetchModelsCmd(m.aiClient)
				}
			}
			m.chatMessages = append(m.chatMessages, ai.Message{Role: "user", Content: text})
			m.chatLoading = true
			m.chatErr = nil
			m.renderChat()
			return m, chatCmd(m.aiClient, m.explorer, m.aiModel, append([]ai.Message{}, m.chatMessages...), m.chatSchema)
		}
		var cmd tea.Cmd
		m.chatInput, cmd = m.chatInput.Update(msg)
		return m, cmd

	case stateModelPick:
		switch key {
		case "up", "k":
			if m.modelCursor > 0 {
				m.modelCursor--
			}
		case "down", "j":
			if m.modelCursor < len(m.modelList)-1 {
				m.modelCursor++
			}
		case "enter":
			if len(m.modelList) > 0 && m.modelCursor < len(m.modelList) {
				m.aiModel = m.modelList[m.modelCursor].ID
				if m.aiClient != nil {
					m.aiClient.Model = m.aiModel
				}
				m.chatMessages = append(m.chatMessages, ai.Message{Role: "assistant", Content: "Model set to " + m.aiModel})
				m.state = stateChat
				m.renderChat()
			}
		case "esc":
			m.state = stateChat
		}
		return m, nil
	}

	return m, nil
}

func (m *Model) formatDetail(row []any) string {
	var b strings.Builder
	for i, col := range m.columns {
		val := "<nil>"
		if i < len(row) {
			val = formatAny(row[i])
		}
		fmt.Fprintf(&b, "%s: %s\n", col, val)
	}
	return b.String()
}

func (m *Model) refreshTableModel() {
	cols := make([]table.Column, 0, len(m.columns))
	for _, c := range m.columns {
		w := 18
		if len(c) > w {
			w = len(c) + 2
		}
		cols = append(cols, table.Column{Title: c, Width: w})
	}
	if len(cols) == 0 {
		cols = []table.Column{{Title: "—", Width: 10}}
	}
	rows := make([]table.Row, 0, len(m.rawRows))
	for _, r := range m.rawRows {
		tr := make(table.Row, len(r))
		for i, v := range r {
			tr[i] = formatAny(v)
		}
		rows = append(rows, tr)
	}
	m.tableModel.SetColumns(cols)
	m.tableModel.SetRows(rows)
	m.tableModel.GotoTop()
}

func (m *Model) refreshQueryTable() {
	cols := make([]table.Column, 0, len(m.queryCols))
	for _, c := range m.queryCols {
		w := 18
		if len(c) > w {
			w = len(c) + 2
		}
		cols = append(cols, table.Column{Title: c, Width: w})
	}
	if len(cols) == 0 {
		cols = []table.Column{{Title: "—", Width: 10}}
	}
	rows := make([]table.Row, 0, len(m.queryRows))
	for _, r := range m.queryRows {
		tr := make(table.Row, len(r))
		for i, v := range r {
			tr[i] = formatAny(v)
		}
		rows = append(rows, tr)
	}
	m.queryTable.SetColumns(cols)
	m.queryTable.SetRows(rows)
	m.queryTable.GotoTop()
}

func formatAny(v any) string {
	switch val := v.(type) {
	case []byte:
		if len(val) <= 64 {
			return string(val)
		}
		return fmt.Sprintf("<%d bytes>", len(val))
	case time.Time:
		return val.UTC().Format(time.RFC3339)
	case nil:
		return "NULL"
	default:
		return fmt.Sprintf("%v", val)
	}
}
