package config

import "os"

type Config struct {
	DatabaseURL string
	Port        string
}

func Load() Config {
	port := os.Getenv("ADMIN_PORT")
	if port == "" {
		port = os.Getenv("PORT")
	}
	if port == "" {
		port = "8081"
	}
	return Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Port:        port,
	}
}
