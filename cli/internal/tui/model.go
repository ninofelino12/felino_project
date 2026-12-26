package tui

import (
	"context"
	"time"

	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	"errors"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jackc/pgx/v5/pgxpool"

	"neon-tui/internal/ai"
	"neon-tui/internal/config"
	"neon-tui/internal/db"
)

type appState int

const (
	stateConnect appState = iota
	stateTables
	stateRows
	stateDetail
	stateQuery
	stateExport
	stateChat
	stateModelPick
)

type connectMsg struct {
	pool *pgxpool.Pool
	err  error
}

type tablesMsg struct {
	tables []db.TableInfo
	err    error
}

type rowsMsg struct {
	cols  []string
	rows  [][]any
	total int64
	err   error
}

type queryMsg struct {
	cols     []string
	rows     [][]any
	affected int64
	err      error
}

type exportMsg struct {
	path string
	err  error
}

type chatResponseMsg struct {
	reply string
	err   error
}

type Model struct {
	state appState

	width  int
	height int

	dbURL    string
	pool     *pgxpool.Pool
	explorer *db.Explorer

	connectInput textinput.Model

	tables       []db.TableInfo
	tableCursor  int
	tablesLoad   bool

	currentSchema string
	currentTable  string
	columns       []string
	rawRows       [][]any
	tableModel    table.Model
	page          int
	pageSize      int
	totalRows     int64
	rowsLoad      bool

	detailViewport viewport.Model
	detailContent  string

	queryArea     textarea.Model
	queryCols     []string
	queryRows     [][]any
	queryTable    table.Model
	queryAffected int64
	queryLoad     bool
		queryErr     string
	lastQuery    string

	exportFormat    int // 0 csv, 1 json
	exportPath      textinput.Model
	exportTarget    string // "table" or "query"
	exportLoad      bool
	exportMsg       string
	exportPrevState appState

	// chat
	aiClient     *ai.Client
	aiModel      string
	chatViewport viewport.Model
	chatInput    textinput.Model
	chatMessages []ai.Message
	chatLoading  bool
	chatErr      error
	chatPrevState appState
	chatSchema    string
	modelList     []ai.ModelInfo
	modelCursor   int

	status  string
	lastErr error

	showHelp bool
}

func (m Model) Close() {
	if m.explorer != nil {
		m.explorer.Close()
	}
}

func NewModel(cfg config.Config) Model {
	ti := textinput.New()
	ti.Placeholder = "postgresql://user:pass@host/db?sslmode=require"
	ti.CharLimit = 512
	ti.Width = 60

	ta := textarea.New()
	ta.Placeholder = "SELECT * FROM yolo.photos LIMIT 20;"
	ta.SetWidth(80)
	ta.SetHeight(6)

	tb := table.New(
		table.WithColumns([]table.Column{{Title: "—", Width: 10}}),
		table.WithRows(nil),
		table.WithFocused(true),
		table.WithHeight(10),
	)

	qt := table.New(
		table.WithColumns([]table.Column{{Title: "—", Width: 10}}),
		table.WithRows(nil),
		table.WithFocused(true),
		table.WithHeight(10),
	)

	vp := viewport.New(80, 20)

	ep := textinput.New()
	ep.Placeholder = "export.csv"
	ep.CharLimit = 256
	ep.Width = 60

	ci := textinput.New()
	ci.Placeholder = "Ask about Neon data... (/help)"
	ci.CharLimit = 512
	ci.Width = 60

	cvp := viewport.New(80, 20)

	var client *ai.Client
	if cfg.OpenRouterKey != "" {
		client = ai.New(cfg.OpenRouterKey, cfg.OpenRouterModel)
	}

	m := Model{
		state:          stateConnect,
		connectInput:   ti,
		queryArea:      ta,
		tableModel:     tb,
		queryTable:     qt,
		detailViewport: vp,
		exportPath:     ep,
		pageSize:       50,
		dbURL:          cfg.DatabaseURL,
		aiClient:       client,
		aiModel:        cfg.OpenRouterModel,
		chatInput:      ci,
		chatViewport:   cvp,
	}
	if cfg.DatabaseURL != "" {
		m.state = stateTables
		m.tablesLoad = true
	}
	return m
}

func (m Model) Init() tea.Cmd {
	if m.dbURL != "" {
		return connectCmd(m.dbURL)
	}
	m.connectInput.Focus()
	return textinput.Blink
}

func connectCmd(url string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		pool, err := db.Connect(ctx, url)
		if err != nil {
			return connectMsg{err: err}
		}
		return connectMsg{pool: pool}
	}
}

func loadTablesCmd(ex *db.Explorer) tea.Cmd {
	return func() tea.Msg {
		if ex == nil {
			return tablesMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		tables, err := ex.ListTables(ctx)
		return tablesMsg{tables: tables, err: err}
	}
}

func loadRowsCmd(ex *db.Explorer, schema, table string, limit, offset int) tea.Cmd {
	return func() tea.Msg {
		if ex == nil {
			return rowsMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cols, rows, total, err := ex.FetchRows(ctx, schema, table, limit, offset)
		return rowsMsg{cols: cols, rows: rows, total: total, err: err}
	}
}

func runQueryCmd(ex *db.Explorer, sql string) tea.Cmd {
	return func() tea.Msg {
		if ex == nil {
			return queryMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cols, rows, affected, err := ex.RunQuery(ctx, sql)
		return queryMsg{cols: cols, rows: rows, affected: affected, err: err}
	}
}

var errNotConnected = errors.New("not connected to database")

func exportCmd(ex *db.Explorer, target, format, path, schema, table, query string) tea.Cmd {
	return func() tea.Msg {
		if ex == nil {
			return exportMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
		defer cancel()
		var err error
		if target == "table" {
			err = ex.ExportTable(ctx, schema, table, format, path)
		} else {
			err = ex.ExportQuery(ctx, query, format, path)
		}
		if err != nil {
			return exportMsg{err: err}
		}
		return exportMsg{path: path}
	}
}
