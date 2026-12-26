package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFromDirPrecedence(t *testing.T) {
	parent := t.TempDir()
	child := filepath.Join(parent, "app")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatalf("mkdir child: %v", err)
	}

	if err := os.WriteFile(filepath.Join(parent, ".env"), []byte("DATABASE_URL=postgres://parent/db\nOPENROUTER_MODEL=parent-model\n"), 0o600); err != nil {
		t.Fatalf("write parent .env: %v", err)
	}
	if err := os.WriteFile(filepath.Join(child, ".env"), []byte("DATABASE_URL=postgres://child/db\n"), 0o600); err != nil {
		t.Fatalf("write child .env: %v", err)
	}

	t.Setenv("DATABASE_URL", "")
	t.Setenv("OPENROUTER_MODEL", "")
	t.Setenv("AI_MODEL", "")
	_ = os.Unsetenv("DATABASE_URL")
	_ = os.Unsetenv("OPENROUTER_MODEL")
	_ = os.Unsetenv("AI_MODEL")

	cfg := LoadFromDir(child)
	if cfg.DatabaseURL != "postgres://child/db" {
		t.Errorf("expected child DATABASE_URL, got %q", cfg.DatabaseURL)
	}
	if cfg.OpenRouterModel != "parent-model" {
		t.Errorf("expected parent OPENROUTER_MODEL fallback, got %q", cfg.OpenRouterModel)
	}
}

func TestDefaultModelFallback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OPENROUTER_MODEL", "")
	t.Setenv("AI_MODEL", "")
	_ = os.Unsetenv("OPENROUTER_MODEL")
	_ = os.Unsetenv("AI_MODEL")

	cfg := LoadFromDir(dir)
	if cfg.OpenRouterModel != DefaultAIModel {
		t.Errorf("expected default model %q, got %q", DefaultAIModel, cfg.OpenRouterModel)
	}
}

func TestDefaultWorkspaceCreated(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WORKSPACE_DIR", "")
	_ = os.Unsetenv("WORKSPACE_DIR")

	cfg := LoadFromDir(dir)
	want := filepath.Join(dir, "workspace")
	if cfg.WorkspaceDir != want {
		t.Fatalf("expected WorkspaceDir=%q, got %q", want, cfg.WorkspaceDir)
	}
	info, err := os.Stat(want)
	if err != nil {
		t.Fatalf("expected workspace dir to be created: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("expected %q to be a directory", want)
	}
}
