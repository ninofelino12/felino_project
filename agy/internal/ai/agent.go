package ai

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// MaxToolRounds is the maximum number of tool-calling iterations before the agent stops.
const MaxToolRounds = 12

// DefaultSystemPrompt instructs the agent about its role and workspace constraints.
const DefaultSystemPrompt = "You are a helpful AI assistant embedded in Neon Markdown Notes, a terminal Markdown note app. " +
	"You have limited local access to the project workspace through tools: read_file, write_file, list_files, run_command, and get_project_info. " +
	"Keep answers concise and accurate. Do not read or print secret values from .env files unless explicitly needed."

// RunResult holds the outcome of a single agent turn.
type RunResult struct {
	Reply         string
	RoundsUsed    int
	HitRoundLimit bool
	Messages      []Message
}

// Agent coordinates the OpenRouter client with workspace-scoped tools.
type Agent struct {
	mu           sync.RWMutex
	client       ChatClient
	model        string
	toolbox      *Toolbox
	systemPrompt string
	maxRounds    int
}

// NewAgent builds an Agent with the default 12-round limit.
func NewAgent(client ChatClient, model string, toolbox *Toolbox) *Agent {
	return &Agent{
		client:       client,
		model:        strings.TrimSpace(model),
		toolbox:      toolbox,
		systemPrompt: DefaultSystemPrompt,
		maxRounds:    MaxToolRounds,
	}
}

// SetMaxRounds overrides the maximum number of tool rounds (if > 0).
func (a *Agent) SetMaxRounds(n int) {
	if n > 0 {
		a.mu.Lock()
		a.maxRounds = n
		a.mu.Unlock()
	}
}

// Model returns the currently selected model identifier.
func (a *Agent) Model() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.model
}

// SetModel switches the model used for subsequent requests.
func (a *Agent) SetModel(model string) {
	model = strings.TrimSpace(model)
	if model == "" {
		return
	}
	a.mu.Lock()
	a.model = model
	a.mu.Unlock()
}

// Run appends userPrompt to history and runs the tool-calling loop until the model
// returns a final answer or maxRounds tool rounds are reached.
func (a *Agent) Run(ctx context.Context, history []Message, userPrompt string) (RunResult, error) {
	a.mu.RLock()
	model := a.model
	maxRounds := a.maxRounds
	systemPrompt := a.systemPrompt
	a.mu.RUnlock()

	if a.client == nil {
		return RunResult{}, fmt.Errorf("AI client is not configured")
	}
	if model == "" {
		return RunResult{}, fmt.Errorf("AI model name is not configured")
	}
	if a.toolbox == nil {
		return RunResult{}, fmt.Errorf("AI toolbox is not configured")
	}

	messages := make([]Message, 0, len(history)+2)
	if len(history) == 0 || history[0].Role != "system" {
		messages = append(messages, Message{
			Role:    "system",
			Content: systemPrompt,
		})
	}
	messages = append(messages, history...)
	messages = append(messages, Message{
		Role:    "user",
		Content: userPrompt,
	})

	defs := ToolDefinitions()
	var lastContent string
	roundsUsed := 0

	for round := 0; round <= maxRounds; round++ {
		resp, err := a.client.Chat(ctx, ChatRequest{
			Model:    model,
			Messages: messages,
			Tools:    defs,
		})
		if err != nil {
			return RunResult{
				Reply:      lastContent,
				RoundsUsed: roundsUsed,
				Messages:   messages,
			}, err
		}

		assistantMsg := resp.Message
		if assistantMsg.Role == "" {
			assistantMsg.Role = "assistant"
		}
		if strings.TrimSpace(assistantMsg.Content) != "" {
			lastContent = assistantMsg.Content
		}
		messages = append(messages, assistantMsg)

		if len(assistantMsg.ToolCalls) == 0 {
			return RunResult{
				Reply:         assistantMsg.Content,
				RoundsUsed:    roundsUsed,
				HitRoundLimit: false,
				Messages:      messages,
			}, nil
		}

		if roundsUsed >= maxRounds {
			reply := lastContent
			if strings.TrimSpace(reply) == "" {
				reply = fmt.Sprintf("Stopped after %d tool rounds without a final answer.", maxRounds)
			} else {
				reply = fmt.Sprintf("%s\n\n[stopped after %d tool rounds]", reply, maxRounds)
			}
			return RunResult{
				Reply:         reply,
				RoundsUsed:    roundsUsed,
				HitRoundLimit: true,
				Messages:      messages,
			}, nil
		}

		roundsUsed++
		for _, tc := range assistantMsg.ToolCalls {
			toolOut, toolErr := a.toolbox.Execute(ctx, tc.Function.Name, tc.Function.Arguments)
			if toolErr != nil {
				toolOut = fmt.Sprintf("tool error: %s", toolErr.Error())
			}
			messages = append(messages, Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				Name:       tc.Function.Name,
				Content:    toolOut,
			})
		}
	}

	reply := lastContent
	if strings.TrimSpace(reply) == "" {
		reply = fmt.Sprintf("Stopped after %d tool rounds without a final answer.", maxRounds)
	}
	return RunResult{
		Reply:         reply,
		RoundsUsed:    roundsUsed,
		HitRoundLimit: true,
		Messages:      messages,
	}, nil
}
