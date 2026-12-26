package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// MaxToolRounds stops the loop if the model calls tools too many times.
const MaxToolRounds = 12

type Result struct {
	Text      string
	ToolCalls int
	History   []Message
}

// Agent runs the model with tools. It sends the messages, and if the model asks
// for a tool, it runs the tool locally and sends the result back. It stops when
// the model only answers with text.
type Agent struct {
	client    *Client
	tools     []json.RawMessage
	maxTokens int
}

func NewAgent(apiKey, model string, maxTokens int) *Agent {
	if maxTokens <= 0 {
		maxTokens = 2000
	}
	return &Agent{
		client:    New(apiKey, model),
		tools:     toolSpecs(),
		maxTokens: maxTokens,
	}
}

type options struct {
	system string
}

type Option func(*options)

func WithSystemPrompt(p string) Option {
	return func(o *options) { o.system = p }
}

func (a *Agent) Run(ctx context.Context, userText string, opts ...Option) (Result, error) {
	o := options{}
	for _, opt := range opts {
		opt(&o)
	}
	history := make([]Message, 0, 64)
	if o.system != "" {
		history = append(history, Message{Role: "system", Content: o.system})
	}
	history = append(history, Message{Role: "user", Content: userText})

	toolCallCount := 0
	for round := 0; round < MaxToolRounds; round++ {
		resp, err := a.client.Chat(ctx, history, a.tools, a.maxTokens)
		if err != nil {
			return Result{Text: strings.Join(texts(history), "\n"), ToolCalls: toolCallCount, History: history}, err
		}
		history = append(history, resp)
		if resp.ToolCall == nil {
			return Result{Text: resp.Content, ToolCalls: toolCallCount, History: history}, nil
		}
		toolCallCount++
		// run the requested tool
		out, err := runTool(ctx, resp.ToolCall.Function.Name, resp.ToolCall.Function.Arguments)
		if err != nil {
			out = "error: " + err.Error()
		}
		history = append(history, Message{
			Role:     "tool",
			Content:  out,
			ToolName: resp.ToolCall.Function.Name,
			ToolCall: resp.ToolCall,
		})
	}
	return Result{
		Text:      fmt.Sprintf("[stopped after %d tool rounds, here is what I have so far]\n\n%s", MaxToolRounds, respText(history)),
		ToolCalls: toolCallCount,
		History:   history,
	}, nil
}

func texts(msgs []Message) []string {
	out := make([]string, 0, len(msgs))
	for _, m := range msgs {
		if m.Role == "assistant" && m.Content != "" {
			out = append(out, m.Content)
		}
	}
	return out
}

func respText(msgs []Message) string {
	ts := texts(msgs)
	if len(ts) == 0 {
		return "(no answer yet)"
	}
	return ts[len(ts)-1]
}