package gate

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MohammedAhmedHosein/claudeforge/internal/store"
)

type project struct {
	t    *testing.T
	root string
	db   *store.DB
}

func newProject(t *testing.T) *project {
	root, _ := filepath.EvalSymlinks(t.TempDir())
	db, err := store.Open(filepath.Join(t.TempDir(), "forge.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &project{t, root, db}
}

func (p *project) file(name, text string) {
	path := filepath.Join(p.root, filepath.FromSlash(name))
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(text), 0o644)
	time.Sleep(10 * time.Millisecond) // distinct modification times for the fingerprint
}

func (p *project) git(args ...string) {
	cmd := exec.Command("git", append([]string{"-C", p.root, "-c", "user.name=t", "-c", "user.email=t@example.test"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		p.t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func (p *project) commit() {
	if _, err := os.Stat(filepath.Join(p.root, ".git")); err != nil {
		p.git("init", "-q", "-b", "main")
	}
	p.git("add", "-A")
	p.git("commit", "-qm", "x")
}

const passing = "test('adds', () => assert.equal(sum(1, 2), 3))\n"
const failing = "test('adds wrongly', () => assert.equal(sum(1, 2), 4))\n"

func (p *project) node(body string, scripts map[string]string) {
	all := map[string]string{"test": "node --test"}
	for k, v := range scripts {
		all[k] = v
	}
	data, _ := json.Marshal(map[string]any{"scripts": all})
	p.file("package.json", string(data))
	p.file("sum.js", "exports.sum = (a, b) => a + b\n")
	p.file("sum.test.js", "const test = require('node:test'), assert = require('node:assert'), { sum } = require('./sum')\n"+body)
}

func (p *project) run() (map[string]Verdict, []Run, int) {
	comps, runs := Execute(Options{Root: p.root, LogDir: p.t.TempDir(), Base: "HEAD", Timeout: time.Minute})
	r := &Result{At: time.Now(), Fingerprint: Fingerprint(p.root), Components: comps, Runs: runs, Attested: map[string]Attestation{}, Base: "HEAD"}
	r.Gates = Judge(p.root, comps, runs, nil, "HEAD", r.Attested, Baseline(p.db, p.root))
	Save(p.db, p.root, r)
	code, _, _ := Ready(r.Gates)
	return r.Gates, runs, code
}

func needNode(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
}

func TestFailingTestBlocksAndIsShown(t *testing.T) {
	needNode(t)
	p := newProject(t)
	p.node(failing, nil)
	gates, runs, code := p.run()
	if code != 1 || gates["unit"].Status != Fail || !strings.Contains(strings.Join(runs[0].Excerpt, "\n"), "adds wrongly") {
		t.Fatalf("got %d %+v %+v", code, gates["unit"], runs)
	}
}

func TestPassingTestsAloneAreNotProductionReady(t *testing.T) {
	needNode(t)
	p := newProject(t)
	p.node(passing, nil)
	gates, _, code := p.run()
	if code != 2 || gates["unit"].Status != Pass {
		t.Fatalf("got %d %+v", code, gates)
	}
}

func TestFailedCompilation(t *testing.T) {
	needNode(t)
	p := newProject(t)
	p.node(passing, map[string]string{"build": "node --check broken.js"})
	p.file("broken.js", "const = 1\n")
	gates, runs, _ := p.run()
	if gates["build"].Status != Fail || !strings.Contains(strings.Join(runs[0].Excerpt, "\n"), "SyntaxError") {
		t.Fatalf("got %+v %+v", gates["build"], runs[0])
	}
}

func TestExistingFailuresAreToldApartFromNewOnes(t *testing.T) {
	needNode(t)
	p := newProject(t)
	p.node(failing, nil)
	_, runs, _ := p.run()
	SaveBaseline(p.db, p.root, runs)
	if gates, _, _ := p.run(); !strings.Contains(gates["unit"].Why, "failed the same way before this change") {
		t.Fatalf("got %q", gates["unit"].Why)
	}
	p.node(failing+"test('newly broken', () => assert.equal(sum(1, 1), 3))\n", nil)
	if gates, _, _ := p.run(); !strings.Contains(gates["unit"].Why, "new failure line(s)") {
		t.Fatalf("got %q", gates["unit"].Why)
	}
}

func TestReviewGatesFollowTheChangeAndExpireWithIt(t *testing.T) {
	needNode(t)
	p := newProject(t)
	p.node(passing, nil)
	p.commit()
	if gates, _, code := p.run(); code != 2 || !strings.Contains(gates["database"].Why, "no change found") {
		t.Fatalf("clean tree: %d %+v", code, gates["database"])
	}
	p.file("migrations/001_add.sql", "ALTER TABLE t ADD COLUMN a int;\n")
	gates, runs, _ := p.run()
	if gates["database"].Status != Unknown || !strings.Contains(gates["database"].Why, "migration") {
		t.Fatalf("migration not flagged: %+v", gates["database"])
	}
	attested := map[string]Attestation{}
	for _, g := range []string{"database", "regression", "security", "performance", "code_review", "deployment"} {
		attested[g] = Attestation{Pass, "reviewed in the test, nothing blocking"}
	}
	comps := Detect(p.root)
	final := Judge(p.root, comps, runs, nil, "HEAD", attested, nil)
	if code, _, unknown := Ready(final); code != 0 {
		t.Fatalf("attested run not ready: %v", unknown)
	}
	Save(p.db, p.root, &Result{At: time.Now(), Fingerprint: Fingerprint(p.root), Gates: final})
	if Last(p.db, p.root) == nil {
		t.Fatal("fresh result not found")
	}
	p.file("sum.js", "exports.sum = (a, b) => b + a // changed\n")
	if Last(p.db, p.root) != nil {
		t.Fatal("a result survived a code change")
	}
}

func TestAttestationCannotHideAFailureOrALeakedKey(t *testing.T) {
	needNode(t)
	p := newProject(t)
	p.node(passing, nil)
	p.commit()
	p.file("config.js", "exports.k = '"+"AK"+"IA"+"QWERTYUIOPASDFGH'\n")
	comps, runs := Execute(Options{Root: p.root, LogDir: t.TempDir(), Base: "HEAD", Timeout: time.Minute})
	gates := Judge(p.root, comps, runs, nil, "HEAD", map[string]Attestation{"security": {Pass, "looked at it and it is fine"}}, nil)
	if gates["security"].Status != Fail {
		t.Fatalf("leak hidden: %+v", gates["security"])
	}
}

func TestCommittedWorkOnABranchIsStillReviewed(t *testing.T) {
	needNode(t)
	p := newProject(t)
	p.node(passing, nil)
	p.commit()
	p.git("checkout", "-q", "-b", "feature/a")
	p.file("migrations/001_add.sql", "ALTER TABLE t ADD COLUMN a int;\n")
	p.file("config.js", "exports.k = '"+"AK"+"IA"+"QWERTYUIOPASDFGH'\n")
	p.git("add", "-A")
	p.git("commit", "-qm", "work")
	gates, _, code := p.run()
	if code != 1 || gates["database"].Status != Unknown || gates["security"].Status != Fail || !strings.Contains(gates["code_review"].Why, "compared with main") {
		t.Fatalf("got %d %+v", code, gates)
	}
}

func TestMissingDependenciesAndToolsAreNotVerified(t *testing.T) {
	p := newProject(t)
	p.file("package.json", `{"scripts": {"test": "node --test"}, "dependencies": {"express": "5"}}`)
	gates, _, _ := p.run()
	if gates["unit"].Status != Unknown || !strings.Contains(gates["unit"].Why, "dependencies are not installed") {
		t.Fatalf("got %+v", gates["unit"])
	}
	q := newProject(t)
	q.file("pom.xml", "<project><artifactId>spring-boot-starter</artifactId></project>")
	comps := Detect(q.root)
	if comps[0].Stack != "Spring Boot (Maven)" {
		t.Fatalf("stack: %+v", comps)
	}
	if _, err := exec.LookPath("mvn"); err != nil {
		gates, _, _ := q.run()
		if gates["build"].Status != Unknown || !strings.Contains(gates["build"].Why, "mvn is not installed") {
			t.Fatalf("got %+v", gates["build"])
		}
	}
}

func TestDetectsEachStackAndPackageManager(t *testing.T) {
	p := newProject(t)
	p.file("package.json", `{"packageManager": "pnpm@9.0.0", "scripts": {"lint": "x"}}`)
	p.file("api/build.gradle", "id 'org.springframework.boot'")
	p.file("api/gradlew", "")
	p.file("svc/pyproject.toml", "[tool.ruff]\n[tool.pytest.ini_options]\n[project]\ndependencies=['fastapi']")
	p.file("svc/uv.lock", "")
	p.file("web/package.json", `{"devDependencies": {"typescript": "5", "next": "15"}, "scripts": {"test": "echo \"Error: no test specified\" && exit 1"}}`)
	p.file("web/tsconfig.json", "{}")
	p.file("web/bun.lock", "")
	parts := map[string]Component{}
	for _, c := range Detect(p.root) {
		parts[c.Path] = c
	}
	want := map[string]map[string]string{
		".":   {"lint": "pnpm run lint"},
		"api": {"build": "./gradlew classes", "unit": "./gradlew test"},
		"svc": {"lint": "uv run --no-sync ruff check .", "unit": "uv run --no-sync pytest -q"},
		"web": {"types": "bunx tsc --noEmit"},
	}
	for path, commands := range want {
		got, _ := json.Marshal(parts[path].Commands)
		exp, _ := json.Marshal(commands)
		if string(got) != string(exp) {
			t.Errorf("%s: got %s want %s", path, got, exp)
		}
	}
	if !strings.Contains(parts["web"].Stack, "Next.js") {
		t.Errorf("stack: %q", parts["web"].Stack)
	}
}

func TestGoProject(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go is not installed")
	}
	p := newProject(t)
	p.file("go.mod", "module x\n\ngo 1.21\n")
	p.file("a.go", "package x\n\nfunc Sum(a, b int) int { return a + b }\n")
	p.file("a_test.go", "package x\n\nimport \"testing\"\n\nfunc TestSum(t *testing.T) {\n\tif Sum(1, 2) != 4 {\n\t\tt.Fatal(\"wrong sum\")\n\t}\n}\n")
	gates, runs, code := p.run()
	if code != 1 || gates["build"].Status != Pass || gates["unit"].Status != Fail {
		t.Fatalf("got %d %+v", code, gates)
	}
	for _, r := range runs {
		if r.Gate == "unit" && !strings.Contains(strings.Join(r.Excerpt, "\n"), "wrong sum") {
			t.Fatalf("excerpt lacks the failure: %v", r.Excerpt)
		}
	}
}
