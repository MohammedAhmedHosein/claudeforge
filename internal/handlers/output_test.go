package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
)

func TestLongBashOutputIsShortenedAndKeepsItsShape(t *testing.T) {
	var lines []string
	for i := 0; i < 900; i++ {
		lines = append(lines, fmt.Sprintf("   ✓ case %d", i))
	}
	stdout := strings.Join(lines, "\n") + "\nError: boom\n"
	input := map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "npm test"},
		"tool_response": map[string]any{"stdout": stdout, "stderr": "", "interrupted": false, "isImage": false}}
	data, _ := json.Marshal(input)
	var out bytes.Buffer
	home := t.TempDir()
	hook.Run("post-tool-use", bytes.NewReader(data), &out, &bytes.Buffer{}, home, func(string) string { return "" })
	var parsed struct {
		Specific struct {
			Updated map[string]any `json:"updatedToolOutput"`
		} `json:"hookSpecificOutput"`
	}
	json.Unmarshal(out.Bytes(), &parsed)
	got := parsed.Specific.Updated
	if got == nil || !strings.Contains(got["stdout"].(string), "Error: boom") || len(got["stdout"].(string)) > 600 {
		t.Fatalf("not shortened correctly: %s", out.String())
	}
	for _, key := range []string{"stderr", "interrupted", "isImage"} {
		if _, ok := got[key]; !ok {
			t.Errorf("output shape lost %s", key)
		}
	}
	short := map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": "ls"}, "tool_response": map[string]any{"stdout": "a\nb\n"}}
	data, _ = json.Marshal(short)
	out.Reset()
	hook.Run("post-tool-use", bytes.NewReader(data), &out, &bytes.Buffer{}, home, func(string) string { return "" })
	if strings.Contains(out.String(), "updatedToolOutput") {
		t.Fatalf("short output was rewritten: %s", out.String())
	}
}
