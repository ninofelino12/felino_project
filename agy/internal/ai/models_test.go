package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListFreeModelsFiltersPaidAndPinsRouter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": [
				{
					"id": "openai/gpt-4o",
					"name": "GPT-4o",
					"context_length": 128000,
					"pricing": {"prompt": "0.0000025", "completion": "0.00001"}
				},
				{
					"id": "z-org/free-by-price",
					"name": "Free By Price",
					"context_length": 32768,
					"pricing": {"prompt": "0", "completion": "0"}
				},
				{
					"id": "a-org/model:free",
					"name": "Free By Suffix",
					"context_length": 131072,
					"pricing": {"prompt": "0.0", "completion": "0.0"}
				},
				{
					"id": "openrouter/free",
					"name": "OpenRouter Free Router",
					"context_length": 0,
					"pricing": {"prompt": "0", "completion": "0"}
				}
			]
		}`))
	}))
	defer srv.Close()

	client := NewOpenRouterClient("", srv.URL)
	models, err := client.ListFreeModels(context.Background())
	if err != nil {
		t.Fatalf("ListFreeModels failed: %v", err)
	}
	if len(models) != 3 {
		t.Fatalf("expected 3 free models, got %d: %+v", len(models), models)
	}
	if models[0].ID != "openrouter/free" {
		t.Errorf("expected openrouter/free pinned first, got %q", models[0].ID)
	}
	if models[1].ID != "a-org/model:free" || models[2].ID != "z-org/free-by-price" {
		t.Errorf("unexpected order of free models: %+v", models)
	}
}

func TestAgentSetModel(t *testing.T) {
	root := t.TempDir()
	tb, err := NewToolbox(root)
	if err != nil {
		t.Fatalf("NewToolbox: %v", err)
	}

	var seenModel string
	mock := &mockChatClient{
		fn: func(_ int, req ChatRequest) (ChatResponse, error) {
			seenModel = req.Model
			return ChatResponse{Message: Message{Role: "assistant", Content: "hi"}}, nil
		},
	}

	agent := NewAgent(mock, "openrouter/free", tb)
	agent.SetModel("meta-llama/llama-3.3-70b-instruct:free")
	if agent.Model() != "meta-llama/llama-3.3-70b-instruct:free" {
		t.Fatalf("unexpected model: %q", agent.Model())
	}
	if _, err := agent.Run(context.Background(), nil, "hello"); err != nil {
		t.Fatalf("Agent.Run failed: %v", err)
	}
	if seenModel != "meta-llama/llama-3.3-70b-instruct:free" {
		t.Fatalf("expected request to use switched model, got %q", seenModel)
	}
}
