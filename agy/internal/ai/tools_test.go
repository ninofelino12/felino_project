package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestToolDefinitions(t *testing.T) {
	defs := ToolDefinitions()
	want := map[string]bool{
		"read_file":        false,
		"write_file":       false,
		"list_files":       false,
		"run_command":      false,
		"get_project_info": false,
	}

	if len(defs) != len(want) {
		t.Fatalf("expected %d tool definitions, got %d", len(want), len(defs))
	}
	for _, d := range defs {
		if d.Type != "function" {
			t.Errorf("tool %s: expected type=function, got %q", d.Function.Name, d.Type)
		}
		if _, ok := want[d.Function.Name]; !ok {
			t.Errorf("unexpected tool definition: %s", d.Function.Name)
			continue
		}
		if d.Function.Description == "" {
			t.Errorf("tool %s: description is empty", d.Function.Name)
		}
		if d.Function.Parameters == nil || d.Function.Parameters["type"] != "object" {
			t.Errorf("tool %s: parameters schema must be an object", d.Function.Name)
		}
		want[d.Function.Name] = true
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("missing tool definition: %s", name)
		}
	}
}

func TestFileToolsAndWorkspaceBoundary(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("top secret"), 0o644); err != nil {
		t.Fatalf("seed outside file: %v", err)
	}

	// Create a symlink inside workspace pointing outside.
	symlinkPath := filepath.Join(root, "escape_link")
	if err := os.Symlink(outside, symlinkPath); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	// Create a sibling directory sharing the workspace prefix.
	siblingDir := root + "-sibling"
	if err := os.MkdirAll(siblingDir, 0o755); err != nil {
		t.Fatalf("create sibling dir: %v", err)
	}
	defer os.RemoveAll(siblingDir)
	siblingFile := filepath.Join(siblingDir, "peek.txt")
	if err := os.WriteFile(siblingFile, []byte("nope"), 0o644); err != nil {
		t.Fatalf("seed sibling file: %v", err)
	}

	tb, err := NewToolbox(root)
	if err != nil {
		t.Fatalf("NewToolbox: %v", err)
	}

	// Write & read inside workspace.
	if _, err := tb.WriteFile("notes/hello.md", "# Hello\nworld"); err != nil {
		t.Fatalf("WriteFile inside workspace failed: %v", err)
	}
	got, err := tb.ReadFile("notes/hello.md")
	if err != nil {
		t.Fatalf("ReadFile inside workspace failed: %v", err)
	}
	if got != "# Hello\nworld" {
		t.Fatalf("unexpected file content: %q", got)
	}

	// List files non-recursive & recursive.
	listed, err := tb.ListFiles(".", false)
	if err != nil {
		t.Fatalf("ListFiles failed: %v", err)
	}
	if !strings.Contains(listed, "notes/") {
		t.Errorf("expected notes/ in listing, got:\n%s", listed)
	}
	rec, err := tb.ListFiles(".", true)
	if err != nil {
		t.Fatalf("recursive ListFiles failed: %v", err)
	}
	if !strings.Contains(rec, "notes/hello.md") {
		t.Errorf("expected notes/hello.md in recursive listing, got:\n%s", rec)
	}

	// Reject workspace escape attempts.
	escapePaths := []string{
		"../outside.txt",
		"notes/../../outside.txt",
		outsideFile,
		siblingFile,
		"escape_link/secret.txt",
		"escape_link/new.txt",
	}
	for _, p := range escapePaths {
		if _, err := tb.ReadFile(p); err == nil {
			t.Errorf("ReadFile(%q) should have been rejected", p)
		}
		if _, err := tb.WriteFile(p, "pwn"); err == nil {
			t.Errorf("WriteFile(%q) should have been rejected", p)
		}
		if _, err := tb.ListFiles(p, false); err == nil {
			t.Errorf("ListFiles(%q) should have been rejected", p)
		}
	}

	// Verify outside file untouched.
	after, _ := os.ReadFile(outsideFile)
	if string(after) != "top secret" {
		t.Fatalf("outside file was modified: %q", string(after))
	}
}

func TestRunCommandAndOutputCap(t *testing.T) {
	root := t.TempDir()
	tb, err := NewToolbox(root)
	if err != nil {
		t.Fatalf("NewToolbox: %v", err)
	}

	out, err := tb.RunCommand(context.Background(), "printf 'hello world'")
	if err != nil {
		t.Fatalf("RunCommand failed: %v", err)
	}
	if out != "hello world" {
		t.Fatalf("expected 'hello world', got %q", out)
	}

	// Output > 6000 chars should be capped.
	longCmd := "awk 'BEGIN { for (i = 0; i < 8000; i++) printf \"a\" }'"
	capped, err := tb.RunCommand(context.Background(), longCmd)
	if err != nil {
		t.Fatalf("RunCommand long output failed: %v", err)
	}
	if !strings.Contains(capped, "truncated to 6000 chars") {
		t.Errorf("expected truncation notice in output (len=%d)", utf8.RuneCountInString(capped))
	}
	// Ensure the kept body is at most 6000 runes before the notice line.
	parts := strings.SplitN(capped, "\n... (truncated", 2)
	if utf8.RuneCountInString(parts[0]) != MaxCommandOutputChars {
		t.Errorf("expected %d runes before notice, got %d", MaxCommandOutputChars, utf8.RuneCountInString(parts[0]))
	}
}

func TestGetProjectInfo(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/demo\n\ngo 1.23\n"), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	tb, err := NewToolbox(root)
	if err != nil {
		t.Fatalf("NewToolbox: %v", err)
	}
	raw, err := tb.GetProjectInfo()
	if err != nil {
		t.Fatalf("GetProjectInfo failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("invalid JSON from GetProjectInfo: %v", err)
	}
	if parsed["go_module"] != "example.com/demo" {
		t.Errorf("expected go_module=example.com/demo, got %v", parsed["go_module"])
	}
}

type mockChatClient struct {
	calls int
	fn    func(call int, req ChatRequest) (ChatResponse, error)
}

func (m *mockChatClient) Chat(_ context.Context, req ChatRequest) (ChatResponse, error) {
	m.calls++
	return m.fn(m.calls, req)
}

func TestAgentStopsAfterMaxToolRounds(t *testing.T) {
	root := t.TempDir()
	tb, err := NewToolbox(root)
	if err != nil {
		t.Fatalf("NewToolbox: %v", err)
	}

	mock := &mockChatClient{
		fn: func(call int, _ ChatRequest) (ChatResponse, error) {
			return ChatResponse{
				Message: Message{
					Role:    "assistant",
					Content: "still working",
					ToolCalls: []ToolCall{
						{
							ID:   "tc",
							Type: "function",
							Function: ToolCallFunction{
								Name:      "list_files",
								Arguments: `{"path":"."}`,
							},
						},
					},
				},
			}, nil
		},
	}

	agent := NewAgent(mock, "mock-model", tb)
	res, err := agent.Run(context.Background(), nil, "loop forever")
	if err != nil {
		t.Fatalf("Agent.Run returned unexpected error: %v", err)
	}
	if !res.HitRoundLimit {
		t.Fatalf("expected HitRoundLimit=true")
	}
	if res.RoundsUsed != MaxToolRounds {
		t.Fatalf("expected %d tool rounds, got %d", MaxToolRounds, res.RoundsUsed)
	}
	if !strings.Contains(res.Reply, "still working") {
		t.Errorf("expected reply to retain last content, got %q", res.Reply)
	}
}

func TestAgentFailingToolReturnsErrorToModel(t *testing.T) {
	root := t.TempDir()
	tb, err := NewToolbox(root)
	if err != nil {
		t.Fatalf("NewToolbox: %v", err)
	}

	var sawToolError bool
	mock := &mockChatClient{
		fn: func(call int, req ChatRequest) (ChatResponse, error) {
			if call == 1 {
				return ChatResponse{
					Message: Message{
						Role: "assistant",
						ToolCalls: []ToolCall{
							{
								ID:   "tc1",
								Type: "function",
								Function: ToolCallFunction{
									Name:      "read_file",
									Arguments: `{"path":"../escape.txt"}`,
								},
							},
						},
					},
				}, nil
			}
			for _, msg := range req.Messages {
				if msg.Role == "tool" && strings.Contains(msg.Content, "escapes workspace") {
					sawToolError = true
				}
			}
			return ChatResponse{
				Message: Message{
					Role:    "assistant",
					Content: "I could not read outside the workspace.",
				},
			}, nil
		},
	}

	agent := NewAgent(mock, "mock-model", tb)
	res, err := agent.Run(context.Background(), nil, "read ../escape.txt")
	if err != nil {
		t.Fatalf("Agent.Run failed: %v", err)
	}
	if !sawToolError {
		t.Fatalf("expected model to receive tool error message")
	}
	if res.RoundsUsed != 1 {
		t.Fatalf("expected 1 tool round, got %d", res.RoundsUsed)
	}
	if res.HitRoundLimit {
		t.Fatalf("did not expect HitRoundLimit")
	}
}
