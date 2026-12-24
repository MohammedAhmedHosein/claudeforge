package shell

import (
	"reflect"
	"strings"
	"testing"
)

func TestLexQuotesAndOperators(t *testing.T) {
	got, err := Lex(`git commit -m "a && b" 'c|d' && echo \"x\" >f 2>&1`, ";|&()<>")
	want := []string{"git", "commit", "-m", "a && b", "c|d", "&&", "echo", `"x"`, ">", "f", "2", ">&", "1"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := Lex(`echo "unterminated`, "|"); err == nil {
		t.Fatal("unterminated quote accepted")
	}
}

func TestSegmentsSplitAtOperatorsAndUnquotedNewlines(t *testing.T) {
	segs := Segments("cd app && git push -f\npsql -c \"DELETE FROM a\nWHERE id = 1\" | tee log; (rm -rf x)")
	var programs []string
	for _, s := range segs {
		programs = append(programs, s.Argv[0])
	}
	if strings.Join(programs, ",") != "cd,git,psql,tee,rm" {
		t.Fatalf("got %v", programs)
	}
	if segs[2].Argv[2] != "DELETE FROM a\nWHERE id = 1" {
		t.Fatalf("quoted newline split: %q", segs[2].Argv)
	}
	if segs[3].Op != "|" {
		t.Fatalf("operator lost: %+v", segs[3])
	}
}

func TestHeredocsAreSeparated(t *testing.T) {
	text, docs := SplitHeredocs("cat > a.md <<'EOF'\nrm -rf /\nEOF\nls\npsql app <<SQL\nDROP TABLE x;\nSQL")
	if strings.Contains(text, "rm -rf") || strings.Contains(text, "DROP") || !strings.Contains(text, "ls") {
		t.Fatalf("bodies left in: %q", text)
	}
	if len(docs) != 2 || docs[0].Body != "rm -rf /" || docs[1].Words[0] != "psql" {
		t.Fatalf("got %+v", docs)
	}
	text, docs = SplitHeredocs("git commit -m \"$(cat <<'EOF'\nfix: x\nEOF\n)\"")
	if len(docs) != 1 || !strings.Contains(text, ")") {
		t.Fatalf("commit heredoc: %q %+v", text, docs)
	}
}

func TestSubstitutions(t *testing.T) {
	inner, flat := Substitutions("git push origin $(git branch --show-current) --force && echo `date`")
	if len(inner) != 2 || inner[0] != "git branch --show-current" || flat != "git push origin __RUNTIME__ --force && echo __RUNTIME__" {
		t.Fatalf("got %q %q", inner, flat)
	}
}

func TestUnwrap(t *testing.T) {
	cases := map[string]string{
		"sudo -u postgres psql -c x":                          "psql",
		"FOO=1 timeout 30 nice -n 5 npm test":                 "npm",
		"npx --yes prisma migrate reset":                      "prisma",
		"pnpm exec -- vitest run":                             "vitest",
		"bundle exec rails db:drop":                           "rails",
		"uv run --with x alembic downgrade base":              "alembic",
		"railway run --service api npx prisma migrate deploy": "prisma",
		"dotenv -e .env.production -- node seed.js":           "node",
		"docker-compose down -v":                              "docker",
		"then echo hi":                                        "echo",
	}
	for line, want := range cases {
		if got := Unwrap(strings.Fields(line), nil); got.Program != want {
			t.Errorf("%s: got %q", line, got.Program)
		}
	}
	if c := Unwrap(strings.Fields("dotenv -e .env.production -- node seed.js"), nil); c.RemoteEnv != "prod" {
		t.Errorf("production env not noticed: %+v", c)
	}
	if c := Unwrap(strings.Fields("railway run bun test"), nil); c.RemoteEnv != "railway" || c.Program != "bun" {
		t.Errorf("railway run: %+v", c)
	}
	if c := Unwrap(strings.Fields("yarn prisma migrate reset"), func(s string) bool { return s == "prisma" }); c.Program != "prisma" {
		t.Errorf("yarn tool: %+v", c)
	}
}

func TestQuotedHeredocMarkersStartNothing(t *testing.T) {
	hidden := "git -c 'x.y=<<EOF \n' push --force origin main '\nEOF\n'"
	text, docs := SplitHeredocs(hidden)
	if len(docs) != 0 || !strings.Contains(text, "push --force origin main") {
		t.Fatalf("a quoted << must not hide the rest of the command: %q %v", text, docs)
	}
	quotedSub := "git commit -m \"$(cat <<'EOF'\nfix: it's done\nEOF\n)\" && git push --force origin main"
	text, docs = SplitHeredocs(quotedSub)
	if len(docs) != 1 || !strings.Contains(text, "git push --force origin main") {
		t.Fatalf("a heredoc inside \"$(...)\" is real, and what follows stays checked: %q %d", text, len(docs))
	}
	real := "cat <<'EOF' > notes.txt\ndon't panic\nEOF\npython3 - <<EOF\nprint(1)\nEOF"
	text, docs = SplitHeredocs(real)
	if len(docs) != 2 || strings.Contains(text, "panic") || strings.Contains(text, "print(1)") {
		t.Fatalf("real heredocs, even after a body with an apostrophe, must still be found: %q %d", text, len(docs))
	}
}
