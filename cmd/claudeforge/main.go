// Command claudeforge is the ClaudeForge CLI and hook handler.
package main

import (
	"os"

	"github.com/MohammedAhmedHosein/claudeforge/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], cli.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv}))
}
