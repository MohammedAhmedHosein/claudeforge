// Command steelgate is the Steelgate CLI and hook handler.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/MohammedAhmedHosein/steelgate/internal/cli"
)

func main() {
	formerName(os.Args)
	os.Exit(cli.Main(os.Args[1:], cli.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv}))
}

// formerName keeps installs from before the rename working until 0.5.0: Steelgate was called
// ClaudeForge, so the old environment variables still count, and running it as `claudeforge` works
// with a one-line notice (never for hooks or the status line, whose output Claude Code reads).
func formerName(args []string) {
	for _, name := range []string{"HOME", "STYLE", "MARKETPLACE", "API_URL", "BASE_URL"} {
		if os.Getenv("STEELGATE_"+name) == "" && os.Getenv("CLAUDEFORGE_"+name) != "" {
			os.Setenv("STEELGATE_"+name, os.Getenv("CLAUDEFORGE_"+name))
		}
	}
	if strings.TrimSuffix(strings.ToLower(filepath.Base(args[0])), ".exe") != "claudeforge" {
		return
	}
	if len(args) > 1 && (args[1] == "hook" || args[1] == "statusline") {
		return
	}
	fmt.Fprintln(os.Stderr, "claudeforge is now called steelgate: use `steelgate` (the old name works until 0.5.0)")
}
