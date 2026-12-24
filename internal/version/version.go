// Package version holds build information set by the linker.
package version

import "fmt"

// Set with -ldflags "-X github.com/MohammedAhmedHosein/steelgate/internal/version.Version=..."
var (
	Version = "0.1.0-dev"
	Commit  = "none"
	Date    = "unknown"
)

// String is the one-line version shown to users.
func String() string {
	return fmt.Sprintf("steelgate %s (%s, %s)", Version, Commit, Date)
}
