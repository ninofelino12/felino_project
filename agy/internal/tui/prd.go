package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"neon-markdown-notes/internal/db"
)

// BuildPRDPrompt builds the instruction sent to the AI agent to execute a PRD
// loaded from a database note row.
func BuildPRDPrompt(note db.Note, extraInstructions string, savedToFile bool) string {
	var b strings.Builder

	b.WriteString("Execute the following PRD inside the current workspace using your tools ")
	b.WriteString("(list_files, read_file, write_file, run_command, get_project_info).\n")
	b.WriteString("First inspect the workspace layout, then implement the requested files/code, ")
	b.WriteString("run relevant build/test checks, and finish with a concise summary of what you built and verified.\n")
	if savedToFile {
		b.WriteString("Note: this PRD has also been saved to PRD.md in the workspace folder.\n")
	}

	if extra := strings.TrimSpace(extraInstructions); extra != "" {
		b.WriteString("\nAdditional user instructions:\n")
		b.WriteString(extra)
		b.WriteString("\n")
	}

	b.WriteString(fmt.Sprintf("\nSource database note: ID=%s, Title=%q\n", note.ID, note.Title))
	b.WriteString("\n--- BEGIN PRD ---\n")
	b.WriteString(note.Content)
	if !strings.HasSuffix(note.Content, "\n") {
		b.WriteString("\n")
	}
	b.WriteString("--- END PRD ---\n")

	return b.String()
}

// WritePRDFile saves a database note's content to PRD.md inside workspaceDir.
func WritePRDFile(workspaceDir string, note db.Note) (string, error) {
	if strings.TrimSpace(workspaceDir) == "" {
		workspaceDir = "workspace"
	}
	absDir, err := filepath.Abs(workspaceDir)
	if err != nil {
		return "", fmt.Errorf("resolve workspace dir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return "", fmt.Errorf("create workspace dir: %w", err)
	}
	outPath := filepath.Join(absDir, "PRD.md")
	content := note.Content
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write PRD.md: %w", err)
	}
	return outPath, nil
}
