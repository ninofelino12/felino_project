package tui

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/textinput"

	"neon-tui/internal/ai"
	"neon-tui/internal/db"
)

type modelsMsg struct {
	models []ai.ModelInfo
	err    error
}

func fetchModelsCmd(client *ai.Client) tea.Cmd {
	return func() tea.Msg {
		if client == nil {
			return modelsMsg{err: fmt.Errorf("OPENROUTER_API_KEY is not set")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		models, err := client.ListModels(ctx)
		return modelsMsg{models: models, err: err}
	}
}

var sqlBlockRe = regexp.MustCompile("(?s)```(?:sql)?\\s*(.*?)```")

// chatCmd sends the conversation to OpenRouter. If the model returns a SQL
// block, the query runs read-only and its result is sent back to the model.
func chatCmd(client *ai.Client, ex *db.Explorer, model string, history []ai.Message, schema string) tea.Cmd {
	return func() tea.Msg {
		if client == nil {
			return chatResponseMsg{err: fmt.Errorf("OPENROUTER_API_KEY is not set")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()

		system := ai.Message{
			Role: "system",
			Content: "You are a read-only data assistant for a Neon PostgreSQL database. " +
				"You can only read data. Never suggest or perform writes (INSERT, UPDATE, DELETE, DDL). " +
				"To answer questions about data, return a single PostgreSQL SELECT query inside a ```sql code block. " +
				"The app will run it and send you the result. Then answer in the user's language.\n\n" +
				"Database schema:\n" + schema,
		}
		msgs := append([]ai.Message{system}, history...)

		reply, err := client.Chat(ctx, msgs, model)
		if err != nil {
			return chatResponseMsg{err: err}
		}

		// If the reply contains a SQL block, run it read-only and ask again.
		if m := sqlBlockRe.FindStringSubmatch(reply); len(m) == 2 && ex != nil {
			sql := strings.TrimSpace(m[1])
			cols, rows, qerr := ex.RunReadOnlyQuery(ctx, sql)
			var result string
			if qerr != nil {
				result = "Query error: " + qerr.Error()
			} else {
				result = formatQueryResult(cols, rows)
			}
			msgs = append(msgs,
				ai.Message{Role: "assistant", Content: reply},
				ai.Message{Role: "user", Content: "Query result:\n" + result + "\n\nNow answer the original question."},
			)
			reply2, err2 := client.Chat(ctx, msgs, model)
			if err2 == nil {
				reply = reply2
			}
		}
		return chatResponseMsg{reply: reply}
	}
}

func formatQueryResult(cols []string, rows [][]any) string {
	var b strings.Builder
	b.WriteString(strings.Join(cols, " | ") + "\n")
	for _, r := range rows {
		parts := make([]string, len(r))
		for i, v := range r {
			parts[i] = formatAny(v)
		}
		b.WriteString(strings.Join(parts, " | ") + "\n")
	}
	if len(rows) == 0 {
		b.WriteString("(no rows)\n")
	}
	return b.String()
}

func (m Model) openChat(prev appState) (tea.Model, tea.Cmd) {
	m.chatPrevState = prev
	m.state = stateChat
	m.chatInput.Focus()
	m.chatErr = nil
	if len(m.chatMessages) == 0 {
		m.chatMessages = []ai.Message{
			{Role: "assistant", Content: "Hi! Ask me about your Neon data. Commands: /model, /clear, /help, Esc to go back."},
		}
	}
	m.renderChat()
	return m, textinput.Blink
}

func (m *Model) renderChat() {
	var b strings.Builder
	for _, msg := range m.chatMessages {
		switch msg.Role {
		case "user":
			b.WriteString(styleTitle.Render("You: ") + msg.Content + "\n\n")
		case "assistant":
			b.WriteString(styleOk.Render("AI: ") + msg.Content + "\n\n")
		}
	}
	if m.chatLoading {
		b.WriteString(styleMuted.Render("AI is thinking...") + "\n")
	}
	if m.chatErr != nil {
		b.WriteString(styleErr.Render("Error: "+m.chatErr.Error()) + "\n")
	}
	m.chatViewport.SetContent(b.String())
	m.chatViewport.GotoBottom()
}

func (m Model) viewModelPick() string {
	var b strings.Builder
	b.WriteString(styleHeader.Render("Select Model") + "\n")
	start := 0
	end := len(m.modelList)
	visible := m.height - 10
	if visible < 5 {
		visible = 5
	}
	if m.modelCursor >= visible {
		start = m.modelCursor - visible + 1
	}
	if start+visible < end {
		end = start + visible
	}
	for i := start; i < end; i++ {
		line := m.modelList[i].ID
		if i == m.modelCursor {
			line = "> " + line
		} else {
			line = "  " + line
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\nKeys: ↑/↓ select, Enter choose, Esc cancel")
	return boxStyle(m).Render(b.String())
}

func (m Model) viewChat() string {
	var b strings.Builder
	b.WriteString(styleHeader.Render("AI Chat (read-only)") + "  " + styleMuted.Render("model: "+m.aiModel) + "\n")
	b.WriteString(m.chatViewport.View() + "\n")
	b.WriteString(m.chatInput.View() + "\n")
	b.WriteString(styleStatus.Render("Enter send | /model pick model | /clear | Esc back"))
	return boxStyle(m).Render(b.String())
}
