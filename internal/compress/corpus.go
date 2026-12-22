package compress

import (
	"embed"
	"strings"
)

//go:embed testdata/*.txt
var corpusFiles embed.FS

// Corpus pairs each sample with its command and the lines that must survive word for word.
var Corpus = []struct {
	File, Command string
	Keep          []string
}{
	{"vitest.txt", "npx vitest run", []string{"never refunds more than was paid", "expected 120 to be less than or equal to 100", "src/pay/refund.test.ts:41:23", "Tests  1 failed | 363 passed (364)"}},
	{"pytest.txt", "pytest -q", []string{">       assert total([1, 2]) == 4", "E       assert 3 == 4", "tests/test_cart.py:12: AssertionError", "1 failed, 400 passed in 2.10s"}},
	{"gotest.txt", "go test ./...", []string{"api_test.go:42: got 500, want 200", "--- FAIL: TestAPI/create (0.00s)", "FAIL\texample.com/api\t0.412s"}},
	{"server.txt", "docker compose logs api", []string{"deadlock detected while updating orders id=771", "OrderRepository.java:88", "refresh failed: 401", "path=/api/pay 503"}},
	{"diff.txt", "git diff", []string{"+const a = 2", "+const b = 3", "-const a = 1", "500 changed lines in generated file package-lock.json"}},
	{"npm.txt", "npm install", []string{"lodash  <=4.17.20", "Severity: high", "GHSA-35jh-r3h4-6jhm", "1 high severity vulnerability"}},
}

// Measurement is the result of shortening one corpus sample.
type Measurement struct {
	File, Command string
	Before, After int
	KeptAll       bool
}

// Measure shortens every corpus sample and checks that each listed line survived.
func Measure() []Measurement {
	var out []Measurement
	for _, c := range Corpus {
		data, _ := corpusFiles.ReadFile("testdata/" + c.File)
		short, _, ok := Shorten(string(data), c.Command)
		if !ok {
			short = string(data)
		}
		kept := true
		for _, line := range c.Keep {
			kept = kept && strings.Contains(short, line)
		}
		out = append(out, Measurement{c.File, c.Command, len(data), len(short), kept})
	}
	return out
}
