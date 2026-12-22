//go:build !windows

package cli

import (
	"syscall"
)

// execClaude replaces the claudeforge process with claude, so the terminal, signals and exit code
// belong to Claude Code exactly as if it had been started directly.
func execClaude(path string, args []string, io IO) int {
	err := syscall.Exec(path, append([]string{"claude"}, args...), syscall.Environ())
	return Fail(io, "could not start claude: %v", err)
}
