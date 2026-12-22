package cli

import (
	"bytes"
	"flag"
	"strings"
	"testing"
)

func run(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Main(args, IO{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Getenv: func(string) string { return "" }})
	return code, out.String(), errOut.String()
}

func TestVersion(t *testing.T) {
	code, out, _ := run("--version")
	if code != ExitOK || !strings.HasPrefix(out, "claudeforge ") {
		t.Fatalf("got %d %q", code, out)
	}
}

func TestUnknownCommandIsAUsageError(t *testing.T) {
	code, _, errOut := run("frobnicate")
	if code != ExitUsage || !strings.Contains(errOut, `unknown command "frobnicate"`) {
		t.Fatalf("got %d %q", code, errOut)
	}
}

func TestHelpListsRegisteredCommands(t *testing.T) {
	Register(&Command{Name: "zz-test", Summary: "test command", Run: func(IO, []string) int { return 7 }})
	defer delete(commands, "zz-test")
	_, out, _ := run("help")
	if !strings.Contains(out, "zz-test") {
		t.Fatalf("help does not list the command: %q", out)
	}
	if code, _, _ := run("zz-test"); code != 7 {
		t.Fatalf("command did not run, got %d", code)
	}
}

func TestParseAcceptsFlagsAnywhere(t *testing.T) {
	flags := flag.NewFlagSet("t", flag.ContinueOnError)
	yes := flags.Bool("yes", false, "")
	got, err := Parse(flags, []string{"restore", "name", "--yes", "--", "-literal"})
	if err != nil || !*yes || len(got) != 3 || got[1] != "name" || got[2] != "-literal" {
		t.Fatalf("got %v %v %v", got, *yes, err)
	}
}
