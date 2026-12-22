//go:build windows

package cli

import (
	"errors"
	"os"
	"os/exec"
)

// execClaude runs claude attached to this console and returns its exit code (Windows has no exec).
func execClaude(path string, args []string, io IO) int {
	cmd := exec.Command(path, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		return exitErr.ExitCode()
	case err != nil:
		return Fail(io, "could not start claude: %v", err)
	}
	return 0
}
