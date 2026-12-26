package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Tool describes one callable function. The model sees the description,
// the parameter schema and the name. We run it locally and send the result back.
type Tool struct {
	Name        string
	Description string
	Parameters  json.RawMessage // JSON Schema object for the input
	Handler     func(ctx context.Context, args json.RawMessage) (string, error)
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type Choice struct {
	Message struct {
		Content   string      `json:"content"`
		ToolCalls []toolCall `json:"tool_calls"`
	} `json:"message"`
}

type apiError struct {
	Message string `json:"message"`
}

type response struct {
	Choices []Choice  `json:"choices"`
	Error   *apiError `json:"error"`
}

type Message struct {
	Role     string    `json:"role"`
	Content  string    `json:"content"`
	ToolName string    `json:"tool_name,omitempty"`
	ToolCall *toolCall `json:"tool_call,omitempty"`
}

type Request struct {
	Model     string               `json:"model"`
	Messages  []Message            `json:"messages"`
	Tools     []json.RawMessage    `json:"tools,omitempty"`
	MaxTokens int                  `json:"max_tokens,omitempty"`
}

type Client struct {
	APIKey  string
	Model   string
	BaseURL string
	HTTP    *http.Client
}

// New returns a client for OpenRouter. model can be a provider slug like
// "openai/gpt-4o-mini" or "meta-llama/llama-3.1-8b-instruct".
func New(apiKey, model string) *Client {
	return &Client{
		APIKey:  apiKey,
		Model:   model,
		BaseURL: "https://openrouter.ai/api/v1",
		HTTP:    &http.Client{Timeout: 120 * time.Second},
	}
}

// Chat runs one request. If the model asks for a tool we return the tool call
// to the caller instead of running it, so the caller can keep the loop.
func (c *Client) Chat(ctx context.Context, messages []Message, tools []json.RawMessage, maxTokens int) (Message, error) {
	payload := Request{
		Model:     c.Model,
		Messages:  messages,
		MaxTokens: maxTokens,
	}
	if len(tools) > 0 {
		payload.Tools = tools
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Message{}, fmt.Errorf("encoding request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("HTTP-Referer", "https://freebuff.local")
	req.Header.Set("X-Title", "Neon AI Builder")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Message{}, fmt.Errorf("calling OpenRouter: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return Message{}, fmt.Errorf("openrouter %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out response
	if err := json.Unmarshal(raw, &out); err != nil {
		return Message{}, fmt.Errorf("reading response: %w", err)
	}
	if out.Error != nil {
		return Message{}, fmt.Errorf("openrouter error: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return Message{}, fmt.Errorf("openrouter returned no choices")
	}
	msg := out.Choices[0].Message
	res := Message{Role: "assistant", Content: msg.Content}
	if len(msg.ToolCalls) > 0 {
		res.ToolCall = &msg.ToolCalls[0]
	}
	return res, nil
}