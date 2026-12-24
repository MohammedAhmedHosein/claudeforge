package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/MohammedAhmedHosein/steelgate/internal/backup"
	"github.com/MohammedAhmedHosein/steelgate/internal/env"
	"github.com/MohammedAhmedHosein/steelgate/internal/fsutil"
	"github.com/MohammedAhmedHosein/steelgate/internal/gate"
	"github.com/MohammedAhmedHosein/steelgate/internal/setup"
	"github.com/MohammedAhmedHosein/steelgate/internal/store"
	"github.com/MohammedAhmedHosein/steelgate/internal/term"
	"github.com/MohammedAhmedHosein/steelgate/internal/version"
)

func init() {
	Register(&Command{Name: "shell", Summary: "terminal logo, prompt and tab completion for zsh and bash (Oh My Zsh too)", Run: runShell})
}

const shellUsage = `usage: steelgate shell <command>

  install [--theme]        add Steelgate to your shell: the logo in new terminals, a prompt segment
                           and tab completion (an Oh My Zsh plugin, or a block in ~/.zshrc or ~/.bashrc);
                           --theme also switches Oh My Zsh to the steelgate theme
  uninstall                remove everything install added
  status                   show what is installed
  init zsh|bash           print the integration (the block install adds loads it)
  banner                   print the logo and a status line
  prompt [--zsh|--bash]    print the prompt segment
  completion zsh|bash      print tab completion

Set STEELGATE_NO_BANNER=1 or STEELGATE_NO_PROMPT=1 to turn off one part.`

func runShell(io IO, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(io.Stderr, shellUsage)
		return ExitUsage
	}
	rest := args[1:]
	switch args[0] {
	case "init":
		return shellInit(io, rest)
	case "banner":
		shellBanner(io)
		return ExitOK
	case "prompt":
		fmt.Fprint(io.Stdout, shellPrompt(io, has(rest, "--zsh"), has(rest, "--bash")))
		return ExitOK
	case "completion":
		if len(rest) == 0 || (rest[0] != "zsh" && rest[0] != "bash") {
			return Fail(io, "usage: steelgate shell completion zsh|bash")
		}
		fmt.Fprint(io.Stdout, completionScript(rest[0]))
		return ExitOK
	case "install":
		return shellInstall(io, has(rest, "--theme"))
	case "uninstall":
		return shellUninstall(io)
	case "status":
		return shellStatus(io)
	case "-h", "--help", "help":
		fmt.Fprintln(io.Stdout, shellUsage)
		return ExitOK
	}
	fmt.Fprintln(io.Stderr, shellUsage)
	return ExitUsage
}

func has(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// ---- init: what the shell runs at start -------------------------------------------------------

func shellInit(io IO, args []string) int {
	if len(args) == 0 {
		return Fail(io, "usage: steelgate shell init zsh|bash")
	}
	bin := selfPath()
	switch args[0] {
	case "zsh":
		fmt.Fprint(io.Stdout, zshInit(bin))
	case "bash":
		fmt.Fprint(io.Stdout, bashInit(bin))
	default:
		return Fail(io, "steelgate shell supports zsh and bash, not %s", printable(args[0], 20))
	}
	return ExitOK
}

// selfPath is this program's own path. The integration calls Steelgate by it, so it keeps working
// when the folder holding steelgate joins PATH later in the start-up files, or not at all.
func selfPath() string {
	if p, err := os.Executable(); err == nil {
		return p
	}
	return "steelgate"
}

// shQuote single-quotes a word for sh, bash and zsh.
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// zshInit is evaluated by every interactive zsh. It runs inside a function, so nothing in it can end
// the user's .zshrc early; it does nothing without a terminal; every variable it reads may be unset
// (set -u); it changes no shell option; and it shows the logo once per terminal (not again in a
// shell started inside it). Its precmd hook leaves $? alone, as zsh restores it after hooks.
func zshInit(bin string) string {
	return `# Steelgate for zsh: the logo in new terminals, a prompt segment and tab completion.
# Loaded by the block that steelgate shell install adds. Turn parts off with STEELGATE_NO_BANNER=1 or STEELGATE_NO_PROMPT=1.
typeset -g _steelgate_bin=` + shQuote(bin) + `
_steelgate_init() {
  [[ -o interactive ]] || return 0
  [[ -x $_steelgate_bin ]] || return 0
  if [[ -z ${STEELGATE_NO_BANNER-} && ${STEELGATE_BANNER_SHOWN-} != ${TTY:-none} && -t 1 && ${TERM:-dumb} != dumb ]]; then
    export STEELGATE_BANNER_SHOWN=${TTY:-none}
    "$_steelgate_bin" shell banner 2>/dev/null
  fi
  autoload -Uz add-zsh-hook
  typeset -g _steelgate_rprompt=
  _steelgate_precmd() {
    STEELGATE_PROMPT=$("$_steelgate_bin" shell prompt --zsh 2>/dev/null)
    # the right prompt is Steelgate's only while it is empty or still what Steelgate put there, so a
    # theme or .zshrc that sets RPROMPT keeps it
    if [[ -z ${STEELGATE_NO_PROMPT-} && ( -z ${RPROMPT-} || ${RPROMPT-} == "$_steelgate_rprompt" ) ]]; then
      RPROMPT=$STEELGATE_PROMPT
      _steelgate_rprompt=$RPROMPT
    fi
    return 0
  }
  if [[ -z ${STEELGATE_NO_PROMPT-} ]]; then
    add-zsh-hook precmd _steelgate_precmd
  fi
` + indent(completionScript("zsh"), "  ") + `
  if (( $+functions[compdef] )); then
    compdef _steelgate steelgate
  else
    # compinit has not run yet (a plain .zshrc may run it later): register at the first prompt
    _steelgate_compdef() {
      add-zsh-hook -d precmd _steelgate_compdef
      (( $+functions[compdef] )) && compdef _steelgate steelgate
      return 0
    }
    add-zsh-hook precmd _steelgate_compdef
  fi
  (( $+aliases[sgui] || $+functions[sgui] || $+builtins[sgui] || $+commands[sgui] )) || alias sgui="${(q)_steelgate_bin} ui"
  (( $+aliases[sgdoc] || $+functions[sgdoc] || $+builtins[sgdoc] || $+commands[sgdoc] )) || alias sgdoc="${(q)_steelgate_bin} doctor"
  (( $+aliases[sgrun] || $+functions[sgrun] || $+builtins[sgrun] || $+commands[sgrun] )) || alias sgrun="${(q)_steelgate_bin} run --"
  return 0
}
_steelgate_init
unfunction _steelgate_init
`
}

// bashInit is the same for bash. Readline needs \001 and \002 around colour codes in a prompt that
// comes from a variable; shell prompt --bash adds them. The prompt command runs after the user's
// own, so theirs still see the last command's $? and PIPESTATUS, and it returns that $? again.
func bashInit(bin string) string {
	return `# Steelgate for bash: the logo in new terminals, a prompt segment and tab completion.
# Loaded by the block that steelgate shell install adds. Turn parts off with STEELGATE_NO_BANNER=1 or STEELGATE_NO_PROMPT=1.
_steelgate_bin=` + shQuote(bin) + `
_steelgate_init() {
  [[ $- == *i* ]] || return 0
  [[ -x $_steelgate_bin ]] || return 0
  local here
  here=$(tty 2>/dev/null) || here=none
  if [[ -z ${STEELGATE_NO_BANNER-} && ${STEELGATE_BANNER_SHOWN-} != "$here" && -t 1 && ${TERM:-dumb} != dumb ]]; then
    export STEELGATE_BANNER_SHOWN=$here
    "$_steelgate_bin" shell banner 2>/dev/null
  fi
  _steelgate_prompt_command() {
    local status=$?
    STEELGATE_PROMPT=$("$_steelgate_bin" shell prompt --bash 2>/dev/null)
    return $status
  }
  if [[ -n ${STEELGATE_NO_PROMPT-} ]]; then
    : # no prompt segment, so nothing runs at each prompt
  elif [[ $(declare -p PROMPT_COMMAND 2>/dev/null) == "declare -a"* ]]; then # bash 5.1+ may hold a list
    [[ " ${PROMPT_COMMAND[*]} " == *" _steelgate_prompt_command "* ]] || PROMPT_COMMAND+=(_steelgate_prompt_command)
  else
    case "${PROMPT_COMMAND-}" in
      *_steelgate_prompt_command*) ;;
      # a new line ends whatever comes before it: "a; b; ", "a &", "a # note"
      *) PROMPT_COMMAND="${PROMPT_COMMAND:+${PROMPT_COMMAND}
}_steelgate_prompt_command" ;;
    esac
  fi
  if [[ -z ${STEELGATE_NO_PROMPT-} && ${PS1-} != *STEELGATE_PROMPT* ]]; then
    PS1='${STEELGATE_PROMPT:+$STEELGATE_PROMPT }'"${PS1-}"
  fi
` + indent(completionScript("bash"), "  ") + `
  local q
  q=$(printf %q "$_steelgate_bin")
  alias sgui >/dev/null 2>&1 || type sgui >/dev/null 2>&1 || alias sgui="$q ui"
  alias sgdoc >/dev/null 2>&1 || type sgdoc >/dev/null 2>&1 || alias sgdoc="$q doctor"
  alias sgrun >/dev/null 2>&1 || type sgrun >/dev/null 2>&1 || alias sgrun="$q run --"
  return 0
}
_steelgate_init
unset -f _steelgate_init
`
}

func indent(s, by string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = by + l
		}
	}
	return strings.Join(lines, "\n")
}

// ---- completion --------------------------------------------------------------------------------

// subcommands are the second words tab completion offers.
var subcommands = map[string][]string{
	"backup":  {"create", "list", "restore"},
	"bench":   {"compress", "startup"},
	"catalog": {"status", "search", "show", "update", "apply", "rollback", "list", "findings", "online"},
	"gate":    {"detect", "baseline", "run", "attest", "report"},
	"history": {"status", "enable", "disable", "retention", "sessions", "show", "search", "export", "delete"},
	"map":     {"find", "impact", "changed"},
	"shell":   {"install", "uninstall", "status", "init", "banner", "prompt", "completion"},
}

func completionScript(shell string) string {
	var names []string
	for name, c := range commands {
		if !c.Hidden {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if shell == "bash" {
		var b strings.Builder
		b.WriteString("_steelgate_complete() {\n  local cur=${COMP_WORDS[COMP_CWORD]}\n  if (( COMP_CWORD == 1 )); then\n")
		fmt.Fprintf(&b, "    COMPREPLY=($(compgen -W %q -- \"$cur\"))\n", strings.Join(names, " "))
		b.WriteString("    return\n  fi\n  case ${COMP_WORDS[1]} in\n")
		for _, name := range sortedKeys(subcommands) {
			fmt.Fprintf(&b, "    %s) (( COMP_CWORD == 2 )) && COMPREPLY=($(compgen -W %q -- \"$cur\")) ;;\n", name, strings.Join(subcommands[name], " "))
		}
		b.WriteString("    *) COMPREPLY=($(compgen -f -- \"$cur\")) ;;\n  esac\n}\ncomplete -F _steelgate_complete steelgate\n")
		return b.String()
	}
	var b strings.Builder
	b.WriteString("_steelgate() {\n  local -a cmds\n  cmds=(\n")
	for _, name := range names {
		fmt.Fprintf(&b, "    %s\n", zshQuote(name+":"+commands[name].Summary))
	}
	b.WriteString("  )\n  if (( CURRENT == 2 )); then\n    _describe 'steelgate command' cmds\n    return\n  fi\n  case $words[2] in\n")
	for _, name := range sortedKeys(subcommands) {
		fmt.Fprintf(&b, "    %s) (( CURRENT == 3 )) && compadd -- %s ;;\n", name, strings.Join(subcommands[name], " "))
	}
	b.WriteString("    *) _files ;;\n  esac\n}\n")
	return b.String()
}

func sortedKeys(m map[string][]string) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// zshQuote single-quotes a word for zsh; _describe reads "name:description", so colons in the
// description are escaped.
func zshQuote(s string) string {
	name, desc, _ := strings.Cut(s, ":")
	desc = strings.ReplaceAll(desc, ":", `\:`)
	return "'" + strings.ReplaceAll(name+":"+desc, "'", `'\''`) + "'"
}

// ---- banner and prompt -------------------------------------------------------------------------

// shellRoot is the project the gate results are kept under, found without starting a program:
// the repository root read from .git, else the folder with the project's build file.
func shellRoot(cwd string) string {
	root, branch := gitInfo(cwd)
	if branch != "" || isRepo(root) {
		return root
	}
	return gate.MarkerRoot(cwd)
}

// openStore opens the history database only when it exists: a banner must not create one.
func openStore(home string) (*store.DB, bool) {
	path := store.Path(home)
	if _, err := os.Stat(path); err != nil {
		return nil, false
	}
	db, err := store.Open(path)
	return db, err == nil
}

// shellBanner prints the wordmark with the version and one line of live status. It reads only local
// files and starts no other program, so a new terminal opens without delay.
func shellBanner(io IO) {
	p := term.New(io.Stdout, io.Getenv)
	p.Logo("v"+strings.TrimPrefix(version.Version, "v"), "the engineering framework for Claude Code")
	home := env.ForgeHome(io.Getenv)
	cwd, _ := os.Getwd()
	var parts []string
	if m, _ := setup.LoadManifest(home); m != nil {
		parts = append(parts, p.Glyph(term.Shield)+p.Paint(term.Emerald, "guard on"))
	} else {
		parts = append(parts, p.Glyph(term.Shield)+p.Paint(term.Amber, "not connected to Claude Code (steelgate install)"))
	}
	if db, ok := openStore(home); ok {
		defer db.Close()
		var active string
		var skills, sessions int
		if db.QueryRow(`SELECT value FROM kv WHERE key = 'catalog.active'`).Scan(&active) == nil && active != "" {
			db.QueryRow(`SELECT COUNT(*) FROM catalog_skills WHERE tag = ? AND status = 'approved'`, active).Scan(&skills)
		}
		db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE started_at >= ?`, time.Now().AddDate(0, 0, -7).UTC().Format(time.RFC3339)).Scan(&sessions)
		if skills > 0 {
			parts = append(parts, p.Glyph(term.Books)+fmt.Sprintf("%s skills", thousands(skills)))
		}
		parts = append(parts, p.Glyph(term.Brain)+fmt.Sprintf("%d sessions this week", sessions))
		if g := gatePart(p, db, shellRoot(cwd)); !strings.Contains(g, "not run") {
			parts = append(parts, g)
		}
	}
	fmt.Fprintln(io.Stdout, "  "+strings.Join(parts, p.Dim("  ·  ")))
	fmt.Fprintln(io.Stdout, "  "+p.Dim("steelgate")+" start Claude Code here   "+p.Dim("steelgate ui")+" dashboard   "+p.Dim("steelgate doctor")+" check")
	fmt.Fprintln(io.Stdout)
}

func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// shellPrompt is the prompt segment: Steelgate's lock, and the last gate in this project. It starts
// no other program (git is read from .git) and answers in a few milliseconds. It holds fixed glyphs
// and words only, so nothing a folder or branch is called can reach the prompt.
func shellPrompt(io IO, zsh, bash bool) string {
	fancy := io.Getenv("STEELGATE_STYLE") != "plain"
	home := env.ForgeHome(io.Getenv)
	if m, _ := setup.LoadManifest(home); m == nil {
		return ""
	}
	wrap := func(code, text string) string {
		if !fancy {
			return text
		}
		start, end := "\x1b["+code+"m", "\x1b[0m"
		switch {
		case zsh:
			return "%{" + start + "%}" + text + "%{" + end + "%}"
		case bash:
			return "\x01" + start + "\x02" + text + "\x01" + end + "\x02"
		}
		return start + text + end
	}
	shield := "sg"
	if fancy {
		shield = "🔒" // the same lock as the status line and banner
	}
	out := wrap("38;5;42", shield)
	cwd, _ := os.Getwd()
	if db, ok := openStore(home); ok {
		defer db.Close()
		var data string
		if db.QueryRow(`SELECT data FROM gate_results WHERE project = ?`, shellRoot(cwd)).Scan(&data) == nil {
			var r gate.Result
			if json.Unmarshal([]byte(data), &r) == nil {
				switch code, _, _ := gate.Ready(r.Gates); code {
				case 0:
					out += " " + wrap("38;5;42", map[bool]string{true: "✓", false: "gate ok"}[fancy])
				case 1:
					out += " " + wrap("38;5;203", map[bool]string{true: "✗", false: "gate failed"}[fancy])
				default:
					out += " " + wrap("38;5;214", map[bool]string{true: "●", false: "gate unverified"}[fancy])
				}
			}
		}
	}
	return out
}

// ---- install and uninstall ---------------------------------------------------------------------

// The block install adds is marked so that uninstall removes exactly the bytes it added: its first
// line says how many newlines were put before it ("sep=N") and whether the file was created.
const (
	blockStart  = "# >>> steelgate shell >>>"
	blockEnd    = "# <<< steelgate shell <<<"
	pluginMark  = "# Steelgate Oh My Zsh plugin (steelgate shell install)"
	themeMark   = "# Steelgate Oh My Zsh theme (steelgate shell install)"
	themeOldTag = " # steelgate: was "
)

// shellGOOS is the system the start-up files are chosen for (a variable so tests can pick one).
var shellGOOS = runtime.GOOS

// shellTarget is where install puts things for this user.
type shellTarget struct {
	shell     string // zsh or bash
	rc        string // the start-up file, links followed
	omz       string // Oh My Zsh's folder, when it is used
	omzCustom string // its custom folder; "" when it cannot be worked out
}

func findShellTarget(io IO) (shellTarget, error) {
	home := env.UserHome(io.Getenv)
	t := shellTarget{shell: filepath.Base(io.Getenv("SHELL"))}
	switch t.shell {
	case "zsh":
		dir := io.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		t.rc = filepath.Join(dir, ".zshrc")
	case "bash":
		t.rc = bashStartFile(home)
	default:
		return t, fmt.Errorf("your shell is %s; steelgate shell supports zsh and bash", printable(t.shell, 20))
	}
	if real, err := filepath.EvalSymlinks(t.rc); err == nil {
		t.rc = real // a dotfiles link: edit the file it points to, keep the link
	}
	if t.shell == "zsh" {
		dir := io.Getenv("ZDOTDIR")
		if dir == "" {
			dir = home
		}
		zshenv, _ := os.ReadFile(filepath.Join(dir, ".zshenv"))
		zshrc, _ := os.ReadFile(t.rc)
		rc := append(append(zshenv, '\n'), zshrc...) // .zshenv is read first, so .zshrc wins
		omz := io.Getenv("ZSH")
		if omz == "" {
			if v, ok := expandPath(assigned(string(rc), "ZSH"), home, ""); ok && v != "" {
				omz = v
			} else {
				omz = filepath.Join(home, ".oh-my-zsh")
			}
		}
		if _, err := os.Stat(filepath.Join(omz, "oh-my-zsh.sh")); err == nil {
			t.omz = omz
			// .zshrc usually sets ZSH_CUSTOM without exporting it, so read it there as well
			custom := io.Getenv("ZSH_CUSTOM")
			if custom == "" {
				custom = assigned(string(rc), "ZSH_CUSTOM")
			}
			switch v, ok := expandPath(custom, home, omz); {
			case custom == "":
				t.omzCustom = filepath.Join(omz, "custom")
			case ok:
				t.omzCustom = v
			}
		}
	}
	return t, nil
}

var loadsBashrc = regexp.MustCompile(`(?m)^[^#\n]*(^|[\s;&|])(\.|source)\s+["']?[^\s"'#;]*\.bashrc\b`)

// bashStartFile is the file an interactive bash in a new terminal reads. Linux terminals start
// non-login shells, which read ~/.bashrc. macOS terminals start login shells, which read the first
// of ~/.bash_profile, ~/.bash_login and ~/.profile; when that one loads ~/.bashrc, ~/.bashrc is used.
func bashStartFile(home string) string {
	if shellGOOS != "darwin" {
		return filepath.Join(home, ".bashrc")
	}
	for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
		path := filepath.Join(home, name)
		if data, err := os.ReadFile(path); err == nil {
			if loadsBashrc.Match(data) {
				return filepath.Join(home, ".bashrc")
			}
			return path
		}
	}
	return filepath.Join(home, ".bash_profile")
}

// assigned is the last value a start-up file gives NAME (NAME=..., export NAME=...), unquoted.
func assigned(text, name string) string {
	re := regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?` + name + `=(.*)$`)
	value := ""
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		v := strings.TrimSpace(strings.TrimSuffix(m[1], "\r"))
		switch {
		case len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && strings.IndexByte(v[1:], v[0]) >= 0:
			v = v[1 : 1+strings.IndexByte(v[1:], v[0])]
		default:
			if i := strings.Index(v, " #"); i >= 0 {
				v = strings.TrimSpace(v[:i])
			}
		}
		value = v
	}
	return value
}

var (
	homeVar = regexp.MustCompile(`\$\{HOME\}|\$HOME\b`)
	zshVar  = regexp.MustCompile(`\$\{ZSH\}|\$ZSH\b`)
)

// expandPath expands ~, $HOME and $ZSH in a folder from a start-up file. ok is false when anything
// else would have to be expanded by the shell.
func expandPath(v, home, zsh string) (string, bool) {
	if v == "" {
		return "", true
	}
	if v == "~" || strings.HasPrefix(v, "~/") {
		v = home + v[1:]
	}
	v = homeVar.ReplaceAllLiteralString(v, home) // $HOME, not $HOMEBREW_PREFIX
	if zsh != "" {
		v = zshVar.ReplaceAllLiteralString(v, zsh) // $ZSH, not $ZSH_DOTFILES
	}
	if strings.ContainsAny(v, "$`") || !filepath.IsAbs(v) {
		return "", false
	}
	return filepath.Clean(v), true
}

// loader is the body of the block: it finds steelgate on PATH or where it was at install time, and
// loads the integration, using only what a successful run printed. It runs steelgate from / and
// hides its errors (builtin cd, -q in zsh: the user's cd functions and chpwd hooks must not run
// and print into what is evaluated): a version from before
// steelgate shell (after a rollback) must not print its usage, or read a folder as a project, in
// every new terminal. bash's block may land in ~/.profile, which sh also reads, so it checks
// that bash is reading it.
func loader(shell string) string {
	bin := shQuote(selfPath())
	if shell == "zsh" {
		return "_sg=${commands[steelgate]:-" + bin + "}\n[[ -x $_sg ]] && _sg_init=$(builtin cd -q / && \"$_sg\" shell init zsh 2>/dev/null) && eval \"$_sg_init\"\nunset _sg _sg_init\n"
	}
	return "if [ -n \"${BASH_VERSION-}\" ]; then\n  _sg=$(command -v steelgate 2>/dev/null || printf '%s' " + bin + ")\n  [ -x \"$_sg\" ] && _sg_init=$(builtin cd / && \"$_sg\" shell init bash 2>/dev/null) && eval \"$_sg_init\"\n  unset _sg _sg_init\nfi\n"
}

func block(body string, sep int, created bool) string {
	head := blockStart
	if sep > 0 {
		head += fmt.Sprintf(" sep=%d", sep)
	}
	if created {
		head += " created"
	}
	return head + "\n" + body + blockEnd + "\n"
}

// removeBlocks takes out every block install added, with the newlines it put before each. created
// reports that install created the file.
func removeBlocks(text string) (out string, created bool) {
	for {
		i := strings.Index(text, blockStart)
		if i < 0 {
			return text, created
		}
		head := text[i:]
		if nl := strings.IndexByte(head, '\n'); nl >= 0 {
			head = head[:nl]
		}
		j := strings.Index(text[i:], blockEnd)
		if j < 0 {
			return text, created // the end marker was deleted by hand: leave the file alone
		}
		end := i + j + len(blockEnd)
		if strings.HasPrefix(text[end:], "\r\n") {
			end += 2
		} else if strings.HasPrefix(text[end:], "\n") {
			end++
		}
		start, sep := i, 0
		if k := strings.Index(head, "sep="); k >= 0 {
			fmt.Sscanf(head[k+len("sep="):], "%d", &sep)
		}
		for ; sep > 0 && start > 0 && text[start-1] == '\n'; sep-- {
			start--
		}
		created = created || strings.Contains(head, " created")
		text = text[:start] + text[end:]
	}
}

var omzSource = regexp.MustCompile(`(?m)^[ \t]*(source|\.)[ \t]+["']?\$\{?ZSH\}?/oh-my-zsh\.sh`)
var omzThemeLine = regexp.MustCompile(`(?m)^([ \t]*(?:export[ \t]+)?ZSH_THEME=)(.*)$`)

func shellInstall(io IO, theme bool) int {
	p := term.New(io.Stdout, io.Getenv)
	t, err := findShellTarget(io)
	if err != nil {
		return Fail(io, "%v", err)
	}
	rc, readErr := os.ReadFile(t.rc)
	created := os.IsNotExist(readErr)
	text := string(rc)
	saved, err := backup.Create(filepath.Join(env.ForgeHome(io.Getenv), "backups"), "before-shell", map[string]string{"shell/" + filepath.Base(t.rc): t.rc})
	if err != nil {
		return Fail(io, "backup failed, nothing was changed: %v", err)
	}
	p.Step(term.Backup, "Backed up", "%s to %s", term.Home(t.rc), term.Home(saved.Path))
	appendBlock := func() {
		sep := 0
		switch {
		case text == "":
		case strings.HasSuffix(text, "\n"):
			sep = 1
		default:
			sep = 2
		}
		text += strings.Repeat("\n", sep) + block(loader(t.shell), sep, created)
	}
	usePlugin := t.omz != "" && t.omzCustom != ""
	if t.omz != "" && t.omzCustom == "" {
		p.Step(term.Warn, "Oh My Zsh", "its custom folder (ZSH_CUSTOM) could not be worked out, so Steelgate loads from %s instead of as a plugin", term.Home(t.rc))
	}
	switch {
	case strings.Contains(text, blockStart):
		p.Step(term.OK, "Shell", "already set up in %s", term.Home(t.rc))
	case usePlugin && omzSource.MatchString(text):
		if err := writeOMZFiles(t); err != nil {
			return Fail(io, "%v", err)
		}
		loc := omzSource.FindStringIndex(text)
		// listed before Oh My Zsh loads; when ZSH_CUSTOM is set somewhere Steelgate did not read, the
		// plugin is not where Oh My Zsh looks, and the integration loads directly instead
		body := "if [[ -f ${ZSH_CUSTOM:-${ZSH-}/custom}/plugins/steelgate/steelgate.plugin.zsh ]]; then\n  plugins+=(steelgate)\nelse\n" + indent(loader("zsh"), "  ") + "\nfi\n"
		text = text[:loc[0]] + block(body, 0, false) + text[loc[0]:]
		p.Step(term.Plugin, "Oh My Zsh", "steelgate plugin and theme added to %s", term.Home(t.omzCustom))
	default:
		appendBlock()
	}
	if theme {
		_, themeErr := os.Stat(filepath.Join(t.omzCustom, "themes", "steelgate.zsh-theme"))
		switch m := omzThemeLine.FindStringSubmatchIndex(text); {
		case !usePlugin || themeErr != nil || !omzSource.MatchString(text):
			p.Step(term.Warn, "Theme", "the steelgate theme needs Oh My Zsh with a known custom folder; your prompt is unchanged")
		case m == nil:
			p.Step(term.Warn, "Theme", `no ZSH_THEME line in %s: add ZSH_THEME="steelgate" yourself`, term.Home(t.rc))
		case len(omzThemeLine.FindAllStringIndex(text, -1)) > 1:
			p.Step(term.Warn, "Theme", `%s sets ZSH_THEME more than once, so the theme was left alone: set ZSH_THEME="steelgate" yourself`, term.Home(t.rc))
		case strings.Contains(text[m[4]:m[5]], "steelgate"):
		default:
			original := text[m[0]:m[1]]
			text = text[:m[0]] + text[m[2]:m[3]] + `"steelgate"` + themeOldTag + original + text[m[1]:]
			p.Step(term.Sparkle, "Theme", "ZSH_THEME is now steelgate (uninstall puts back: %s)", printable(strings.TrimSpace(original), 60))
		}
	}
	if string(rc) != text || created {
		mode := os.FileMode(0o644)
		if info, err := os.Stat(t.rc); err == nil {
			mode = info.Mode().Perm()
		}
		if err := fsutil.WriteAtomic(t.rc, []byte(text), mode); err != nil {
			return Fail(io, "%v", err)
		}
		p.Step(term.Shield, "Shell", "Steelgate added to %s", term.Home(t.rc))
	}
	p.Step(term.Party, "Done", "open a new terminal to see it (STEELGATE_NO_BANNER=1 or STEELGATE_NO_PROMPT=1 turns a part off)")
	return ExitOK
}

func writeOMZFiles(t shellTarget) error {
	plugin := filepath.Join(t.omzCustom, "plugins", "steelgate")
	if err := os.MkdirAll(plugin, 0o755); err != nil {
		return err
	}
	if err := fsutil.WriteAtomic(filepath.Join(plugin, "steelgate.plugin.zsh"), []byte(pluginMark+"\n"+loader("zsh")), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(t.omzCustom, "themes"), 0o755); err != nil {
		return err
	}
	return fsutil.WriteAtomic(filepath.Join(t.omzCustom, "themes", "steelgate.zsh-theme"), []byte(omzThemeFile), 0o644)
}

func shellUninstall(io IO) int {
	p := term.New(io.Stdout, io.Getenv)
	t, err := findShellTarget(io)
	if err != nil {
		return Fail(io, "%v", err)
	}
	rc, readErr := os.ReadFile(t.rc)
	text, created := removeBlocks(string(rc))
	// ZSH_THEME back to the line it was, byte for byte
	lines := strings.SplitAfter(text, "\n")
	for i, line := range lines {
		if k := strings.Index(line, `"steelgate"`+themeOldTag); k >= 0 && omzThemeLine.MatchString(strings.TrimRight(line, "\r\n")) {
			lines[i] = line[k+len(`"steelgate"`+themeOldTag):]
		}
	}
	text = strings.Join(lines, "")
	if readErr == nil && text != string(rc) {
		if _, err := backup.Create(filepath.Join(env.ForgeHome(io.Getenv), "backups"), "before-shell-uninstall", map[string]string{"shell/" + filepath.Base(t.rc): t.rc}); err != nil {
			return Fail(io, "backup failed, nothing was changed: %v", err)
		}
		if created && text == "" {
			if err := os.Remove(t.rc); err != nil {
				return Fail(io, "%v", err)
			}
			p.Step(term.Broom, "Removed", "%s, which Steelgate had created", term.Home(t.rc))
		} else {
			mode := os.FileMode(0o644)
			if info, err := os.Stat(t.rc); err == nil {
				mode = info.Mode().Perm()
			}
			if err := fsutil.WriteAtomic(t.rc, []byte(text), mode); err != nil {
				return Fail(io, "%v", err)
			}
			p.Step(term.Broom, "Removed", "Steelgate from %s", term.Home(t.rc))
		}
	}
	if t.omzCustom != "" {
		for path, mark := range map[string]string{
			filepath.Join(t.omzCustom, "plugins", "steelgate", "steelgate.plugin.zsh"): pluginMark,
			filepath.Join(t.omzCustom, "themes", "steelgate.zsh-theme"):                themeMark,
		} {
			if data, err := os.ReadFile(path); err == nil && strings.HasPrefix(string(data), mark) { // only files Steelgate wrote
				os.Remove(path)
				if strings.HasSuffix(filepath.Dir(path), filepath.Join("plugins", "steelgate")) {
					os.Remove(filepath.Dir(path)) // the plugin folder, when empty
				}
			}
		}
	}
	p.Step(term.OK, "Shell", "back to how it was; open a new terminal")
	return ExitOK
}

func shellStatus(io IO) int {
	p := term.New(io.Stdout, io.Getenv)
	t, err := findShellTarget(io)
	if err != nil {
		return Fail(io, "%v", err)
	}
	rc, _ := os.ReadFile(t.rc)
	switch {
	case !strings.Contains(string(rc), blockStart):
		p.Step(term.Warn, "Shell", "not set up: steelgate shell install")
	case strings.Contains(string(rc), "plugins+=(steelgate)"):
		plugin := filepath.Join(t.omzCustom, "plugins", "steelgate", "steelgate.plugin.zsh")
		if _, err := os.Stat(plugin); t.omzCustom == "" || err != nil {
			p.Step(term.Fail, "Oh My Zsh", "the steelgate plugin is listed but missing: run steelgate shell install again")
		} else {
			p.Step(term.OK, "Shell", "set up as an Oh My Zsh plugin in %s", term.Home(t.omzCustom))
		}
	default:
		p.Step(term.OK, "Shell", "set up in %s", term.Home(t.rc))
	}
	if t.omz != "" {
		p.Step(term.Plugin, "Oh My Zsh", "found at %s", term.Home(t.omz))
	}
	return ExitOK
}

// omzThemeFile is the steelgate theme for Oh My Zsh: folder, git branch and state, and a prompt
// that turns red after a failed command. Steelgate's segment on the right comes from the plugin.
const omzThemeFile = themeMark + `
PROMPT='%F{141}╭─%f %B%F{141}steel%F{45}gate%f%b %F{75}%~%f $(git_prompt_info)
%F{141}╰─%f%(?.%F{42}.%F{203})❯%f '
ZSH_THEME_GIT_PROMPT_PREFIX="%F{245}on%f %F{42}"
ZSH_THEME_GIT_PROMPT_SUFFIX="%f"
ZSH_THEME_GIT_PROMPT_DIRTY=" %F{214}✱%f"
ZSH_THEME_GIT_PROMPT_CLEAN=""
`
