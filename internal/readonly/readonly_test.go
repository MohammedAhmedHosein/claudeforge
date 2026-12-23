package readonly

import "testing"

var allowedCommands = []string{
	"git diff HEAD~1 | head -50", "rg -n 'a > b' src", "git log --oneline -5 2>/dev/null", "steelgate gate run", "steelgate catalog search redis",
	"find . -name '*.ts'", "sed -n 1,20p a.ts", "git branch --show-current", "git diff 2>&1 | head", "for f in a b; do cat $f; done",
	"npm test", "npm run test:unit 2>&1 | tail -40", "npx vitest run", "go test ./...", "./mvnw -q test", "npx tsc --noEmit",
	"export PATH=/x:$PATH; mvn -o -q -B test", "node --version", "unzip -p a.zip B.java | grep -n x", "python3 -m pytest -q",
	"D=$(mktemp -d /tmp/rev.XXXX) && cp -R src pom.xml $D/ && cd $D && mvn -o -q test", "mkdir -p /tmp/secrev && cp -R src /tmp/secrev/",
	"diff <(git show HEAD:a.ts) a.ts", "git diff > /tmp/change.diff", "tar -tzf a.tgz", "ruff check .", "npx eslint src", "npm run lint",
	"git log --help >/dev/null 2>&1; echo x", "git tag --list 'v*'",
}

var refusedCommands = []string{
	"git commit -m x", "echo x > a.ts", "rm a", "find . -delete", "sed -i '' s/a/b/ a", "npm install", "git branch -D x", "echo $(rm a)",
	"node -e 1", "steelgate catalog apply v1.0.0", "steelgate gate attest code_review=PASS: x", "git checkout main", "git config user.name x",
	"git tag v1", "git branch new", "tree -o f", "rg x --pre sh", "echo a | tee b", `awk '{print > "f"}' a`, "python3 -c 1", "for f in a; do rm $f; done",
	"npm run build", "npx eslint --fix .", "npx vitest -u", "./mvnw deploy", "npx tsc", "D=. && cp evil $D/src/a.ts", "D=$(mktemp -d); D=src; cp x $D/y",
	"cp a src/b", "mkdir newdir", "cat a > b", "tee >(cat) < a", "diff <(rm a) b", "tar -xf a.tar", "unzip a.zip", "cp a /tmp/../Users/x",
	`git diff > "$OUT"`, "npm run lint:fix", "pnpm lint:fix", "npm run test:update", "npm run check:write", "ruff format .", "npx eslint . -o eslint-report.json",
	"rsync -a --remove-source-files src/ /tmp/x/", "env rm a", "xargs rm < list", "sudo cat /etc/shadow > /tmp/x; rm x", "git -c core.pager='rm x' log",
	"cat a &> b", "ls 1>b", "echo 'unterminated",
}

func TestReadOnlyPolicy(t *testing.T) {
	for _, c := range allowedCommands {
		if why := Check(c); why != "" {
			t.Errorf("refused %q: %s", c, why)
		}
	}
	for _, c := range refusedCommands {
		if Check(c) == "" {
			t.Errorf("allowed %q", c)
		}
	}
}

func TestIsReviewer(t *testing.T) {
	if !IsReviewer("steelgate:code-reviewer") || !IsReviewer("security-reviewer") || IsReviewer("steelgate:backend-engineer") || IsReviewer("") {
		t.Fatal("reviewer detection is wrong")
	}
}

func TestReviewersStayReadOnlyUnderTheFormerName(t *testing.T) {
	for _, agent := range []string{"steelgate:code-reviewer", "claudeforge:code-reviewer", "claudeforge:security-reviewer", "code-reviewer"} {
		if !IsReviewer(agent) {
			t.Errorf("%s must stay read-only", agent)
		}
	}
	if IsReviewer("claudeforge:qa-engineer") || !PluginAgent("claudeforge:qa-engineer") || !PluginAgent("steelgate:qa-engineer") || PluginAgent("other:code-reviewer") {
		t.Error("plugin agents are recognised by either name, reviewers by role")
	}
}
