package cli

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/MohammedAhmedHosein/claudeforge/internal/compress"
	"github.com/MohammedAhmedHosein/claudeforge/internal/env"
	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

func init() {
	Register(&Command{Name: "run", Summary: "run a command and print shortened output (errors kept, full output saved)", Run: runCommand})
}

func runCommand(io IO, args []string) int {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(io.Stderr, "usage: claudeforge run -- <command> [args...]")
		return ExitUsage
	}
	var cmd *exec.Cmd
	command := strings.Join(args, " ")
	switch {
	case len(args) > 1:
		cmd = exec.Command(args[0], args[1:]...)
	case runtime.GOOS == "windows":
		cmd = exec.Command("cmd", "/C", args[0])
	default:
		cmd = exec.Command("sh", "-c", args[0])
	}
	cmd.Stdin = io.Stdin
	output, err := cmd.CombinedOutput()
	code := 0
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	case err != nil:
		return Fail(io, "could not run %s: %v", args[0], err)
	}
	home := env.ForgeHome(io.Getenv)
	text, ok, saveErr := compress.Compress(filepath.Join(home, "outputs"), string(output), command)
	if saveErr != nil || !ok {
		io.Stdout.Write(output)
		return code
	}
	if db, err := store.Open(store.Path(home)); err == nil {
		db.LogCompression(io.Getenv("CLAUDE_SESSION_ID"), command, len(output), len(text), "run")
		db.Close()
	}
	fmt.Fprintln(io.Stdout, text)
	return code
}
