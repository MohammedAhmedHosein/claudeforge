// Package guard is Steelgate's deterministic safety policy for shell commands and file writes.
//
// "deny" is for actions never acceptable from an agent (wiping a home folder, force-pushing a
// protected branch, sending a secrets file). "ask" is for high-risk actions the user may want
// (deploys, destructive SQL, infrastructure changes). The guard reads command text: it stops the
// mistakes an agent makes in ordinary work, not deliberate evasion. Permission rules are the
// second layer.
package guard

import (
	"context"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/steelgate/internal/secrets"
	"github.com/MohammedAhmedHosein/steelgate/internal/shell"
)

// Verdict is the guard's answer; an empty Decision means the command is fine.
// Verdict is the guard's answer. Decision is "deny", "ask" or "" (let it run). FollowsMode marks an
// ask about ordinary risk (a deploy, a migration, destructive SQL or Git) that the permission mode
// chosen in Claude Code may waive: auto and bypass mode run it without asking. Every other ask, about
// switching Steelgate off or about a command that could not be checked, holds in every mode.
type Verdict struct {
	Decision, Reason string
	FollowsMode      bool
}

// risk is an ask that follows the permission mode.
func risk(reason string) Verdict { return Verdict{Decision: "ask", Reason: reason, FollowsMode: true} }

var (
	protected    = regexp.MustCompile(`^(main|master|trunk|develop|dev|qa|prod(uction)?|live|staging|uat|release([/-].*)?)$`)
	rootGlob     = regexp.MustCompile(`^(/|~/|\$\{?HOME\}?/)[^/]*[*?\[]`)                             // /*/, /?, /U*, ~/D*: a wildcard in the first folder
	wholeTop     = regexp.MustCompile(`^(/[^/]*[*?\[]|(~|\$\{?HOME\}?)/\.?([*?]+|\[[^\]/]*\])(/|$))`) // any wildcard at the disk's top, or all of home
	systemDirs   = regexp.MustCompile(`(?i)^(/|/\*|~|~/|~/\*|\$\{?HOME\}?/?\*?|\$env:(USERPROFILE|HOMEDRIVE|SystemRoot)/?\*?|[a-z]:/?\*?|/(Users|System|Library|Applications|usr|etc|bin|sbin|var|opt|home|private|Volumes)(/[^/]*)?/?\*?|[a-z]:/(Windows|Users|Program Files[^/]*|ProgramData)(/[^/]*)?/?\*?)$`)
	homeFolder   = regexp.MustCompile(`^(~|\$\{?HOME\}?|/Users/[^/]+|/home/[^/]+)/([^/*]+)/?\*?$`)
	personal     = set("Desktop Documents Downloads Pictures Movies Music .ssh .claude .config .gnupg .aws .kube")
	sqlClients   = set("psql mysql mariadb sqlite3 sqlcmd sqlplus cockroach clickhouse-client duckdb mongosh mongo")
	destructive  = regexp.MustCompile(`(?is)\bdrop\s+(database|schema|table|column|role|user)\b|\btruncate\b|\balter\s+table\b[^;]*\bdrop\b|\bdropdatabase\s*\(|\.drop\s*\(\s*\)|\bdeletemany\s*\(\s*(\{\s*\})?\s*\)`)
	unbounded    = regexp.MustCompile(`(?is)\b(delete\s+from\s+[\w."` + "`" + `]+|update\s+[\w."` + "`" + `]+\s+set\b)`)
	whereWord    = regexp.MustCompile(`(?i)\bwhere\b`)
	mutating     = regexp.MustCompile(`(?i)\b(insert\s+into|update\s+\S+\s+set|delete\s+from|alter\s+\w+|create\s+(table|index|or)|grant|revoke)\b`)
	quotedValue  = regexp.MustCompile(`(?i)(=|,|\(|\blike)\s*'[^']*'`)
	secretFile   = regexp.MustCompile(`(^|[/@=])(\.env(\.[\w.-]+)?|id_(rsa|ed25519|ecdsa)|[\w.-]+\.(pem|p12|pfx|key)|credentials(\.json)?|\.netrc|\.npmrc)$`)
	exampleEnv   = regexp.MustCompile(`\.env\.(example|sample|template)\b`)
	forkBomb     = regexp.MustCompile(`:\s*\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}`)
	downloadRun  = regexp.MustCompile(`\b(ba|z)?sh\s+(-c\s+["']?(\$\(|__RUNTIME__|` + "`" + `)|<\s*\()\s*(curl|wget)?|\b(source|\.|eval)\s+["']?(<|\$)\s*\(\s*(curl|wget)\b`)
	deployWord   = regexp.MustCompile(`(?i)(?:^|[:_-])(deploy|release|publish|ship)([:_.-]?)([a-z]*)`)
	notDeploy    = set("note notes plan check dry test tests spec doc docs status preview log logs type types")
	dbErase      = regexp.MustCompile(`(?i)(^|[:_-])(db|database)[:_-](reset|drop|wipe|fresh|nuke|clean)`)
	envProd      = regexp.MustCompile(`(?i)--(env-file|env|environment|stage|profile|context)[= ]\S*prod`)
	readVerbs    = regexp.MustCompile(`\b(logs?|status|list|get|describe|diff|plan)\b`)
	dryRun       = regexp.MustCompile(`(^| )--dry-?run(=(client|server|true))?( |$)`)
	builders     = set("webpack vite next ng nuxt rollup esbuild parcel gatsby astro tsc turbo nx expo react-scripts docker")
	interpreter  = set("python python3 node perl ruby")
	agents       = set("claude codex opencode gemini")
	tlsOff       = set("NODE_TLS_REJECT_UNAUTHORIZED=0 GIT_SSL_NO_VERIFY=1 GIT_SSL_NO_VERIFY=true PYTHONHTTPSVERIFY=0")
	bypass       = regexp.MustCompile(`--dangerously-?skip-?permissions|--dangerously-bypass|\bbypassPermissions\b`)
	localHosts   = set("localhost 127.0.0.1 ::1 db postgres mysql redis host.docker.internal")
	urlHost      = regexp.MustCompile(`\w+://(?:[^\s'"@/]*@)?([\w.-]+)[:/]`)
	hostFlag     = regexp.MustCompile(`(?:^| )(?:-h|--host)[ =]?([\w.-]+)`)
	scriptValues = set("-C --directory -f --file --makefile -F --filter --dir --prefix -w --workspace -p --project -s --settings -I")
)

func set(words string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(words) {
		out[w] = true
	}
	return out
}

// Command checks a shell command line run in cwd.
func Command(command, cwd string) Verdict {
	if len(command) > maxCommand {
		return Verdict{Decision: "ask", Reason: "it is too long to check in time"}
	}
	return withinTime(func() Verdict { return inspect(command, cwd, 0) })
}

// checkTime is how long a check may take. The hook has 10 seconds, and when it runs out Claude Code
// goes ahead unchecked; a check that is not finished in time asks instead.
var checkTime = 4 * time.Second

// withinTime runs a check with checkTime as its limit. A check that panics asks too: inside the
// goroutine no other recovery would see it, and a crashed hook lets the command through.
func withinTime(check func() Verdict) Verdict {
	done := make(chan Verdict, 1)
	go func() {
		defer func() {
			if recover() != nil {
				done <- Verdict{Decision: "ask", Reason: "the guard could not check it"}
			}
		}()
		done <- check()
	}()
	timer := time.NewTimer(checkTime)
	defer timer.Stop()
	select {
	case v := <-done:
		return v
	case <-timer.C:
		return Verdict{Decision: "ask", Reason: "it takes too long to check"}
	}
}

// maxCommand bounds the work per check, which grows with nesting, so the hook answers within its
// timeout: beyond it Claude Code would go ahead unchecked.
const maxCommand = 200_000

// PowerShell checks a command for the PowerShell tool. Backslashes are path separators there, not
// escapes, so paths are normalised to forward slashes before the shared checks run.
func PowerShell(command, cwd string) Verdict {
	if len(command) > maxCommand {
		return Verdict{Decision: "ask", Reason: "it is too long to check in time"}
	}
	return withinTime(func() Verdict { return powerShell(command, cwd) })
}

// powerShell checks a PowerShell command; nested checks call it directly, inside the caller's time.
func powerShell(command, cwd string) Verdict {
	command = psBlockComment.ReplaceAllString(command, " ") // <# ... #> would otherwise hide what follows it
	command = strings.ReplaceAll(command, "`", "")          // ` escapes letters in names: i`ex, R`emove-Item
	var found []Verdict                                     // merged with the full check below, so a deny elsewhere in the command still wins
	if psRunsText.MatchString(command) {
		found = append(found, Verdict{Decision: "ask", Reason: "it runs PowerShell code held in text or another shell's command, which cannot be checked"})
	}
	for _, m := range psRedirect.FindAllStringSubmatch(command, -1) { // > FILE, >> FILE, *> FILE
		if isSteelgateFile(m[1], false) {
			found = append(found, selfVerdict(m[1]))
		}
	}
	if locationName.MatchString(command) {
		found = append(found, Verdict{Decision: "ask", Reason: "it moves Steelgate's settings, skill server, download source or program for the commands that follow"})
	}
	return strictest(append(found, inspectAs(strings.ReplaceAll(command, `\`, "/"), cwd, 0, false)))
}

// psRedirect finds the file a PowerShell redirect writes to.
var psRedirect = regexp.MustCompile(`(?:^|[^>-])(?:[1-6*])?>>?\s*(['"]?[^\s'";|&)]+)`)

// locationName is one of Steelgate's location variables under either name. PowerShell can set an
// environment variable in too many ways ($env:, ${env:}, Set-Item, New-Item, .NET calls, names held in
// variables) to tell them apart, so any PowerShell command naming one asks.
var locationName = regexp.MustCompile(`(?i)\b(STEELGATE|CLAUDEFORGE)_(HOME|SKILLS_URL|BASE_URL|API_URL|MARKETPLACE|BIN)\b`)

// psBlockComment is a PowerShell block comment; psRunsText finds PowerShell running code held in text
// (Invoke-Expression, Invoke-Command, script blocks made from strings, encoded commands) or handing a
// command to another shell, none of which the shared checks can see into.
var (
	psBlockComment = regexp.MustCompile(`(?s)<#.*?#>`)
	psRunsText     = regexp.MustCompile(`(?i)\b(iex|icm|invoke-expression|invoke-command|start-job|start-threadjob)\b|\.invoke\(|\[scriptblock\]::create|(^|[\s;|&(])[.&]\s*\{|(^|[\s;|&(])(powershell|pwsh)(\.exe)?\b|\bcmd(\.exe)?\b[^\n;|]*\s/[a-z/:]*[ckr]\b|start-process\b[^\n;|]*\b(cmd|powershell|pwsh)\b`)
)

func inspect(command, cwd string, depth int) Verdict {
	return inspectAs(command, cwd, depth, true)
}

// inspectAs checks command; asBash adds bash's own reading of it (PowerShell commands skip that).
func inspectAs(command, cwd string, depth int, asBash bool) Verdict {
	if depth > 4 {
		return Verdict{Decision: "ask", Reason: "it nests shells too deeply to check"}
	}
	text, docs := shell.SplitHeredocs(command)
	inner, flat := shell.Substitutions(text)
	var verdicts []Verdict
	for _, in := range inner {
		verdicts = append(verdicts, inspectAs(in, cwd, depth+1, false) /* bash's reading of the whole command already covers $(...) */)
	}
	if forkBomb.MatchString(text) {
		return Verdict{Decision: "deny", Reason: "it is a fork bomb"}
	}
	if downloadRun.MatchString(flat) && strings.Contains(text, "curl") || downloadRun.MatchString(flat) && strings.Contains(text, "wget") {
		verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "it runs a downloaded script without review"})
	}
	for _, doc := range docs {
		words := map[string]bool{}
		for _, w := range doc.Words {
			words[w] = true
		}
		readBy := func(names map[string]bool) bool {
			for w := range words {
				if names[w] {
					return true
				}
			}
			return false
		}
		switch {
		case readBy(shell.Shells) || words["ssh"]:
			verdicts = append(verdicts, inspectAs(doc.Body, cwd, depth+1, asBash))
		case readBy(sqlClients):
			verdicts = append(verdicts, checkSQL(doc.Body, command))
		default:
			// Usually text for a file or a program, but if this was not really a heredoc the shell
			// runs these lines: anything dangerous in them is the user's call (fail closed).
			// Checked line by line, not as bash: it is usually text, which need not be valid bash.
			if v := inspectAs(doc.Body, cwd, depth+1, false); v.Decision != "" {
				verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "a line after `<<` would be dangerous if the shell runs it: " + v.Reason, FollowsMode: v.FollowsMode})
			}
		}
	}
	previous := ""
	var before []string
	for _, seg := range shell.Segments(flat) {
		c := shell.Unwrap(seg.Argv, isTool)
		// Case-insensitive file systems (macOS, Windows) run GIT or steelgate.EXE as git and
		// steelgate, so names are compared in lower case.
		c.Program = strings.TrimSuffix(strings.ToLower(c.Program), ".exe")
		verdicts = append(verdicts, check(c, cwd, command, depth), selfChange(c), selfProtect(c))
		// A quoted word spanning lines: if the shell reads its quotes differently from this parser
		// (comments, $'...' escapes, odd heredoc forms), its lines run as commands. Fail closed.
		for _, a := range seg.Argv {
			if strings.Contains(a, "\n") {
				if v := inspectAs(a, cwd, depth+1, false); v.Decision != "" {
					verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "quoted text spans lines and one would be dangerous if the shell runs it: " + v.Reason, FollowsMode: v.FollowsMode})
				}
			}
		}
		if steelgate(c.Program) && len(c.Args) > 0 && (c.Args[0] == "catalog" || c.Args[0] == "run") && fedByXargs(seg.Argv) {
			verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "it runs a catalog command with arguments only known when it runs"})
		}
		if seg.Op == "|" {
			if (previous == "curl" || previous == "wget") && (shell.Shells[c.Program] || interpreter[c.Program]) && len(nonFlags(c.Args)) == 0 {
				verdicts = append(verdicts, Verdict{Decision: "ask", Reason: "it runs a downloaded script without review"})
			}
			if sqlClients[c.Program] {
				verdicts = append(verdicts, checkSQL(strings.Join(before, " "), command), sqlShellEscape(strings.Join(before, " ")))
			}
			if c.Program == "curl" || c.Program == "wget" || c.Program == "nc" || c.Program == "ssh" {
				for _, a := range before {
					if isSecretFile(a) {
						verdicts = append(verdicts, Verdict{Decision: "deny", Reason: "it sends a secrets file over the network"})
					}
				}
			}
		}
		previous, before = c.Program, c.Args
	}
	if asBash {
		verdicts = append(verdicts, bashChecks(command, cwd, depth)...)
	}
	return strictest(verdicts)
}

// strictest picks the answer for several checks: a deny, else an ask that holds in every mode, else
// an ask that follows the mode, else nothing.
func strictest(verdicts []Verdict) Verdict {
	for _, v := range verdicts {
		if v.Decision == "deny" {
			return v
		}
	}
	for _, v := range verdicts {
		if v.Decision == "ask" && !v.FollowsMode {
			return v
		}
	}
	for _, v := range verdicts {
		if v.Decision == "ask" {
			return v
		}
	}
	return Verdict{}
}

func nonFlags(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			out = append(out, a)
		}
	}
	return out
}

func isTool(name string) bool {
	_, ok := ask[name]
	return ok && name != "npm"
}

func check(c shell.Command, cwd, command string, depth int) Verdict {
	var found []Verdict                                                             // asks found on the way; only a deny ends the check early, so no ask hides another check
	program, args := strings.TrimSuffix(strings.ToLower(c.Program), ".exe"), c.Args // also lower case when called directly
	rest := strings.Join(args, " ")
	if shell.Shells[program] {
		for i, a := range args {
			if regexp.MustCompile(`^-\w*c\w*$`).MatchString(a) {
				for _, s := range args[i+1:] {
					if !strings.HasPrefix(s, "-") {
						return strictest(append(found, inspect(s, cwd, depth+1)))
					}
				}
			}
		}
	}
	if program == "eval" {
		return strictest(append(found, inspect(rest, cwd, depth+1)))
	}
	if inner := innerCommand(program, args); inner != "" {
		if v := inspect(inner, cwd, depth+1); v.Decision != "" {
			if v.Decision == "deny" {
				return v
			}
			found = append(found, v)
		}
		if program == "ssh" {
			for _, a := range args[:min(3, len(args))] {
				if shell.Production(a) {
					found = append(found, risk("it runs a command on a production server"))
				}
			}
		}
	}
	switch strings.ToLower(program) {
	case "rm", "remove-item", "ri", "del", "erase", "rd", "rmdir":
		return strictest(append(found, checkRm(args)))
	case "git":
		return strictest(append(found, checkGit(args, cwd)))
	case "find":
		if regexp.MustCompile(`-delete\b|-exec(dir)? +(/bin/)?rm\b`).MatchString(rest) && len(args) > 0 && systemDirs.MatchString(args[0]) {
			return Verdict{Decision: "deny", Reason: "it deletes files from a system or home folder"}
		}
	}
	if strings.HasPrefix(program, "mkfs") || (program == "dd" && regexp.MustCompile(`\bof=/dev/(r?disk|sd|nvme)`).MatchString(rest)) ||
		(program == "diskutil" && regexp.MustCompile(`(?i)\b(erase|partition|zeroDisk|secureErase)`).MatchString(rest)) {
		return Verdict{Decision: "deny", Reason: "it overwrites a disk"}
	}
	if (program == "chmod" || program == "chown") && regexp.MustCompile(`(^| )-\w*R`).MatchString(rest) {
		for _, a := range args {
			if systemDirs.MatchString(a) {
				return Verdict{Decision: "deny", Reason: "it changes permissions on a system or home folder"}
			}
		}
	}
	if agents[program] && bypass.MatchString(rest) {
		return Verdict{Decision: "deny", Reason: "it starts an agent with permission checks turned off"}
	}
	switch program {
	case "curl", "wget", "http", "scp", "rsync", "nc", "ftp":
		if v := checkUpload(program, args, rest); v.Decision != "" {
			if v.Decision == "deny" {
				return v
			}
			found = append(found, v)
		}
	}
	if sqlClients[program] {
		if v := checkSQL(rest+" "+sqlFiles(args, cwd), command); v.Decision != "" {
			if v.Decision == "deny" {
				return v
			}
			found = append(found, v)
		}
	}
	for _, a := range c.Assignments {
		if tlsOff[a] {
			found = append(found, risk("it turns off TLS certificate checks"))
		}
	}
	if v := checkScripts(program, args, rest); v.Decision != "" {
		if v.Decision == "deny" {
			return v
		}
		found = append(found, v)
	}
	if envProd.MatchString(rest) && !builders[program] && !contains(args, "build") && !readVerbs.MatchString(rest) {
		found = append(found, risk("it targets production"))
	}
	if c.RemoteEnv == "prod" {
		found = append(found, risk("it runs with production settings"))
	}
	if (program == "python" || program == "python3") && regexp.MustCompile(`manage\.py (flush|reset_db|sqlflush)\b`).MatchString(rest) ||
		(program == "rails" || program == "rake") && regexp.MustCompile(`\bdb:(drop|reset|schema:load)`).MatchString(rest) {
		found = append(found, risk("it erases database data"))
	}
	if program == "php" && len(args) > 0 && args[0] == "artisan" && regexp.MustCompile(`(^| )(migrate:(fresh|reset|refresh|rollback)|db:wipe|migrate\b.*--force)`).MatchString(rest) {
		found = append(found, risk("it erases or migrates a database"))
	}
	name := program
	if a, ok := aliases[program]; ok {
		name = a
	}
	if cloud[name] != "" {
		if !dryRun.MatchString(rest) && cloudChange(name, args) {
			found = append(found, risk("it "+cloud[name]))
		}
		return strictest(found)
	}
	if program == "shutdown" || program == "reboot" || program == "halt" || (program == "crontab" && contains(args, "-r")) || (program == "kill" && len(args) > 0 && args[len(args)-1] == "-1") {
		found = append(found, risk("it affects the whole computer"))
	}
	if steelgate(name) {
		if len(args) > 0 && args[0] == "run" {
			// `steelgate run` runs its arguments (one argument as a shell script): judge them as
			// the command they are.
			inner := args[1:]
			if len(inner) > 0 && inner[0] == "--" {
				inner = inner[1:]
			}
			switch len(inner) {
			case 0:
				return strictest(found)
			case 1:
				// Windows runs one argument with cmd /C, which reads quotes, ^ and % its own way.
				if goos == "windows" && strings.ContainsAny(inner[0], "'\"^%") {
					return strictest(append(found, Verdict{Decision: "ask", Reason: "cmd reads this command's quotes and escapes differently from how it can be checked"}))
				}
				return strictest(append(found, inspect(inner[0], cwd, depth+1)))
			default:
				// Windows runs .cmd and .bat programs through cmd, which may split & | < > ^ % inside
				// arguments.
				if goos == "windows" && strings.ContainsAny(strings.Join(inner, " "), "&|<>^%\"") {
					return strictest(append(found, Verdict{Decision: "ask", Reason: "cmd may read this command's arguments differently from how they can be checked"}))
				}
				return strictest(append(found, inspect(shellJoin(inner), cwd, depth+1)))
			}
		}
		return strictest(found)
	}
	if dryRun.MatchString(rest) {
		return strictest(found)
	}
	rule, ok := ask[name]
	if !ok {
		return strictest(found)
	}
	starts := []string{rest}
	if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		plain := 0
		for i, a := range args {
			if !strings.HasPrefix(a, "-") && plain < 2 {
				starts = append(starts, strings.Join(args[i:], " "))
				plain++
			}
		}
	}
	for _, start := range starts {
		if rule.pattern.MatchString(start) {
			if local := localOK[name]; local != nil && c.RemoteEnv == "" && local(start) && !remoteDatabase(strings.Join(c.Assignments, " ")+" "+rest) {
				return strictest(found)
			}
			return strictest(append(found, risk("it "+rule.reason)))
		}
	}
	return strictest(found)
}

func checkScripts(program string, args []string, rest string) Verdict {
	switch program {
	case "npm", "pnpm", "yarn", "bun", "make", "just", "task", "mvn", "gradle", "gradlew", "mvnw":
	default:
		return checkDeployScript(program, rest)
	}
	var names []string
	skip := ""
	for _, a := range args {
		if skip == "value" || (skip == "number" && regexp.MustCompile(`^\d+$`).MatchString(a)) {
			skip = ""
			continue
		}
		skip = ""
		if scriptValues[a] {
			skip = "value"
		} else if a == "-j" || a == "--jobs" {
			skip = "number"
		}
		if !strings.HasPrefix(a, "-") {
			names = append(names, a)
		}
	}
	if len(names) > 0 && names[0] == "workspace" && len(names) > 1 {
		names = names[2:]
	}
	if len(names) > 0 && (names[0] == "run" || names[0] == "run-script") {
		names = names[1:]
	}
	if len(names) == 0 {
		return Verdict{}
	}
	if program == "make" || program == "just" || program == "task" {
		for _, target := range names[1:] {
			if deploys(target, false) {
				return risk("`" + target + "` looks like a deployment target")
			}
		}
	}
	script := names[0]
	if script == "publish" && dryRun.MatchString(rest) {
		return Verdict{}
	}
	if dbErase.MatchString(script) {
		return risk("`" + script + "` looks like it erases a database")
	}
	if deploys(script, false) || (shell.Production(script) && !regexp.MustCompile(`(?i)build|start|preview`).MatchString(script)) {
		return risk("`" + script + "` looks like a deployment or production script")
	}
	return Verdict{}
}

// deploys reports whether a script name (or, with file, a file name) means deploy, release,
// publish or ship. Names such as release-notes or deploy_test do not count, and in script names
// the word must end at a separator, so "deployment" is not a deploy script but "deploy:prod" is.
func deploys(name string, file bool) bool {
	for _, m := range deployWord.FindAllStringSubmatchIndex(name, -1) {
		sep, word := name[m[4]:m[5]], strings.ToLower(name[m[6]:m[7]])
		if notDeploy[word] {
			continue
		}
		if file || (sep == "" && word == "") || strings.ContainsAny(sep, ":_-") && sep != "" {
			return true
		}
	}
	return false
}

var scriptFile = regexp.MustCompile(`(^|/)((deploy|release|publish)[\w.-]*)\.(sh|py|js|ts|mjs)\b`)

func checkDeployScript(program, rest string) Verdict {
	candidates := []string{}
	if m := scriptFile.FindStringSubmatch(program); m != nil && filepath.Base(program) == program {
		candidates = append(candidates, m[2])
	}
	if shell.Shells[program] || interpreter[program] || program == "bun" {
		for _, m := range scriptFile.FindAllStringSubmatch(rest, -1) {
			candidates = append(candidates, m[2])
		}
	}
	for _, name := range candidates {
		if deploys(name, true) {
			return risk("it runs a deployment script")
		}
	}
	return Verdict{}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func checkRm(args []string) Verdict {
	recursive := false
	var targets []string
	for _, a := range args {
		lower := strings.ToLower(a)
		switch {
		case strings.HasPrefix(a, "--"):
			recursive = recursive || lower == "--recursive" || lower == "--recurse"
		case strings.HasPrefix(a, "-") && regexp.MustCompile(`^-[rRfidvIx]+$`).MatchString(a):
			recursive = recursive || strings.ContainsAny(a, "rR") // rm -rf, -fr, -R
		case strings.HasPrefix(a, "-"):
			name := lower[1:] // PowerShell parameters may be abbreviated: -r, -rec, -recurse
			recursive = recursive || (len(name) >= 1 && strings.HasPrefix("recurse", name))
		case len(a) == 2 && a[0] == '/' && (a[1]|0x20) >= 'a' && (a[1]|0x20) <= 'z': // a Windows switch; /* is a target
			recursive = recursive || lower == "/s" // del /s, rd /s
		default:
			targets = append(targets, a)
		}
	}
	if !recursive {
		return Verdict{}
	}
	var found []Verdict // every target is checked: a harmless first one must not hide ~ or /
	for _, t := range targets {
		found = append(found, rmTarget(t))
	}
	return strictest(found)
}

// rmTarget checks one target of a recursive delete.
func rmTarget(t string) Verdict {
	t = cleanTarget(t)
	if wholeTop.MatchString(t) {
		return Verdict{Decision: "deny", Reason: "it deletes everything a wildcard matches at the top of the disk or your home (" + t + ")"}
	}
	if rootGlob.MatchString(t) { // ~/*.log, ~/build-*: maybe meant, but it reaches folders in your home
		return risk("it deletes everything a wildcard matches in your home folder (" + t + ")")
	}
	if systemDirs.MatchString(t) {
		return Verdict{Decision: "deny", Reason: "it deletes a system or home folder (" + t + ")"}
	}
	if m := homeFolder.FindStringSubmatch(t); m != nil {
		if personal[m[2]] {
			return Verdict{Decision: "deny", Reason: "it deletes a whole folder in your home (" + t + ")"}
		}
		return risk("it deletes a whole folder in your home (" + t + ")")
	}
	clean := strings.TrimRight(t, "/")
	if clean == "." || clean == ".." || clean == "*" || clean == "./*" || clean == "../*" || clean == ".git" || strings.HasSuffix(clean, "/.git") {
		return risk("it deletes the whole project or its Git history (" + t + ")")
	}
	return Verdict{}
}

func checkGit(args []string, cwd string) Verdict {
	args = append([]string(nil), args...)
	var config []string
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		flag := args[0]
		args = args[1:]
		if (flag == "-C" || flag == "-c" || flag == "--git-dir" || flag == "--work-tree") && len(args) > 0 {
			value := args[0]
			args = args[1:]
			config = append(config, value)
			if flag == "-C" {
				cwd = filepath.Join(cwd, value)
			}
		}
	}
	var tls Verdict
	for _, c := range config {
		if regexp.MustCompile(`(?i)sslverify=(false|0)`).MatchString(c) {
			tls = risk("it turns off TLS certificate checks")
		}
	}
	return strictest([]Verdict{gitAction(args, cwd), tls}) // the push itself is judged even with TLS off
}

// gitAction checks a git command after its global options.
func gitAction(args []string, cwd string) Verdict {
	if len(args) == 0 {
		return Verdict{}
	}
	action, rest := args[0], args[1:]
	line := strings.Join(rest, " ")
	switch action {
	case "push":
		plain := nonFlags(rest)
		var branches []string
		if len(plain) > 1 {
			for _, ref := range plain[1:] {
				parts := strings.Split(ref, ":")
				branches = append(branches, strings.TrimPrefix(strings.TrimLeft(parts[len(parts)-1], "+"), "refs/heads/"))
			}
		}
		if len(branches) == 0 || (len(branches) == 1 && branches[0] == "HEAD") {
			branches = []string{currentBranch(cwd)}
		}
		forced := regexp.MustCompile(`(^| )(--force(-with-lease|-if-includes)?(=\S+)?|-\w*f\w*)( |$)`).MatchString(line)
		deletes := regexp.MustCompile(`(^| )(--delete|-d|--mirror|--prune)( |$)`).MatchString(line)
		for _, p := range plain[min(1, len(plain)):] {
			forced = forced || strings.HasPrefix(p, "+")
			deletes = deletes || strings.HasPrefix(p, ":")
		}
		var unknown Verdict // a branch only known when it runs; decided after the branches that are written out
		for i, b := range branches {
			if strings.Contains(b, shell.Runtime) || strings.Contains(b, "$") {
				here := currentBranch(cwd)
				switch {
				case (forced || deletes) && !protected.MatchString(here):
					// "$(echo main)" may name any branch, main included: on a protected branch the
					// command is judged as pushing it (and denied); elsewhere it asks in every mode
					unknown = Verdict{Decision: "ask", Reason: "it rewrites or deletes a branch that is only known when it runs"}
					branches[i] = ""
				case here == "":
					unknown = Verdict{Decision: "ask", Reason: "it pushes to a branch that is only known when it runs"}
					branches[i] = ""
				default:
					branches[i] = here
				}
			}
		}
		if unknown.Decision != "" {
			for _, b := range branches {
				if protected.MatchString(b) && (forced || deletes) {
					return Verdict{Decision: "deny", Reason: "it rewrites or deletes the protected branch `" + b + "`"}
				}
			}
			return unknown
		}
		target := ""
		for _, b := range branches {
			if protected.MatchString(b) {
				target = b
				break
			}
		}
		switch {
		case target != "" && (forced || deletes):
			return Verdict{Decision: "deny", Reason: "it rewrites or deletes the protected branch `" + target + "`"}
		case target != "":
			return risk("it pushes straight to the protected branch `" + target + "`")
		case forced || deletes:
			return risk("it rewrites or deletes a remote branch")
		case contains(rest, "--no-verify"):
			return risk("it skips the repository's Git hooks")
		}
	case "commit":
		for _, a := range rest {
			if a == "--no-verify" || regexp.MustCompile(`^-[a-z]*n[a-z]*$`).MatchString(a) {
				return risk("it skips the repository's Git hooks")
			}
		}
	case "reset":
		if contains(rest, "--hard") {
			return risk("it throws away uncommitted work")
		}
	case "checkout":
		if len(rest) > 0 && rest[len(rest)-1] == "." {
			return risk("it throws away uncommitted work")
		}
	case "restore":
		if contains(rest, ".") && !contains(rest, "--staged") {
			return risk("it throws away uncommitted work")
		}
	case "stash":
		if len(rest) > 0 && (rest[0] == "drop" || rest[0] == "clear") {
			return risk("it throws away uncommitted work")
		}
	case "branch":
		if contains(rest, "-D") || (contains(rest, "--delete") && contains(rest, "--force")) {
			return risk("it deletes a branch that may not be merged")
		}
	case "clean":
		if regexp.MustCompile(`(^| )-\w*f`).MatchString(line) && !regexp.MustCompile(`(^| )(-\w*n\w*|--dry-run)( |$)`).MatchString(line) {
			return risk("it deletes untracked files")
		}
	case "filter-branch", "filter-repo":
		return risk("it rewrites Git history")
	case "reflog":
		if len(rest) > 0 && rest[0] == "expire" {
			return risk("it rewrites Git history")
		}
	}
	return Verdict{}
}

func currentBranch(cwd string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if cwd == "" {
		cwd = "."
	}
	out, err := exec.CommandContext(ctx, "git", "-C", cwd, "symbolic-ref", "--short", "-q", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func isSecretFile(arg string) bool {
	arg = strings.SplitN(arg, ";", 2)[0]
	return secretFile.MatchString(arg) && !exampleEnv.MatchString(arg)
}

func checkUpload(program string, args []string, rest string) Verdict {
	sends := program == "scp" || program == "rsync" || program == "nc" || program == "ftp" ||
		regexp.MustCompile(`(^| )(-d|--data\S*|-F|--form|-T|--upload-file|--post-file\S*|--body-file\S*)`).MatchString(rest)
	remote := !(program == "scp" || program == "rsync") || regexp.MustCompile(`\S+:`).MatchString(rest)
	if sends && remote {
		for _, a := range args {
			if isSecretFile(a) {
				return Verdict{Decision: "deny", Reason: "it sends a secrets file over the network"}
			}
		}
	}
	if secrets.Contains(rest) {
		return Verdict{Decision: "ask", Reason: "it has a real credential on the command line"}
	}
	if program == "curl" && regexp.MustCompile(`(^| )(-\w*k\w*|--insecure)( |$)`).MatchString(rest) &&
		!regexp.MustCompile(`https?://(localhost|127\.0\.0\.1|\[::1\]|[\w.-]+\.(localhost|test))`).MatchString(rest) {
		return risk("it turns off TLS certificate checks")
	}
	return Verdict{}
}

func remoteDatabase(text string) bool {
	var hosts []string
	for _, m := range urlHost.FindAllStringSubmatch(text, -1) {
		hosts = append(hosts, m[1])
	}
	for _, m := range hostFlag.FindAllStringSubmatch(text, -1) {
		hosts = append(hosts, m[1])
	}
	for _, h := range hosts {
		if !localHosts[h] {
			return true
		}
	}
	return false
}

func checkSQL(sql, command string) Verdict {
	sql = quotedValue.ReplaceAllString(sql, "$1 ''") // values are not statements
	if destructive.MatchString(sql) {
		return risk("it destroys database objects or data")
	}
	for _, statement := range strings.Split(sql, ";") {
		if unbounded.MatchString(statement) && !whereWord.MatchString(statement) {
			return risk("it changes every row of a table (no WHERE)")
		}
	}
	if remoteDatabase(command) && mutating.MatchString(sql) {
		return risk("it changes data on a remote database")
	}
	return Verdict{}
}

func sqlFiles(args []string, cwd string) string {
	var text strings.Builder
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "-f", "--file", "-i", "--input-file":
			path := args[i+1]
			if !filepath.IsAbs(path) {
				path = filepath.Join(cwd, path)
			}
			if info, err := os.Stat(path); err == nil && info.Size() < 1_000_000 {
				data, _ := os.ReadFile(path)
				text.WriteString("\n" + regexp.MustCompile(`--[^\n]*`).ReplaceAllString(string(data), ""))
			}
		}
	}
	return text.String()
}

// innerCommand is the command line that ssh, docker exec or kubectl exec runs somewhere else.
func innerCommand(program string, args []string) string {
	switch program {
	case "ssh":
		skip := false
		for i, a := range args {
			switch {
			case skip:
				skip = false
			case regexp.MustCompile(`^-[bcDEeFIiJLlmOopQRSWw]$`).MatchString(a):
				skip = true
			case !strings.HasPrefix(a, "-"):
				return strings.Join(args[i+1:], " ")
			}
		}
	case "docker", "podman", "kubectl":
		at := -1
		for i, a := range args[:min(4, len(args))] {
			if a == "exec" {
				at = i
				break
			}
		}
		if at < 0 {
			return ""
		}
		rest := args[at+1:]
		if i := indexOf(rest, "--"); i >= 0 {
			rest = rest[i+1:]
		} else {
			for len(rest) > 0 && strings.HasPrefix(rest[0], "-") {
				if regexp.MustCompile(`^-(e|u|w|-env|-user|-workdir)$`).MatchString(rest[0]) {
					rest = rest[min(2, len(rest)):]
				} else {
					rest = rest[1:]
				}
			}
			if len(rest) > 0 {
				rest = rest[1:]
			}
		}
		if len(rest) > 0 && shell.Shells[filepath.Base(rest[0])] {
			if i := indexOf(rest, "-c"); i >= 0 && i+1 < len(rest) {
				return rest[i+1]
			}
		}
		quoted := make([]string, len(rest))
		for i, a := range rest {
			if strings.ContainsAny(a, " \t'\"") {
				quoted[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
			} else {
				quoted[i] = a
			}
		}
		return strings.Join(quoted, " ")
	}
	return ""
}

func indexOf(list []string, s string) int {
	for i, x := range list {
		if x == s {
			return i
		}
	}
	return -1
}

// Write checks a Write, Edit or NotebookEdit call.
func Write(path, content string) Verdict {
	path = strings.ReplaceAll(path, `\`, "/")
	name := filepath.Base(path)
	if regexp.MustCompile(`^\.env\.(prod|production|live)[\w.-]*$`).MatchString(name) || regexp.MustCompile(`(^|/)(id_(rsa|ed25519|ecdsa)|[\w.-]+\.(pem|p12|pfx|key))$`).MatchString(path) {
		return risk("`" + name + "` holds production settings or a private key")
	}
	if !strings.HasPrefix(name, ".env") && secrets.Contains(content) {
		return Verdict{Decision: "deny", Reason: "the content has a real credential; keep it in an ignored .env file or a secret manager and read it from the environment"}
	}
	if isSteelgateFile(path, false) {
		return selfVerdict(path)
	}
	return Verdict{}
}

// selfProtect finds a command that switches Steelgate off or changes where it comes from. It runs
// beside check, not inside it, so no other ask found first (production, TLS) can hide it, and its ask
// holds in every permission mode.
func selfProtect(c shell.Command) Verdict {
	program, args := strings.TrimSuffix(strings.ToLower(c.Program), ".exe"), c.Args
	name := program
	if a, ok := aliases[program]; ok {
		name = a
	}
	if program != "" && !steelgate(name) { // steelgate itself is judged precisely by steelgateAsk below
		named := strings.ToLower(c.Program + " " + strings.Join(args, " "))
		mentions := strings.Contains(named, "steelgate") || strings.Contains(named, "claudeforge")
		for _, a := range c.Assignments {
			upper := strings.ToUpper(a)
			own := strings.HasPrefix(upper, "STEELGATE_") || strings.HasPrefix(upper, "CLAUDEFORGE_")
			// STEELGATE_BASE_URL=... bash -c 'steelgate update': the variable reaches what the program
			// runs. It counts in front of a shell or a command that names Steelgate; HOME= only in front
			// of a command that names Steelgate (HOME=/tmp/x go test is ordinary).
			runsOthers := shell.Shells[program] || program == "eval" || program == "source" || program == "." || program == "xargs" || program == "parallel"
			if forgeLocation(a) && ((own && runsOthers) || mentions) {
				return Verdict{Decision: "ask", Reason: "it moves Steelgate's settings, skill server or download source for the command it runs"}
			}
		}
	}
	switch {
	case program == "": // only assignments: with `set -a` (or a later export) they reach the commands that follow
		for _, a := range c.Assignments {
			if forgeLocation(a) && !strings.HasPrefix(strings.ToUpper(a), "HOME=") {
				return Verdict{Decision: "ask", Reason: "it moves Steelgate's settings, skill server, download source or program for the commands that follow"}
			}
		}
	case program == "printf" || program == "read" || program == "mapfile" || program == "readarray":
		for _, a := range args { // printf -v NAME, read NAME: with `set -a` these reach the commands that follow
			if locationName.MatchString(a) && forgeLocation(a+"=") {
				return Verdict{Decision: "ask", Reason: "it sets one of Steelgate's location variables"}
			}
		}
	case program == "export" || program == "declare" || program == "typeset" || program == "setx" || program == "local" || program == "readonly":
		for _, a := range args {
			if forgeLocation(a) && !strings.HasPrefix(strings.ToUpper(a), "HOME") && !strings.HasPrefix(strings.ToUpper(a), "USERPROFILE") {
				return Verdict{Decision: "ask", Reason: "it moves Steelgate's settings or skill server for the commands that follow"}
			}
		}
	case program == "claude" && len(args) >= 3 && args[0] == "plugin" && (args[1] == "uninstall" || args[1] == "remove" || args[1] == "disable" ||
		(args[1] == "marketplace" && (args[2] == "remove" || args[2] == "rm"))):
		for _, a := range args[2:] {
			if !strings.HasPrefix(a, "-") && (strings.HasPrefix(a, "steelgate") || strings.HasPrefix(a, "claudeforge")) {
				return Verdict{Decision: "ask", Reason: "it switches Steelgate off (its guard and checks stop until it is installed again)"}
			}
		}
	case steelgate(name):
		if len(args) > 0 && args[0] == "run" {
			for _, a := range c.Assignments {
				if forgeLocation(a) {
					return Verdict{Decision: "ask", Reason: "it moves Steelgate's settings, skill server or download source for the command it runs"}
				}
			}
			return Verdict{}
		}
		if reason := steelgateAsk(args, c.Assignments); reason != "" {
			return Verdict{Decision: "ask", Reason: "it " + reason}
		}
	}
	return Verdict{}
}

// steelgateFiles are Steelgate's own folder and program, and the Claude Code files that switch it on
// (settings files, installed plugins), with the folders that hold them. Changing, moving or deleting
// them turns the guard off, so the guard always asks first, in every permission mode. Paths are
// matched after cleanTarget and in lower case (macOS and Windows disks ignore case).
var steelgateFiles = regexp.MustCompile(`(^|/)\.(steelgate|claudeforge)(/|$)|(^|/)\.local/bin/(steelgate|claudeforge)[^/]*$|(^|/)programs/(steelgate|claudeforge)(/|$)|(^|/)\.claude/(settings(\.local)?\.json|plugins)(/|$)`)

// steelgateFolders hold steelgateFiles among others: deleting or moving the whole folder, or
// unpacking into it, reaches them too; copying one more file into it does not.
var steelgateFolders = regexp.MustCompile(`(^|/)\.local/bin/?$|(^|/)\.claude/?$`)

// protectedPaths are the same files as written in commands, for globs: ~/.steel* or ~/.claude/plugin?
// reach them without spelling them out.
var protectedPaths = []string{"~/.steelgate", "~/.claudeforge", "~/.local/bin/steelgate", "~/.local/bin/claudeforge",
	"~/.claude/settings.json", "~/.claude/settings.local.json", "~/.claude/plugins"}

// protectedFolders are steelgateFolders as written in commands.
var protectedFolders = []string{"~/.local/bin", "~/.claude"}

// isSteelgateFile reports a target, as written in a command or a tool call, that is one of
// steelgateFiles (or, with folders, steelgateFolders), or a glob that can match one.
func isSteelgateFile(t string, folders bool) bool {
	t = strings.ToLower(cleanTarget(strings.Trim(strings.ReplaceAll(t, `\`, "/"), `"'`)))
	if steelgateFiles.MatchString(t) || (folders && steelgateFolders.MatchString(t)) {
		return true
	}
	if !strings.ContainsAny(t, "*?[") {
		return false
	}
	for _, prefix := range []string{"${home}", "$home", "$env:userprofile"} {
		if strings.HasPrefix(t, prefix) {
			t = "~" + t[len(prefix):]
		}
	}
	if !strings.HasPrefix(t, "~/") {
		return false // a relative glob (rm *) is about the current folder, not the home folder
	}
	glob, err := regexp.Compile("^" + globPattern(t) + "$")
	if err != nil {
		return false
	}
	paths := protectedPaths
	if folders {
		paths = append(append([]string(nil), paths...), protectedFolders...)
	}
	for _, p := range paths {
		if glob.MatchString(p) {
			return true
		}
	}
	return false
}

// globPattern turns a shell glob into a regular expression: * and ? stay within one folder.
func globPattern(g string) string {
	var b strings.Builder
	for i := 0; i < len(g); i++ {
		switch c := g[i]; c {
		case '*':
			b.WriteString(`[^/]*`)
		case '?':
			b.WriteString(`[^/]`)
		case '[':
			if j := strings.IndexByte(g[i:], ']'); j > 1 {
				set := strings.Replace(g[i+1:i+j], "!", "^", 1)
				b.WriteString("[" + strings.ReplaceAll(set, `\`, `\\`) + "]")
				i += j
				continue
			}
			b.WriteString(`\[`)
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return b.String()
}

// scriptFiles are the files sed or perl edits: its arguments without options, option values (-e
// SCRIPT) and, for sed without -e or -f, the script itself (the first plain argument).
func scriptFiles(args []string, valued map[string]bool, sed bool) []string {
	var files []string
	scriptGiven := !sed
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case valued[a]:
			scriptGiven = true
			i++
		case strings.HasPrefix(a, "--expression=") || strings.HasPrefix(a, "--file="):
			scriptGiven = true
		case strings.HasPrefix(a, "-") && len(a) > 1:
		case a == "":
		default:
			files = append(files, a)
		}
	}
	if !scriptGiven && len(files) > 0 {
		files = files[1:]
	}
	return files
}

func selfVerdict(target string) Verdict {
	return Verdict{Decision: "ask", Reason: "it changes Steelgate itself or the Claude Code settings that switch it on (" + target + ")"}
}

// selfChange asks before a command deletes, moves or rewrites Steelgate's own files or the Claude
// Code settings that switch it on (rm ~/.local/bin/steelgate, sed -i on ~/.claude/settings.json,
// cp x ~/.claude/, curl -o ~/.local/bin/steelgate).
func selfChange(c shell.Command) Verdict {
	program := strings.TrimSuffix(strings.ToLower(filepath.Base(c.Program)), ".exe")
	args := c.Args
	var targets, wholes []string     // files written; folders deleted, moved or unpacked into as a whole
	value := func(names ...string) { // the value of an option: -o FILE, -oFILE, --output=FILE
		for i, a := range args {
			for _, n := range names {
				switch {
				case a == n && i+1 < len(args):
					targets = append(targets, args[i+1])
				case strings.HasPrefix(a, n+"="):
					targets = append(targets, a[len(n)+1:])
				case len(n) == 2 && n[1] != '-' && strings.HasPrefix(a, n) && len(a) > 2 && !strings.HasPrefix(a, "--"):
					targets = append(targets, a[2:])
				case len(n) == 2 && n[1] != '-' && i+1 < len(args) && regexp.MustCompile(`^-[A-Za-z]+$`).MatchString(a) && strings.HasSuffix(a, n[1:]):
					targets = append(targets, args[i+1]) // -fsSLo FILE: the last letter of a group takes the value
				}
			}
		}
	}
	switch program {
	case "rm", "rmdir", "unlink", "shred", "chmod", "chown", "chflags", "truncate", "tee", "rd", "del", "erase",
		"remove-item", "ri", "rename-item", "ren", "rni", "set-content", "sc", "add-content", "ac", "clear-content", "clc",
		"out-file", "new-item", "ni":
		targets = nonFlags(args)
		wholes = targets
	case "mv", "move", "move-item", "mi", "cp", "copy", "copy-item", "cpi", "install", "rsync", "ditto", "ln":
		files := nonFlags(args)
		if program == "mv" || program == "move" || program == "move-item" || program == "mi" || program == "ln" {
			targets = append(targets, files...) // moving the settings away switches Steelgate off too
			if len(files) > 1 {
				wholes = files[:len(files)-1] // moving ~/.claude itself away; moving a file into it is judged by its name there
			}
		} else if len(files) > 0 {
			targets = append(targets, files[len(files)-1])
		}
		value("-Destination", "-destination", "--target-directory")
		if program != "rsync" && program != "ditto" { // rsync -t keeps modification times
			value("-t")
		}
		if len(files) > 1 { // into a folder: the folder and the name each file gets there
			dest := files[len(files)-1]
			for _, f := range files[:len(files)-1] {
				targets = append(targets, strings.TrimRight(dest, `/\`)+"/"+filepath.Base(strings.ReplaceAll(f, `\`, "/")))
			}
		}
	case "sed", "gsed":
		for _, a := range args {
			if a == "--in-place" || strings.HasPrefix(a, "--in-place=") || regexp.MustCompile(`^-[nrEsuz]*i`).MatchString(a) {
				targets = scriptFiles(args, set("-e --expression -f --file"), true)
				break
			}
		}
	case "perl", "ruby":
		for _, a := range args {
			if regexp.MustCompile(`^-[0-9lnpaswF]*i`).MatchString(a) {
				targets = scriptFiles(args, set("-e -E -M -I -m -r"), false)
				break
			}
		}
	case "curl":
		value("-o", "--output", "--output-dir")
	case "wget":
		value("-O", "--output-document", "-P", "--directory-prefix")
	case "tar", "bsdtar", "unzip":
		extracts := program == "unzip"
		letters := regexp.MustCompile(`^[A-Za-z]*x[A-Za-z]*$`)
		for i, a := range args { // tar -xzf, tar xzf (only as its first argument), --extract
			extracts = extracts || a == "--extract" || a == "--get" ||
				(strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && letters.MatchString(a[1:])) || (i == 0 && letters.MatchString(a))
		}
		if extracts { // unpacking into ~/.claude can replace its settings; a backup only reads it
			value("-C", "--directory", "-d")
			wholes = targets
		}
	case "dd":
		for _, a := range args {
			if strings.HasPrefix(a, "of=") {
				targets = append(targets, a[3:])
			}
		}
	}
	for _, t := range targets {
		if isSteelgateFile(t, false) {
			return selfVerdict(t)
		}
	}
	for _, t := range wholes {
		if isSteelgateFile(t, true) {
			return selfVerdict(t)
		}
	}
	return Verdict{}
}

// fedByXargs reports a command run by xargs or parallel, whose last arguments come from input.
func fedByXargs(argv []string) bool {
	for _, a := range argv {
		switch strings.TrimSuffix(strings.ToLower(filepath.Base(a)), ".exe") {
		case "xargs", "parallel":
			return true
		case "steelgate", "claudeforge":
			return false
		}
	}
	return false
}

// steelgate reports the Steelgate command under its current or its former name (claudeforge,
// until 0.5.0): both run the same program.
func steelgate(program string) bool {
	program = strings.TrimSuffix(strings.TrimSuffix(program, ".previous"), ".exe") // the rollback copies run it too
	return program == "steelgate" || program == "claudeforge"
}

// goos is the system commands run on; tests set it to check Windows rules.
var goos = runtime.GOOS

// shellJoin rebuilds a command line from parsed arguments, quoting the ones that need it.
func shellJoin(args []string) string {
	quoted := make([]string, len(args))
	for i, a := range args {
		if a != "" && regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./~-]+$`).MatchString(a) {
			quoted[i] = a
		} else {
			quoted[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
	}
	return strings.Join(quoted, " ")
}

// cleanTarget folds the spellings of a path that name the same folder (//*, /./*, ~//*, /., /tmp/../*) so the
// checks see the folder rm would reach. A leading ~ or $HOME stays as it is.
func cleanTarget(t string) string {
	if t == "" {
		return t
	}
	// path.Clean would let .. cancel ~ out (~/../me/* would become me/*). Home stands in as a real
	// folder under /Users, so going above it reaches /Users, which the checks protect.
	const home = "/Users/~home"
	for _, prefix := range []string{"${HOME}", "$HOME", "~"} {
		if t == prefix || strings.HasPrefix(t, prefix+"/") {
			c := path.Clean(home + t[len(prefix):])
			if c == home || strings.HasPrefix(c, home+"/") {
				return prefix + c[len(home):]
			}
			return c
		}
	}
	return path.Clean(t)
}
