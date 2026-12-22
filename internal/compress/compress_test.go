package compress

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func sample(t testing.TB, name string) string {
	data, err := corpusFiles.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCorpusKeepsEveryImportantLine(t *testing.T) {
	for _, c := range Corpus {
		text := sample(t, c.File)
		short, _, ok := Shorten(text, c.Command)
		if !ok {
			t.Errorf("%s was not shortened", c.File)
			continue
		}
		for _, line := range c.Keep {
			if !strings.Contains(short, line) {
				t.Errorf("%s lost %q", c.File, line)
			}
		}
		if len(short)*4 > len(text) {
			t.Errorf("%s only went from %d to %d characters", c.File, len(text), len(short))
		}
	}
}

func TestProgressBarsAndPassingTestsGo(t *testing.T) {
	lines := []string{"[==========>         ] 45%", "##########"}
	for i := 0; i < 400; i++ {
		lines = append(lines, fmt.Sprintf("   ✓ case %d", i))
	}
	lines = append(lines, "Error: boom")
	short, _, ok := Shorten(strings.Join(lines, "\n"), "npm test")
	if !ok || strings.Contains(short, "45%") || strings.Contains(short, "##########") || strings.Contains(short, "case 7\n") || !strings.Contains(short, "Error: boom") {
		t.Fatalf("got %q", short)
	}
}

func TestOutputThatShouldBeLeftAlone(t *testing.T) {
	big := sample(t, "server.txt")
	if _, _, ok := Shorten("short output", "npm test"); ok {
		t.Error("short output was shortened")
	}
	for _, command := range []string{"cat app.log", "grep -n x app.log", "npm test | tail -50", "git show HEAD", "claudeforge catalog show x", "curl -s https://x"} {
		if _, _, ok := Shorten(big, command); ok {
			t.Errorf("%q output was shortened, but the user asked for every line", command)
		}
	}
	var distinct []string
	for i := 0; i < 120; i++ {
		distinct = append(distinct, fmt.Sprintf("fatal problem %s in a different place", strings.Repeat("x", i)))
	}
	if _, _, ok := Shorten(strings.Join(distinct, "\n"), "make"); ok {
		t.Error("output made of important lines was shortened")
	}
}

func TestJoinedErrorNamesCountAsErrors(t *testing.T) {
	for _, name := range []string{"SyntaxError: bad", "TypeError: x is not a function", "java.lang.NullPointerException", "BUILD_FAILED", "2 TypeErrors"} {
		lines := strings.Split(sample(t, "server.txt"), "\n")
		lines[450] = name
		short, _, _ := Shorten(strings.Join(lines, "\n"), "node job.js")
		if !strings.Contains(short, name) {
			t.Errorf("lost %q", name)
		}
	}
}

func TestCompressSavesThePrivateFullOutput(t *testing.T) {
	dir := t.TempDir()
	text := sample(t, "vitest.txt")
	out, ok, err := Compress(dir, text, "npx vitest run")
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	path := out[strings.LastIndex(out, "Full output: ")+len("Full output: ") : len(out)-1]
	saved, err := os.ReadFile(path)
	info, _ := os.Stat(path)
	if err != nil || string(saved) != text || info.Mode().Perm() != 0o600 {
		t.Fatalf("full output not saved privately: %v %v", err, info.Mode())
	}
}

func BenchmarkShortenCorpus(b *testing.B) {
	texts := make([]string, len(Corpus))
	for i, c := range Corpus {
		texts[i] = sample(b, c.File)
	}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		for i, c := range Corpus {
			Shorten(texts[i], c.Command)
		}
	}
}
