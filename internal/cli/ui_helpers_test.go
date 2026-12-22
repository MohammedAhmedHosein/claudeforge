package cli

import (
	"os"

	"github.com/MohammedAhmedHosein/claudeforge/internal/tui"
)

func writeExec(path, body string) error { return os.WriteFile(path, []byte(body), 0o755) }

func tuiSession(id, dir string) tui.Session { return tui.Session{ID: id, Cwd: dir} }
