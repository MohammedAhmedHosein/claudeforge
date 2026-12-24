package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
  init zsh|bash [--theme]  print the integration, for: eval "$(steelgate shell init zsh)"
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
		return Fail(io, "usage: steelgate shell init zsh|bash [--theme]")
	}
	theme := has(args, "--theme")
	switch args[0] {
	case "zsh":
		fmt.Fprint(io.Stdout, zshInit(theme))
	case "bash":
		fmt.Fprint(io.Stdout, bashInit())
	default:
		return Fail(io, "steelgate shell supports zsh and bash, not %s", printable(args[0], 20))
	}
	return ExitOK
}

// zshInit is sourced by every interactive zsh. It runs inside a function so that nothing in it can
// end the user's .zshrc early, does nothing without a terminal or without steelgate, and shows the
// logo once per terminal window (not in nested shells, scripts or IDE task runners).
func zshInit(theme bool) string {
	themeBlock := ""
	if theme {
		themeBlock = `
  autoload -Uz vcs_info
  zstyle ':vcs_info:git:*' formats '%F{245}on%f %F{42}%b%f'
  add-zsh-hook precmd vcs_info
  PROMPT='%F{141}╭─%f %B%F{141}steel%F{45}gate%f%b %F{75}%~%f ${vcs_info_msg_0_}
%F{141}╰─%f%(?.%F{42}.%F{203})❯%f '`
	}
	return `# Steelgate for zsh: the logo in new terminals, a prompt segment and tab completion.
# Loaded by: eval "$(steelgate shell init zsh)"   Turn parts off with STEELGATE_NO_BANNER=1 or STEELGATE_NO_PROMPT=1.
_steelgate_init() {
  [[ -o interactive ]] || return 0
  (( $+commands[steelgate] )) || return 0
  if [[ -z $STEELGATE_NO_BANNER && -z $STEELGATE_BANNER_SHOWN && -t 1 && $TERM != dumb ]]; then
    export STEELGATE_BANNER_SHOWN=1
    steelgate shell banner 2>/dev/null
  fi
  autoload -Uz add-zsh-hook
  _steelgate_precmd() { STEELGATE_PROMPT=$(steelgate shell prompt --zsh 2>/dev/null) }
  add-zsh-hook precmd _steelgate_precmd
  setopt prompt_subst
  if [[ -z $STEELGATE_NO_PROMPT && -z $RPROMPT ]]; then
    RPROMPT='${STEELGATE_PROMPT}'
  fi` + themeBlock + `
` + indent(completionScript("zsh"), "  ") + `
  (( $+functions[compdef] )) && compdef _steelgate steelgate
  (( $+aliases[sgui] || $+commands[sgui] )) || alias sgui='steelgate ui'
  (( $+aliases[sgdoc] || $+commands[sgdoc] )) || alias sgdoc='steelgate doctor'
  (( $+aliases[sgrun] || $+commands[sgrun] )) || alias sgrun='steelgate run --'
  return 0
}
_steelgate_init
unfunction _steelgate_init
`
}

// bashInit is the same for bash. Readline needs \001 and \002 around colour codes in a prompt that
// comes from a variable; shell prompt --bash adds them.
func bashInit() string {
	return `# Steelgate for bash: the logo in new terminals, a prompt segment and tab completion.
# Loaded by: eval "$(steelgate shell init bash)"   Turn parts off with STEELGATE_NO_BANNER=1 or STEELGATE_NO_PROMPT=1.
_steelgate_init() {
  [[ $- == *i* ]] || return 0
  command -v steelgate >/dev/null 2>&1 || return 0
  if [[ -z $STEELGATE_NO_BANNER && -z $STEELGATE_BANNER_SHOWN && -t 1 && $TERM != dumb ]]; then
    export STEELGATE_BANNER_SHOWN=1
    steelgate shell banner 2>/dev/null
  fi
  _steelgate_prompt_command() { STEELGATE_PROMPT="$(steelgate shell prompt --bash 2>/dev/null)"; }
  case ";${PROMPT_COMMAND};" in
    *";_steelgate_prompt_command;"*) ;;
    *) PROMPT_COMMAND="_steelgate_prompt_command${PROMPT_COMMAND:+;$PROMPT_COMMAND}" ;;
  esac
  if [[ -z $STEELGATE_NO_PROMPT && $PS1 != *STEELGATE_PROMPT* ]]; then
    PS1='${STEELGATE_PROMPT:+$STEELGATE_PROMPT }'"$PS1"
  fi
` + indent(completionScript("bash"), "  ") + `
  alias sgui >/dev/null 2>&1 || command -v sgui >/dev/null 2>&1 || alias sgui='steelgate ui'
  alias sgdoc >/dev/null 2>&1 || command -v sgdoc >/dev/null 2>&1 || alias sgdoc='steelgate doctor'
  alias sgrun >/dev/null 2>&1 || command -v sgrun >/dev/null 2>&1 || alias sgrun='steelgate run --'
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

// shellBanner prints the wordmark with the version and one line of live status. It reads only local
// files, so a new terminal opens without delay.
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
	if db, err := store.Open(store.Path(home)); err == nil {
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
		root, branch := gitInfo(cwd)
		if branch != "" || isRepo(root) || gate.ProjectRoot(cwd) != "" {
			gateRoot := root
			if branch == "" && !isRepo(root) {
				gateRoot = gate.ProjectRoot(cwd)
			}
			if g := gatePart(p, db, gateRoot); !strings.Contains(g, "not run") {
				parts = append(parts, g)
			}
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

// shellPrompt is the prompt segment: Steelgate's shield, and the last gate in this project. It
// starts no other program (git is read from .git) and answers in a few milliseconds.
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
	root, branch := gitInfo(cwd)
	gateRoot := root
	if branch == "" && !isRepo(root) {
		gateRoot = gate.ProjectRoot(cwd)
	}
	if gateRoot != "" {
		if db, err := store.Open(store.Path(home)); err == nil {
			defer db.Close()
			var data string
			if db.QueryRow(`SELECT data FROM gate_results WHERE project = ?`, gateRoot).Scan(&data) == nil {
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
	}
	return out // fixed glyphs and words only: nothing in it is read as a % escape by zsh
}

// ---- install and uninstall ---------------------------------------------------------------------

const (
	blockStart  = "# >>> steelgate shell >>>"
	blockEnd    = "# <<< steelgate shell <<<"
	pluginMark  = "# Steelgate Oh My Zsh plugin (steelgate shell install)"
	themeMark   = "# Steelgate Oh My Zsh theme (steelgate shell install)"
	themeOldTag = "# steelgate: was "
)

// shellTarget is where install puts things for this user.
type shellTarget struct {
	shell     string // zsh or bash
	rc        string // ~/.zshrc or ~/.bashrc, links followed
	omz       string // Oh My Zsh's folder, when it is used
	omzCustom string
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
		omz := io.Getenv("ZSH")
		if omz == "" {
			omz = filepath.Join(home, ".oh-my-zsh")
		}
		if _, err := os.Stat(filepath.Join(omz, "oh-my-zsh.sh")); err == nil {
			t.omz = omz
			t.omzCustom = io.Getenv("ZSH_CUSTOM")
			if t.omzCustom == "" {
				t.omzCustom = filepath.Join(omz, "custom")
			}
		}
	case "bash":
		t.rc = filepath.Join(home, ".bashrc")
	default:
		return t, fmt.Errorf("your shell is %s; steelgate shell supports zsh and bash (add eval \"$(steelgate shell init zsh)\" yourself if your shell can run it)", printable(t.shell, 20))
	}
	if real, err := filepath.EvalSymlinks(t.rc); err == nil {
		t.rc = real // a dotfiles link: edit the file it points to, keep the link
	}
	return t, nil
}

var omzSource = regexp.MustCompile(`(?m)^[ \t]*(source|\.)[ \t]+["']?\$\{?ZSH\}?/oh-my-zsh\.sh`)
var omzTheme = regexp.MustCompile(`(?m)^([ \t]*ZSH_THEME=)(["']?)([^"'\n#]*)(["']?)[ \t]*$`)
var omzSwitched = regexp.MustCompile(`(?m)^([ \t]*ZSH_THEME=)"steelgate" ` + regexp.QuoteMeta(themeOldTag) + `(.*)$`)

func shellInstall(io IO, theme bool) int {
	p := term.New(io.Stdout, io.Getenv)
	t, err := findShellTarget(io)
	if err != nil {
		return Fail(io, "%v", err)
	}
	rc, _ := os.ReadFile(t.rc)
	text := string(rc)
	saved, err := backup.Create(filepath.Join(env.ForgeHome(io.Getenv), "backups"), "before-shell", map[string]string{"shell/" + filepath.Base(t.rc): t.rc})
	if err != nil {
		return Fail(io, "backup failed, nothing was changed: %v", err)
	}
	p.Step(term.Backup, "Backed up", "%s to %s", term.Home(t.rc), term.Home(saved.Path))
	block := blockStart + "\n" + `command -v steelgate >/dev/null 2>&1 && eval "$(steelgate shell init ` + t.shell + `)"` + "\n" + blockEnd + "\n"
	switch {
	case strings.Contains(text, blockStart):
		p.Step(term.OK, "Shell", "already set up in %s", term.Home(t.rc))
	case t.omz != "":
		plugin := filepath.Join(t.omzCustom, "plugins", "steelgate")
		if err := os.MkdirAll(plugin, 0o755); err != nil {
			return Fail(io, "%v", err)
		}
		pluginText := pluginMark + "\n(( $+commands[steelgate] )) && eval \"$(steelgate shell init zsh)\"\n"
		if err := fsutil.WriteAtomic(filepath.Join(plugin, "steelgate.plugin.zsh"), []byte(pluginText), 0o644); err != nil {
			return Fail(io, "%v", err)
		}
		os.MkdirAll(filepath.Join(t.omzCustom, "themes"), 0o755)
		if err := fsutil.WriteAtomic(filepath.Join(t.omzCustom, "themes", "steelgate.zsh-theme"), []byte(omzThemeFile), 0o644); err != nil {
			return Fail(io, "%v", err)
		}
		line := blockStart + "\nplugins+=(steelgate)\n" + blockEnd + "\n"
		if loc := omzSource.FindStringIndex(text); loc != nil {
			text = text[:loc[0]] + line + text[loc[0]:] // plugins must be listed before Oh My Zsh loads
		} else {
			text += "\n" + block // no `source $ZSH/oh-my-zsh.sh` found: load it directly
		}
		p.Step(term.Plugin, "Oh My Zsh", "steelgate plugin and theme added to %s", term.Home(t.omzCustom))
	default:
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += "\n" + block
	}
	if theme && t.omz != "" {
		if m := omzTheme.FindStringSubmatchIndex(text); m != nil && !strings.Contains(text[m[0]:m[1]], "steelgate") {
			old := text[m[4]:m[9]] // the value as written, quotes included, to restore exactly
			text = text[:m[0]] + text[m[2]:m[3]] + `"steelgate" ` + themeOldTag + old + text[m[1]:]
			p.Step(term.Sparkle, "Theme", "ZSH_THEME is now steelgate (was %s)", printable(old, 40))
		}
	}
	if string(rc) != text {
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

func shellUninstall(io IO) int {
	p := term.New(io.Stdout, io.Getenv)
	t, err := findShellTarget(io)
	if err != nil {
		return Fail(io, "%v", err)
	}
	rc, _ := os.ReadFile(t.rc)
	text := regexp.MustCompile(`(?s)\n?`+regexp.QuoteMeta(blockStart)+`.*?`+regexp.QuoteMeta(blockEnd)+`\n?`).ReplaceAllString(string(rc), "\n")
	text = omzSwitched.ReplaceAllString(text, "${1}${2}") // ZSH_THEME back to what it was
	text = strings.TrimRight(text, "\n") + "\n"
	if strings.TrimSpace(string(rc)) != "" && text != string(rc) {
		if _, err := backup.Create(filepath.Join(env.ForgeHome(io.Getenv), "backups"), "before-shell-uninstall", map[string]string{"shell/" + filepath.Base(t.rc): t.rc}); err != nil {
			return Fail(io, "backup failed, nothing was changed: %v", err)
		}
		mode := os.FileMode(0o644)
		if info, err := os.Stat(t.rc); err == nil {
			mode = info.Mode().Perm()
		}
		if err := fsutil.WriteAtomic(t.rc, []byte(text), mode); err != nil {
			return Fail(io, "%v", err)
		}
		p.Step(term.Broom, "Removed", "Steelgate from %s", term.Home(t.rc))
	}
	if t.omz != "" {
		for path, mark := range map[string]string{
			filepath.Join(t.omzCustom, "plugins", "steelgate", "steelgate.plugin.zsh"): pluginMark,
			filepath.Join(t.omzCustom, "themes", "steelgate.zsh-theme"):                themeMark,
		} {
			if data, err := os.ReadFile(path); err == nil && strings.HasPrefix(string(data), mark) { // only files Steelgate wrote
				os.Remove(path)
				os.Remove(filepath.Dir(path)) // the plugin folder, when empty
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
	if strings.Contains(string(rc), blockStart) {
		p.Step(term.OK, "Shell", "set up in %s", term.Home(t.rc))
	} else {
		p.Step(term.Warn, "Shell", "not set up: steelgate shell install")
	}
	if t.omz != "" {
		p.Step(term.Plugin, "Oh My Zsh", "found at %s", term.Home(t.omz))
	}
	return ExitOK
}

// omzThemeFile is the steelgate theme for Oh My Zsh: folder, git branch and state, and Steelgate's
// segment on the right.
const omzThemeFile = themeMark + `
# Folder, git branch and state on the first line, a prompt that turns red after a failed command on
# the second, and Steelgate's guard and gate on the right.
PROMPT='%F{141}╭─%f %B%F{141}steel%F{45}gate%f%b %F{75}%~%f $(git_prompt_info)
%F{141}╰─%f%(?.%F{42}.%F{203})❯%f '
ZSH_THEME_GIT_PROMPT_PREFIX="%F{245}on%f %F{42}"
ZSH_THEME_GIT_PROMPT_SUFFIX="%f"
ZSH_THEME_GIT_PROMPT_DIRTY=" %F{214}✱%f"
ZSH_THEME_GIT_PROMPT_CLEAN=""
RPROMPT='${STEELGATE_PROMPT}'
`
