package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"neon-markdown-notes/internal/db"
)

var unsafeFilenameChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// SanitizeFilename converts a note title into a safe .md filename.
// Unsafe characters are replaced with underscores.
func SanitizeFilename(title string) string {
	name := strings.TrimSpace(title)
	name = strings.TrimSuffix(name, ".md")
	name = unsafeFilenameChars.ReplaceAllString(name, "_")
	name = strings.Trim(name, "._-")
	if name == "" {
		name = "note"
	}
	return name + ".md"
}

// ExportNote writes a note to dir/<sanitized-title>.md and returns the full output path.
func ExportNote(dir string, note db.Note) (string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "workspace"
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create export dir %s: %w", dir, err)
	}
	filename := SanitizeFilename(note.Title)
	outPath := filepath.Join(dir, filename)

	content := note.Content
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("export note to %s: %w", outPath, err)
	}
	return outPath, nil
}
