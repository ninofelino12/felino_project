package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestToolsRunInTempWorkspace(t *testing.T) {
	old := workspace
	t.Cleanup(func() { workspace = old })
	dir := t.TempDir()
	workspace = dir

	if out, err := runTool(context.Background(), "write_file", `{"path":"sub/a.txt","content":"hello\nworld"}`); err != nil || out == "" {
		t.Fatalf("write_file: %v %q", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "sub/a.txt"))
	if err != nil || string(data) != "hello\nworld" {
		t.Fatalf("file content = %q, err %v", data, err)
	}
	if out, err := runTool(context.Background(), "read_file", `{"path":"sub/a.txt"}`); err != nil || out != "hello\nworld" {
		t.Fatalf("read_file = %q, %v", out, err)
	}
	if out, err := runTool(context.Background(), "list_files", `{"path":"sub"}`); err != nil || out != "a.txt" {
		t.Fatalf("list_files = %q, %v", out, err)
	}
	// path traversal must be blocked
	if _, err := runTool(context.Background(), "read_file", `{"path":"../../etc/passwd"}`); err == nil {
		t.Fatal("expected an error for a path outside the workspace")
	}
}

func TestRunCommand(t *testing.T) {
	old := workspace
	t.Cleanup(func() { workspace = old })
	dir := t.TempDir()
	workspace = dir
	out, err := runTool(context.Background(), "run_command", `{"command":"echo hi"}`)
	if err != nil || out != "hi\n" {
		t.Fatalf("echo -> %q, %v", out, err)
	}
	if _, err := runTool(context.Background(), "run_command", `{"command":"exit 3"}`); err != nil {
		t.Fatalf("expected a non-nil result for a failing command, got %v", err)
	}
}

func TestToolSpecsValid(t *testing.T) {
	specs := toolSpecs()
	if len(specs) != len(builtin) {
		t.Fatalf("got %d specs, want %d", len(specs), len(builtin))
	}
	names := map[string]bool{}
	for _, s := range specs {
		var wrapper struct {
			Type string `json:"type"`
			Function struct {
				Name        string          `json:"name"`
				Parameters  json.RawMessage `json:"parameters"`
			} `json:"function"`
		}
		if err := json.Unmarshal(s, &wrapper); err != nil {
			t.Fatalf("bad spec %s: %v", s, err)
		}
		if wrapper.Type != "function" || wrapper.Function.Name == "" {
			t.Fatalf("bad spec: %s", s)
		}
		if wrapper.Function.Parameters == nil || string(wrapper.Function.Parameters) == "{}" {
			t.Fatalf("spec %s has no parameters schema", wrapper.Function.Name)
		}
		names[wrapper.Function.Name] = true
	}
	for _, b := range builtin {
		if !names[b.Name] {
			t.Fatalf("missing tool %s in specs", b.Name)
		}
	}
}