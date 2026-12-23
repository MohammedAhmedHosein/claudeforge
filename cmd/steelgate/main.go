// Command steelgate is the Steelgate CLI and hook handler.
package main

import (
	"os"

	"github.com/MohammedAhmedHosein/steelgate/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], cli.IO{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv}))
}
