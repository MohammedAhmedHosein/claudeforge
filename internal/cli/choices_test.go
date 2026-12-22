package cli

import (
	"flag"
	"io"
	"testing"

	"github.com/MohammedAhmedHosein/claudeforge/internal/setup"
)

func TestChoicesFromFlags(t *testing.T) {
	saved := setup.Choices{Rules: false, StatusLine: true, Spinner: true}
	parse := func(args ...string) *setup.Choices {
		flags := flag.NewFlagSet("install", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		choiceFlags(flags)
		if _, err := Parse(flags, args); err != nil {
			t.Fatal(err)
		}
		return choicesFromFlags(flags, func() setup.Choices { return saved })
	}
	if c := parse(); c != nil {
		t.Fatalf("no flags must keep the saved choices (nil), got %+v", c)
	}
	if c := parse("--no-spinner"); c == nil || *c != (setup.Choices{Rules: false, StatusLine: true, Spinner: false}) {
		t.Fatalf("--no-spinner changed more than the spinner: %+v", c)
	}
	if c := parse("--rules", "--statusline=false"); c == nil || *c != (setup.Choices{Rules: true, StatusLine: false, Spinner: true}) {
		t.Fatalf("two flags: %+v", c)
	}
}
