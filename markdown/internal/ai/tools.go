package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// workspace is the folder the agent works in. Set AI_WORKSPACE to change it.
var workspace = "."

func init() {
	if p := os.Getenv("AI_WORKSPACE"); p != "" {
		if abs, err := filepath.Abs(p); err == nil {
			workspace = abs
		}
	}
	workspace = filepath.Clean(workspace)
}

// Tools are the functions the model can call. Each one is registered once and
// the same list is sent to OpenRouter in every request.

var builtin = []Tool{
	{
		Name:        "read_file",
		Description: "Read a text file from the workspace. Path is relative to the project folder. Returns up to 200 lines.",
		Parameters:  schemaObject(map[string]any{"path": schemaString("File to read, for example main.go"), "max_lines": schemaInt("Max lines to return, default 200")}, "path"),
		Handler:     readFileTool,
	},
	{
		Name:        "write_file",
		Description: "Create or overwrite a file in the workspace. Parent folders are created if missing.",
		Parameters:  schemaObject(map[string]any{"path": schemaString("File to write, for example app/main.go"), "content": schemaString("Full file content")}, "path", "content"),
		Handler:     writeFileTool,
	},
	{
		Name:        "list_files",
		Description: "List files and folders in a workspace folder, one per line.",
		Parameters:  schemaObject(map[string]any{"path": schemaString("Folder to list, use '.' for the project root")}, "path"),
		Handler:     listFilesTool,
	},
	{
		Name:        "run_command",
		Description: "Run a shell command in the workspace, for example go build ./... or go test ./... . Output is capped at 6000 characters.",
		Parameters:  schemaObject(map[string]any{"command": schemaString("Command to run, for example 'go build ./...'")}, "command"),
		Handler:     runCommandTool,
	},
	{
		Name:        "get_project_info",
		Description: "Show the project name, the main files and the current date. Use this to see what the app is built with.",
		Parameters:  schemaObject(map[string]any{}, ""),
		Handler:     projectInfoTool,
	},
}

func toolSpecs() []json.RawMessage {
	out := make([]json.RawMessage, 0, len(builtin))
	for _, t := range builtin {
		fn, _ := json.Marshal(map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"parameters":  t.Parameters,
		})
		out = append(out, mustJSON(map[string]any{"type": "function", "function": json.RawMessage(fn)}))
	}
	return out
}

func toolByName(name string) (*Tool, bool) {
	for i := range builtin {
		if builtin[i].Name == name {
			return &builtin[i], true
		}
	}
	return nil, false
}

func runTool(ctx context.Context, name, argsJSON string) (string, error) {
	t, ok := toolByName(name)
	if !ok {
		return "", fmt.Errorf("unknown tool %q", name)
	}
	var args json.RawMessage = json.RawMessage("{}")
	if strings.TrimSpace(argsJSON) != "" {
		args = json.RawMessage(argsJSON)
	}
	return t.Handler(ctx, args)
}

func schemaObject(props map[string]any, required ...string) json.RawMessage {
	schema := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	schema["additionalProperties"] = false
	return mustJSON(schema)
}

func schemaString(desc string) any {
	return map[string]any{"type": "string", "description": desc}
}

func schemaInt(desc string) any {
	return map[string]any{"type": "integer", "description": desc}
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}

func readFileTool(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		Path     string `json:"path"`
		MaxLines int    `json:"max_lines"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.Path) == "" {
		return "", fmt.Errorf("path is required")
	}
	if in.MaxLines <= 0 {
		in.MaxLines = 200
	}
	if in.MaxLines > 2000 {
		in.MaxLines = 2000
	}
	data, err := os.ReadFile(resolve(in.Path))
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", in.Path, err)
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) > in.MaxLines {
		lines = lines[:in.MaxLines]
	}
	out := strings.Join(lines, "\n")
	if len(data) > 20000 {
		out = out + "\n\n[truncated at 20000 characters]"
	}
	return out, nil
}

func writeFileTool(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.Path) == "" {
		return "", fmt.Errorf("path is required")
	}
	abs := resolve(in.Path)
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(abs, []byte(in.Content), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("wrote %s (%d bytes)", in.Path, len(in.Content)), nil
}

func listFilesTool(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", err
	}
	if strings.TrimSpace(in.Path) == "" {
		in.Path = "."
	}
	entries, err := os.ReadDir(resolve(in.Path))
	if err != nil {
		return "", err
	}
	lines := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			lines = append(lines, e.Name()+"/")
		} else {
			lines = append(lines, e.Name())
		}
	}
	return strings.Join(lines, "\n"), nil
}

func runCommandTool(ctx context.Context, raw json.RawMessage) (string, error) {
	var in struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", err
	}
	cmd := strings.TrimSpace(in.Command)
	if cmd == "" {
		return "", fmt.Errorf("command is required")
	}
	// Allow a short timeout so the agent cannot hang the app.
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmdObj := exec.CommandContext(ctx, "bash", "-lc", cmd)
	cmdObj.Dir = workspace
	cmdObj.Env = append(os.Environ(), "OPENROUTER_API_KEY="+"")
	out, err := cmdObj.CombinedOutput()
	text := string(out)
	if len(text) > 6000 {
		text = text[:6000] + "\n[output truncated]"
	}
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return text + "\n[command timed out]", nil
		}
		return text + fmt.Sprintf("\n[exit error: %v]", err), nil
	}
	return text, nil
}

func projectInfoTool(ctx context.Context, raw json.RawMessage) (string, error) {
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		mod, _ = os.ReadFile("package.json")
	}
	name := "unknown"
	root := ""
	if len(mod) > 0 {
		first := strings.SplitN(string(mod), "\n", 3)
		if len(first) > 0 {
			name = strings.TrimSpace(strings.TrimPrefix(first[0], "module"))
		}
	}
	entries, _ := os.ReadDir(workspace)
	var files []string
	for _, e := range entries {
		if !e.IsDir() {
			files = append(files, e.Name())
		}
	}
	root = filepath.Base(workspace)
	return fmt.Sprintf("project %q at %s\ndate %s\ntop-level files: %s\n\n%s",
		name, root, time.Now().Format("2006-01-02"), strings.Join(files, ", "), string(mod)), nil
}

func resolve(p string) string {
	if p == "" {
		p = "."
	}
	abs, err := filepath.Abs(filepath.Join(workspace, p))
	if err != nil {
		return p
	}
	if !strings.HasPrefix(abs, workspace) {
		// stay inside the project folder
		return filepath.Join(workspace, filepath.Base(p))
	}
	return abs
}