package handlers

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/compress"
	"github.com/MohammedAhmedHosein/claudeforge/internal/hook"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

func init() {
	hook.Register("post-tool-use", hook.Handler{Name: "compress-output", Order: 50, Run: compressOutput})
}

// compressOutput replaces long Bash output with a shortened copy that keeps every error, warning
// and summary line; the full output is saved and its path is part of the text Claude sees.
func compressOutput(ctx *hook.Context) (*hook.Result, error) {
	if ctx.In.ToolName != "Bash" || len(ctx.In.ToolResponse) == 0 {
		return nil, nil
	}
	var response map[string]any
	if json.Unmarshal(ctx.In.ToolResponse, &response) != nil {
		return nil, nil
	}
	stdout, _ := response["stdout"].(string)
	if image, _ := response["isImage"].(bool); image || stdout == "" {
		return nil, nil
	}
	var input struct {
		Background bool `json:"run_in_background"`
	}
	json.Unmarshal(ctx.In.ToolInput, &input)
	if input.Background {
		return nil, nil
	}
	command := ctx.In.Command()
	text, ok, err := compress.Compress(filepath.Join(ctx.ForgeHome, "outputs"), stdout, command)
	if err != nil || !ok {
		return nil, err
	}
	response["stdout"] = text
	updated, err := json.Marshal(response)
	if err != nil {
		return nil, err
	}
	if db, err := store.Open(store.Path(ctx.ForgeHome)); err == nil {
		db.LogCompression(ctx.In.SessionID, strings.SplitN(command, "\n", 2)[0], len(stdout), len(text), "hook")
		db.Close()
	}
	return &hook.Result{UpdatedToolOutput: updated}, nil
}
