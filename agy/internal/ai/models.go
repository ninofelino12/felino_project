package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// ModelOption represents a selectable OpenRouter model.
type ModelOption struct {
	ID            string
	Name          string
	ContextLength int
	IsFree        bool
}

// ModelLister fetches available free models from a provider.
type ModelLister interface {
	ListFreeModels(ctx context.Context) ([]ModelOption, error)
}

// DefaultFreeModels is a curated fallback list used if live fetching fails.
var DefaultFreeModels = []ModelOption{
	{ID: "openrouter/free", Name: "OpenRouter Free Models Router", ContextLength: 0, IsFree: true},
	{ID: "meta-llama/llama-3.3-70b-instruct:free", Name: "Meta: Llama 3.3 70B Instruct (free)", ContextLength: 131072, IsFree: true},
	{ID: "google/gemma-3-27b-it:free", Name: "Google: Gemma 3 27B (free)", ContextLength: 131072, IsFree: true},
	{ID: "mistralai/mistral-small-3.1-24b-instruct:free", Name: "Mistral Small 3.1 24B (free)", ContextLength: 128000, IsFree: true},
	{ID: "qwen/qwen-2.5-coder-32b-instruct:free", Name: "Qwen2.5 Coder 32B Instruct (free)", ContextLength: 32768, IsFree: true},
	{ID: "deepseek/deepseek-r1-0528:free", Name: "DeepSeek R1 0528 (free)", ContextLength: 163840, IsFree: true},
}

type openRouterModelsResponse struct {
	Data []struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ContextLength int    `json:"context_length"`
		Pricing       struct {
			Prompt     string `json:"prompt"`
			Completion string `json:"completion"`
		} `json:"pricing"`
	} `json:"data"`
}

// ListFreeModels fetches the OpenRouter catalog and returns only free models.
func (c *OpenRouterClient) ListFreeModels(ctx context.Context) ([]ModelOption, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("build models request: %w", err)
	}
	if c.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	httpReq.Header.Set("X-Title", "Neon Markdown Notes")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("fetch OpenRouter models: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("read OpenRouter models response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("OpenRouter models HTTP %d: %s", resp.StatusCode, truncateRunes(string(body), 300))
	}

	var parsed openRouterModelsResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode OpenRouter models response: %w", err)
	}

	models := make([]ModelOption, 0)
	for _, item := range parsed.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		if !isFreeModel(id, item.Pricing.Prompt, item.Pricing.Completion) {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = id
		}
		models = append(models, ModelOption{
			ID:            id,
			Name:          name,
			ContextLength: item.ContextLength,
			IsFree:        true,
		})
	}

	sort.Slice(models, func(i, j int) bool {
		// Pin the official auto-router at the top if present.
		if models[i].ID == "openrouter/free" {
			return true
		}
		if models[j].ID == "openrouter/free" {
			return false
		}
		return models[i].ID < models[j].ID
	})

	if len(models) == 0 {
		return nil, fmt.Errorf("no free models returned by OpenRouter")
	}
	return models, nil
}

func isFreeModel(id, promptPrice, completionPrice string) bool {
	if strings.HasSuffix(id, ":free") || id == "openrouter/free" {
		return true
	}
	p, pErr := parsePrice(promptPrice)
	c, cErr := parsePrice(completionPrice)
	return pErr == nil && cErr == nil && p == 0 && c == 0
}

func parsePrice(raw string) (float64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return -1, fmt.Errorf("empty price")
	}
	return strconv.ParseFloat(trimmed, 64)
}
