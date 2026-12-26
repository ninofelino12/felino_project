package config

import (
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
}

func Load() Config {
	for _, p := range []string{"../.env", ".env"} {
		_ = godotenv.Load(p)
	}
	url := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	return Config{DatabaseURL: url}
}