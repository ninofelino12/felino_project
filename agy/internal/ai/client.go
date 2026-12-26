package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Message represents a chat message exchanged with the OpenRouter API.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

// ToolCall represents a tool invocation returned by the model.
type ToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function ToolCallFunction `json:"function"`
}

// ToolCallFunction carries the tool name and raw JSON arguments.
type ToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolDefinition describes a tool in OpenAI/OpenRouter function-calling format.
type ToolDefinition struct {
	Type     string      `json:"type"`
	Function FunctionDef `json:"function"`
}

// FunctionDef defines a tool's name, description, and JSON schema parameters.
type FunctionDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ChatRequest is the payload sent to ChatClient.Chat.
type ChatRequest struct {
	Model    string           `json:"model"`
	Messages []Message        `json:"messages"`
	Tools    []ToolDefinition `json:"tools,omitempty"`
}

// ChatResponse is the parsed response from OpenRouter.
type ChatResponse struct {
	Message      Message
	FinishReason string
}

// ChatClient abstracts chat completion calls so the agent can be tested with mocks.
type ChatClient interface {
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
}

// OpenRouterClient calls the OpenRouter OpenAI-compatible chat completions endpoint.
type OpenRouterClient struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
}

// NewOpenRouterClient creates a client configured with an API key and optional base URL.
func NewOpenRouterClient(apiKey, baseURL string) *OpenRouterClient {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://openrouter.ai/api/v1"
	}
	return &OpenRouterClient{
		apiKey:  strings.TrimSpace(apiKey),
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 90 * time.Second,
		},
	}
}

type openRouterResponse struct {
	Choices []struct {
		Message      Message `json:"message"`
		FinishReason string  `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Code    any    `json:"code"`
	} `json:"error,omitempty"`
}

// Chat sends a chat completion request to OpenRouter and returns the first choice.
func (c *OpenRouterClient) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	if c.apiKey == "" {
		return ChatResponse{}, errors.New("OPENROUTER_API_KEY is not set")
	}
	if strings.TrimSpace(req.Model) == "" {
		return ChatResponse{}, errors.New("AI model name is not set")
	}

	body, err := json.Marshal(req)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("marshal chat request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return ChatResponse{}, fmt.Errorf("build chat request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	httpReq.Header.Set("X-Title", "Neon Markdown Notes")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("call OpenRouter: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return ChatResponse{}, fmt.Errorf("read OpenRouter response: %w", err)
	}

	var parsed openRouterResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		if resp.StatusCode >= 400 {
			return ChatResponse{}, fmt.Errorf("OpenRouter HTTP %d: %s", resp.StatusCode, truncateRunes(string(respBytes), 400))
		}
		return ChatResponse{}, fmt.Errorf("decode OpenRouter response: %w", err)
	}

	if parsed.Error != nil {
		return ChatResponse{}, fmt.Errorf("OpenRouter error: %s", parsed.Error.Message)
	}
	if resp.StatusCode >= 400 {
		return ChatResponse{}, fmt.Errorf("OpenRouter HTTP %d: %s", resp.StatusCode, truncateRunes(string(respBytes), 400))
	}
	if len(parsed.Choices) == 0 {
		return ChatResponse{}, errors.New("OpenRouter returned no choices")
	}

	choice := parsed.Choices[0]
	return ChatResponse{
		Message:      choice.Message,
		FinishReason: choice.FinishReason,
	}, nil
}
