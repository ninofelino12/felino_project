package config

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL     string
	OpenRouterKey   string
	OpenRouterModel string
}

func Load() Config {
	// Load shared .env from project root, then local .env.
	for _, p := range []string{"../.env", ".env"} {
		_ = godotenv.Load(p)
	}
	url := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	key := strings.TrimSpace(os.Getenv("OPENROUTER_API_KEY"))
	model := strings.TrimSpace(os.Getenv("OPENROUTER_MODEL"))
	if model == "" {
		model = "openai/gpt-4o-mini"
	}
	return Config{DatabaseURL: url, OpenRouterKey: key, OpenRouterModel: model}
}
