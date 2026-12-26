package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// CommandTimeout limits each run_command invocation.
	CommandTimeout = 120 * time.Second
	// MaxCommandOutputChars caps run_command output length.
	MaxCommandOutputChars = 6000
	// MaxReadFileChars caps read_file output length so prompts stay bounded.
	MaxReadFileChars = 20000
	// MaxListEntries caps the number of entries returned by list_files.
	MaxListEntries = 500
)

// Toolbox provides the workspace-scoped tools exposed to the AI agent.
type Toolbox struct {
	workspaceDir string
}

// NewToolbox creates a Toolbox strictly confined to workspaceDir.
func NewToolbox(workspaceDir string) (*Toolbox, error) {
	if strings.TrimSpace(workspaceDir) == "" {
		return nil, errors.New("workspace directory is empty")
	}
	abs, err := filepath.Abs(workspaceDir)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace path: %w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, fmt.Errorf("create workspace directory %q: %w", abs, err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err == nil {
		abs = real
	}
	return &Toolbox{workspaceDir: filepath.Clean(abs)}, nil
}

// WorkspaceDir returns the canonical workspace root path.
func (t *Toolbox) WorkspaceDir() string {
	return t.workspaceDir
}

// Definitions returns the JSON tool schemas for all five tools.
func ToolDefinitions() []ToolDefinition {
	return []ToolDefinition{
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "read_file",
				Description: "Read a text file inside the workspace directory.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Relative or absolute path inside the workspace.",
						},
					},
					"required":             []string{"path"},
					"additionalProperties": false,
				},
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "write_file",
				Description: "Write content to a file inside the workspace directory, creating parent directories if needed.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Relative or absolute path inside the workspace.",
						},
						"content": map[string]any{
							"type":        "string",
							"description": "Full text content to write to the file.",
						},
					},
					"required":             []string{"path", "content"},
					"additionalProperties": false,
				},
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "list_files",
				Description: "List files and directories inside a folder within the workspace.",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"path": map[string]any{
							"type":        "string",
							"description": "Directory path inside the workspace (defaults to '.').",
						},
						"recursive": map[string]any{
							"type":        "boolean",
							"description": "Whether to walk subdirectories recursively.",
						},
					},
					"additionalProperties": false,
				},
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "run_command",
				Description: "Run a shell command in the workspace directory (120s timeout, output capped at 6000 characters).",
				Parameters: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"command": map[string]any{
							"type":        "string",
							"description": "Shell command to run inside the workspace.",
						},
					},
					"required":             []string{"command"},
					"additionalProperties": false,
				},
			},
		},
		{
			Type: "function",
			Function: FunctionDef{
				Name:        "get_project_info",
				Description: "Return basic information about the workspace and Go project.",
				Parameters: map[string]any{
					"type":                 "object",
					"properties":           map[string]any{},
					"additionalProperties": false,
				},
			},
		},
	}
}

// Execute dispatches a tool call by name and returns its textual output or an error.
func (t *Toolbox) Execute(ctx context.Context, name, rawArgs string) (string, error) {
	if strings.TrimSpace(rawArgs) == "" {
		rawArgs = "{}"
	}

	switch name {
	case "read_file":
		var args struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
			return "", fmt.Errorf("invalid read_file arguments: %w", err)
		}
		return t.ReadFile(args.Path)

	case "write_file":
		var args struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
			return "", fmt.Errorf("invalid write_file arguments: %w", err)
		}
		return t.WriteFile(args.Path, args.Content)

	case "list_files":
		var args struct {
			Path      string `json:"path"`
			Recursive bool   `json:"recursive"`
		}
		if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
			return "", fmt.Errorf("invalid list_files arguments: %w", err)
		}
		return t.ListFiles(args.Path, args.Recursive)

	case "run_command":
		var args struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
			return "", fmt.Errorf("invalid run_command arguments: %w", err)
		}
		return t.RunCommand(ctx, args.Command)

	case "get_project_info":
		return t.GetProjectInfo()

	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

// ReadFile reads a file strictly inside the workspace directory.
func (t *Toolbox) ReadFile(target string) (string, error) {
	if strings.TrimSpace(target) == "" {
		return "", errors.New("path is required")
	}
	resolved, err := t.resolvePath(target)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return "", fmt.Errorf("read file %q: %w", target, err)
	}
	return truncateRunes(string(data), MaxReadFileChars), nil
}

// WriteFile writes content to a file strictly inside the workspace directory.
func (t *Toolbox) WriteFile(target, content string) (string, error) {
	if strings.TrimSpace(target) == "" {
		return "", errors.New("path is required")
	}
	resolved, err := t.resolvePath(target)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		return "", fmt.Errorf("create parent directory for %q: %w", target, err)
	}
	if err := os.WriteFile(resolved, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("write file %q: %w", target, err)
	}
	rel, _ := filepath.Rel(t.workspaceDir, resolved)
	return fmt.Sprintf("wrote %d bytes to %s", len(content), filepath.ToSlash(rel)), nil
}

// ListFiles lists entries in a directory strictly inside the workspace.
func (t *Toolbox) ListFiles(target string, recursive bool) (string, error) {
	if strings.TrimSpace(target) == "" {
		target = "."
	}
	resolved, err := t.resolvePath(target)
	if err != nil {
		return "", err
	}

	var entries []string
	if !recursive {
		dirEntries, readErr := os.ReadDir(resolved)
		if readErr != nil {
			return "", fmt.Errorf("list directory %q: %w", target, readErr)
		}
		for _, entry := range dirEntries {
			name := entry.Name()
			if entry.IsDir() {
				name += "/"
			}
			entries = append(entries, name)
			if len(entries) >= MaxListEntries {
				break
			}
		}
	} else {
		stopErr := errors.New("limit reached")
		walkErr := filepath.WalkDir(resolved, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == resolved {
				return nil
			}
			if d.IsDir() && d.Name() == ".git" {
				return filepath.SkipDir
			}
			rel, relErr := filepath.Rel(resolved, path)
			if relErr != nil {
				return relErr
			}
			item := filepath.ToSlash(rel)
			if d.IsDir() {
				item += "/"
			}
			entries = append(entries, item)
			if len(entries) >= MaxListEntries {
				return stopErr
			}
			return nil
		})
		if walkErr != nil && !errors.Is(walkErr, stopErr) {
			return "", fmt.Errorf("walk directory %q: %w", target, walkErr)
		}
	}

	sort.Strings(entries)
	if len(entries) == 0 {
		return "(empty directory)", nil
	}
	out := strings.Join(entries, "\n")
	if len(entries) >= MaxListEntries {
		out += fmt.Sprintf("\n... (truncated at %d entries)", MaxListEntries)
	}
	return out, nil
}

// RunCommand runs a shell command inside the workspace with a 120s timeout and
// caps combined stdout/stderr output at 6000 characters.
func (t *Toolbox) RunCommand(ctx context.Context, command string) (string, error) {
	if strings.TrimSpace(command) == "" {
		return "", errors.New("command is required")
	}

	cmdCtx, cancel := context.WithTimeout(ctx, CommandTimeout)
	defer cancel()

	shell := "sh"
	shellFlag := "-c"
	if runtime.GOOS == "windows" {
		shell = "cmd"
		shellFlag = "/C"
	}

	cmd := exec.CommandContext(cmdCtx, shell, shellFlag, command)
	cmd.Dir = t.workspaceDir
	cmd.Env = os.Environ()

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	runErr := cmd.Run()
	output := truncateRunes(buf.String(), MaxCommandOutputChars)

	if errors.Is(cmdCtx.Err(), context.DeadlineExceeded) {
		if output != "" {
			return output, fmt.Errorf("command timed out after %s", CommandTimeout)
		}
		return "", fmt.Errorf("command timed out after %s", CommandTimeout)
	}
	if runErr != nil {
		if output != "" {
			return fmt.Sprintf("%s\n(error: %v)", output, runErr), nil
		}
		return "", fmt.Errorf("command failed: %w", runErr)
	}
	if strings.TrimSpace(output) == "" {
		return "(no output)", nil
	}
	return output, nil
}

// GetProjectInfo returns structured summary information about the workspace.
func (t *Toolbox) GetProjectInfo() (string, error) {
	info := map[string]any{
		"workspace": t.workspaceDir,
		"name":      filepath.Base(t.workspaceDir),
		"go_os":     runtime.GOOS,
		"go_arch":   runtime.GOARCH,
	}

	topEntries, err := os.ReadDir(t.workspaceDir)
	if err == nil {
		files := make([]string, 0, len(topEntries))
		for _, e := range topEntries {
			name := e.Name()
			if name == ".env" {
				// Mention presence without reading secret values.
				files = append(files, name)
				continue
			}
			if e.IsDir() {
				name += "/"
			}
			files = append(files, name)
		}
		sort.Strings(files)
		info["top_level"] = files
	}

	if goMod, readErr := os.ReadFile(filepath.Join(t.workspaceDir, "go.mod")); readErr == nil {
		for _, line := range strings.Split(string(goMod), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "module ") {
				info["go_module"] = strings.TrimSpace(strings.TrimPrefix(trimmed, "module "))
			} else if strings.HasPrefix(trimmed, "go ") {
				info["go_version"] = strings.TrimSpace(strings.TrimPrefix(trimmed, "go "))
			}
		}
	}

	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal project info: %w", err)
	}
	return string(data), nil
}

// resolvePath converts target to a clean absolute path guaranteed to be inside
// the workspace directory, blocking .. traversals, outside absolute paths,
// sibling prefix tricks, and symlinks pointing outside the workspace.
func (t *Toolbox) resolvePath(target string) (string, error) {
	cleaned := filepath.Clean(target)
	var candidate string
	if filepath.IsAbs(cleaned) {
		candidate = cleaned
	} else {
		candidate = filepath.Join(t.workspaceDir, cleaned)
	}
	candidate = filepath.Clean(candidate)

	if !isWithinDir(t.workspaceDir, candidate) {
		return "", fmt.Errorf("path %q escapes workspace", target)
	}

	// If candidate itself is a symlink (even a dangling one), verify its target stays inside.
	if linfo, err := os.Lstat(candidate); err == nil && linfo.Mode()&os.ModeSymlink != 0 {
		resolved, evalErr := filepath.EvalSymlinks(candidate)
		if evalErr != nil {
			linkTarget, readErr := os.Readlink(candidate)
			if readErr != nil {
				return "", fmt.Errorf("path %q is an unreadable symlink", target)
			}
			if !filepath.IsAbs(linkTarget) {
				linkTarget = filepath.Join(filepath.Dir(candidate), linkTarget)
			}
			resolved = filepath.Clean(linkTarget)
		}
		if !isWithinDir(t.workspaceDir, resolved) {
			return "", fmt.Errorf("path %q escapes workspace via symlink", target)
		}
		return resolved, nil
	}

	// Walk upward to the deepest existing ancestor to resolve symlinks in parent directories.
	existing := candidate
	var tail []string
	for {
		_, err := os.Lstat(existing)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("stat path %q: %w", target, err)
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			break
		}
		tail = append(tail, filepath.Base(existing))
		existing = parent
	}

	realExisting, err := filepath.EvalSymlinks(existing)
	if err != nil {
		// Fall back to lexical check when ancestor cannot be evaluated (e.g. broken symlink).
		return "", fmt.Errorf("path %q cannot be resolved safely: %w", target, err)
	}

	resolved := realExisting
	for i := len(tail) - 1; i >= 0; i-- {
		resolved = filepath.Join(resolved, tail[i])
	}
	resolved = filepath.Clean(resolved)

	if !isWithinDir(t.workspaceDir, resolved) {
		return "", fmt.Errorf("path %q escapes workspace", target)
	}
	return resolved, nil
}

func isWithinDir(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

func truncateRunes(s string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxChars {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxChars]) + fmt.Sprintf("\n... (truncated to %d chars)", maxChars)
}
