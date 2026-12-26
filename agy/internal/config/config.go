package config

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

// DefaultAIModel is used when OPENROUTER_MODEL (and AI_MODEL) are not set.
const DefaultAIModel = "openrouter/free"

// DefaultOpenRouterBaseURL is the default OpenRouter API endpoint.
const DefaultOpenRouterBaseURL = "https://openrouter.ai/api/v1"

// Config holds runtime settings loaded from .env files and environment variables.
type Config struct {
	DatabaseURL      string
	OpenRouterAPIKey string
	OpenRouterModel  string
	OpenRouterURL    string
	WorkspaceDir     string
}

// Load reads .env from the current folder and then the parent folder (without
// overwriting variables already present in the environment) and returns Config.
func Load() (Config, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return Config{}, err
	}
	return LoadFromDir(cwd), nil
}

// LoadFromDir loads configuration relative to dir, checking dir/.env and its parent/.env.
// Already-set environment variables take precedence, and dir/.env takes precedence over parent/.env.
func LoadFromDir(dir string) Config {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}

	// godotenv.Load does not override already-set env vars, so loading current dir
	// before parent dir gives current dir higher priority while keeping process env highest.
	envPaths := []string{
		filepath.Join(absDir, ".env"),
		filepath.Join(filepath.Dir(absDir), ".env"),
	}
	for _, p := range envPaths {
		if info, statErr := os.Stat(p); statErr == nil && !info.IsDir() {
			_ = godotenv.Load(p)
		}
	}

	model := strings.TrimSpace(os.Getenv("OPENROUTER_MODEL"))
	if model == "" {
		model = strings.TrimSpace(os.Getenv("AI_MODEL"))
	}
	if model == "" {
		model = DefaultAIModel
	}

	baseURL := strings.TrimSpace(os.Getenv("OPENROUTER_BASE_URL"))
	if baseURL == "" {
		baseURL = DefaultOpenRouterBaseURL
	}

	workspace := strings.TrimSpace(os.Getenv("WORKSPACE_DIR"))
	if workspace == "" {
		workspace = filepath.Join(absDir, "workspace")
	} else if !filepath.IsAbs(workspace) {
		workspace = filepath.Join(absDir, workspace)
	}
	workspace = filepath.Clean(workspace)
	_ = os.MkdirAll(workspace, 0o755)

	return Config{
		DatabaseURL:      strings.TrimSpace(os.Getenv("DATABASE_URL")),
		OpenRouterAPIKey: strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY")),
		OpenRouterModel:  model,
		OpenRouterURL:    strings.TrimRight(baseURL, "/"),
		WorkspaceDir:     workspace,
	}
}
