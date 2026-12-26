package tui

import (
	"context"
	"errors"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/jackc/pgx/v5/pgxpool"

	"neon-markdown/internal/config"
	"neon-markdown/internal/db"
)

type appState int

const (
	stateList appState = iota
	stateDetail
)

type connectMsg struct {
	pool *pgxpool.Pool
	err  error
}

type listMsg struct {
	docs []db.Doc
	err  error
}

type detailMsg struct {
	doc db.Doc
	err error
}

type Model struct {
	state  appState
	width  int
	height int

	dbURL string
	pool  *pgxpool.Pool
	store *db.Store

	docs     []db.Doc
	filtered []db.Doc
	cursor   int

	searching   bool
	searchInput textinput.Model

	detailDoc      db.Doc
	detailSource   string
	detailRaw      bool
	detailViewport viewport.Model

	loading bool
	status  string
	lastErr error
}

func (m Model) Close() {
	if m.store != nil {
		m.store.Close()
	}
}

func NewModel(cfg config.Config) Model {
	si := textinput.New()
	si.Placeholder = "search title or content..."
	si.CharLimit = 128
	si.Width = 40

	vp := viewport.New(80, 20)

	m := Model{
		state:          stateList,
		dbURL:          cfg.DatabaseURL,
		searchInput:    si,
		detailViewport: vp,
	}
	if cfg.DatabaseURL != "" {
		m.loading = true
	}
	return m
}

func (m Model) Init() tea.Cmd {
	if m.dbURL == "" {
		return nil
	}
	return connectCmd(m.dbURL)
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

func listCmd(store *db.Store, query string) tea.Cmd {
	return func() tea.Msg {
		if store == nil {
			return listMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		docs, err := store.Search(ctx, query)
		return listMsg{docs: docs, err: err}
	}
}

func detailCmd(store *db.Store, id int64) tea.Cmd {
	return func() tea.Msg {
		if store == nil {
			return detailMsg{err: errNotConnected}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		doc, err := store.Get(ctx, id)
		return detailMsg{doc: doc, err: err}
	}
}

var errNotConnected = errors.New("not connected to database")
