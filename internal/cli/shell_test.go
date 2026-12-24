package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MohammedAhmedHosein/steelgate/internal/setup"
	"github.com/MohammedAhmedHosein/steelgate/internal/store"
)

func shellIO(home, shell string, extra map[string]string) (IO, *bytes.Buffer) {
	var out bytes.Buffer
	vars := map[string]string{"HOME": home, "SHELL": shell, "STEELGATE_HOME": filepath.Join(home, ".steelgate"), "STEELGATE_STYLE": "plain"}
	for k, v := range extra {
		vars[k] = v
	}
	return IO{Stdout: &out, Stderr: &out, Getenv: func(k string) string { return vars[k] }}, &out
}

// fakeSteelgate is a stand-in program for scripts that run the integration: the test binary itself
// must not be started by them (it would run the tests again).
func fakeSteelgate(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "steelgate")
	os.WriteFile(path, []byte("#!/bin/sh\n[ \"$2\" = prompt ] && printf 'SEGMENT'\nexit 0\n"), 0o755)
	return path
}

// runShell runs script in a fresh interactive shell without the user's start-up files.
func runShellScript(t *testing.T, shell, script string, pathFirst ...string) (string, bool) {
	t.Helper()
	bin, err := exec.LookPath(shell)
	if err != nil {
		return "", false
	}
	args := []string{"--norc", "--noprofile", "-i", "-c", script}
	if shell == "zsh" {
		args = []string{"-f", "-i", "-c", script}
	}
	cmd := exec.Command(bin, args...)
	path := "/usr/bin:/bin"
	if len(pathFirst) > 0 {
		path = pathFirst[0] + ":" + path
	}
	cmd.Env = []string{"HOME=" + t.TempDir(), "PATH=" + path, "TERM=dumb"}
	out, _ := cmd.CombinedOutput()
	return string(out), true
}

func TestShellInitIsValidAndQuiet(t *testing.T) {
	bin := fakeSteelgate(t)
	for shell, init := range map[string]string{"zsh": zshInit(bin), "bash": bashInit(bin)} {
		path, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		script := filepath.Join(t.TempDir(), "init."+shell)
		os.WriteFile(script, []byte(init), 0o644)
		if msg, err := exec.Command(path, "-n", script).CombinedOutput(); err != nil {
			t.Fatalf("%s rejects the integration: %v %s", shell, err, msg)
		}
		// A non-interactive shell (a script) is left untouched and prints nothing.
		if msg, err := exec.Command(path, "-c", "source "+script+"; echo end").CombinedOutput(); err != nil || strings.TrimSpace(string(msg)) != "end" {
			t.Fatalf("%s: a non-interactive shell must stay untouched: %v %q", shell, err, msg)
		}
	}
}

// The review: set -u users, prompt_subst, $? for the user's own prompt commands, aliases that would
// hide a function, and tab completion before compinit.
func TestShellInitKeepsTheUsersShellAsItWas(t *testing.T) {
	bin := fakeSteelgate(t)
	q := strings.ReplaceAll(bashInit(bin), "'", `'\''`)
	if out, ok := runShellScript(t, "bash", "set -u; eval '"+q+"'; false; _steelgate_prompt_command; echo status=$?; echo \"seg=$STEELGATE_PROMPT\""); ok {
		if strings.Contains(out, "unbound variable") || !strings.Contains(out, "status=1") || !strings.Contains(out, "seg=SEGMENT") {
			t.Errorf("bash: set -u must work and $? must survive the prompt command:\n%s", out)
		}
	}
	// Steelgate's prompt command runs after the user's own, whatever shape theirs has.
	for _, mine := range []string{`echo mine`, `history -a; history -c; history -r; `, `echo mine
`, `true &`, `echo mine # sync`, `echo mine;`} {
		m := strings.ReplaceAll(mine, "'", `'\''`)
		out, ok := runShellScript(t, "bash", "PROMPT_COMMAND='"+m+"'; eval '"+q+"'; eval \"$PROMPT_COMMAND\"; echo \"seg=$STEELGATE_PROMPT\"")
		if !ok {
			break
		}
		if strings.Contains(out, "syntax error") || !strings.Contains(out, "seg=SEGMENT") || (strings.Contains(mine, "echo") && !strings.Contains(out, "mine")) {
			t.Errorf("bash: PROMPT_COMMAND %q must still run, then Steelgate's:\n%s", mine, out)
		}
	}
	if out, ok := runShellScript(t, "bash", "STEELGATE_NO_PROMPT=1; eval '"+q+"'; echo \"pc=${PROMPT_COMMAND-}\""); ok && strings.Contains(out, "_steelgate") {
		t.Errorf("bash: with STEELGATE_NO_PROMPT=1 nothing runs at each prompt:\n%s", out)
	}
	if out, ok := runShellScript(t, "bash", "sgui() { echo mine; }; eval '"+q+"'; sgui"); ok && !strings.Contains(out, "mine") {
		t.Errorf("bash: an alias must not hide the user's function:\n%s", out)
	}
	z := strings.ReplaceAll(zshInit(bin), "'", `'\''`)
	if out, ok := runShellScript(t, "zsh", "setopt nounset; eval '"+z+"'; [[ -o prompt_subst ]] && print subst=on || print subst=off; _steelgate_precmd; print -r -- \"rp=$RPROMPT\""); ok {
		if strings.Contains(out, "parameter not set") || !strings.Contains(out, "subst=off") || !strings.Contains(out, "rp=SEGMENT") {
			t.Errorf("zsh: nounset must work, prompt_subst stays off, and the segment fills an empty RPROMPT:\n%s", out)
		}
	}
	if out, ok := runShellScript(t, "zsh", "RPROMPT=mine; eval '"+z+"'; _steelgate_precmd; print -r -- \"rp=$RPROMPT\""); ok && !strings.Contains(out, "rp=mine") {
		t.Errorf("zsh: a right prompt the user set is kept:\n%s", out)
	}
	if out, ok := runShellScript(t, "zsh", "eval '"+z+"'; autoload -Uz compinit; compinit -u -D; _steelgate_compdef; print -r -- \"comp=${_comps[steelgate]-}\""); ok && !strings.Contains(out, "comp=_steelgate") {
		t.Errorf("zsh: completion registers once compinit has run:\n%s", out)
	}
}

func writeOMZ(t *testing.T, home string) string {
	omz := filepath.Join(home, ".oh-my-zsh")
	os.MkdirAll(omz, 0o755)
	os.WriteFile(filepath.Join(omz, "oh-my-zsh.sh"), []byte("# omz\n"), 0o644)
	return omz
}

func TestShellInstallWithOhMyZshAndUninstall(t *testing.T) {
	home := t.TempDir()
	omz := writeOMZ(t, home)
	original := "export ZSH=\"$HOME/.oh-my-zsh\"\nZSH_THEME=\"robbyrussell\"  \nplugins=(\n  git\n)\nsource $ZSH/oh-my-zsh.sh\nalias ll='ls -l'\n"
	rc := filepath.Join(home, ".zshrc")
	os.WriteFile(rc, []byte(original), 0o600)
	io, out := shellIO(home, "/bin/zsh", nil)
	if code := runShell(io, []string{"install", "--theme"}); code != ExitOK {
		t.Fatalf("install: %d %s", code, out)
	}
	text := readString(rc)
	if !strings.Contains(text, "plugins+=(steelgate)") || strings.Index(text, "plugins+=(steelgate)") > strings.Index(text, "source $ZSH/oh-my-zsh.sh") {
		t.Fatalf("the plugin must be listed before Oh My Zsh loads:\n%s", text)
	}
	if !strings.Contains(text, `ZSH_THEME="steelgate"`) {
		t.Fatalf("--theme switches the theme:\n%s", text)
	}
	plugin := readString(filepath.Join(omz, "custom/plugins/steelgate/steelgate.plugin.zsh"))
	if !strings.Contains(plugin, shQuote(selfPath())) {
		t.Fatalf("the plugin must find steelgate even when it is not on PATH yet:\n%s", plugin)
	}
	if _, err := os.Stat(filepath.Join(omz, "custom/themes/steelgate.zsh-theme")); err != nil {
		t.Error("the theme was not written")
	}
	runShell(io, []string{"install", "--theme"}) // again: nothing doubles
	if strings.Count(readString(rc), "plugins+=(steelgate)") != 1 {
		t.Fatalf("a second install must not add the plugin twice:\n%s", readString(rc))
	}
	if code := runShell(io, []string{"uninstall"}); code != ExitOK {
		t.Fatalf("uninstall: %s", out)
	}
	if got := readString(rc); got != original {
		t.Fatalf("uninstall must restore the file byte for byte:\n%q\nwant\n%q", got, original)
	}
	if info, _ := os.Stat(rc); info.Mode().Perm() != 0o600 {
		t.Errorf("the file's mode changed to %v", info.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(omz, "custom/plugins/steelgate")); err == nil {
		t.Error("the plugin folder must be removed")
	}
}

// .zshrc sets ZSH_CUSTOM without exporting it: the plugin must go where Oh My Zsh looks.
func TestShellInstallReadsZshCustomFromZshrc(t *testing.T) {
	home := t.TempDir()
	writeOMZ(t, home)
	custom := filepath.Join(home, "dotfiles", "omz-custom")
	os.WriteFile(filepath.Join(home, ".zshrc"), []byte("ZSH=$HOME/.oh-my-zsh\nZSH_CUSTOM=~/dotfiles/omz-custom\nsource $ZSH/oh-my-zsh.sh\n"), 0o644)
	io, out := shellIO(home, "/bin/zsh", nil)
	runShell(io, []string{"install"})
	if _, err := os.Stat(filepath.Join(custom, "plugins/steelgate/steelgate.plugin.zsh")); err != nil {
		t.Fatalf("the plugin must go to ZSH_CUSTOM from .zshrc: %s", out)
	}
	// A custom folder that only the shell can work out: load directly, and leave the theme alone.
	home2 := t.TempDir()
	writeOMZ(t, home2)
	original := "ZSH_CUSTOM=$XDG_CONFIG_HOME/omz\nZSH_THEME=\"agnoster\"\nsource $ZSH/oh-my-zsh.sh\n"
	os.WriteFile(filepath.Join(home2, ".zshrc"), []byte(original), 0o644)
	io2, out2 := shellIO(home2, "/bin/zsh", nil)
	runShell(io2, []string{"install", "--theme"})
	text := readString(filepath.Join(home2, ".zshrc"))
	if strings.Contains(text, "plugins+=(steelgate)") || strings.Contains(text, `ZSH_THEME="steelgate"`) || !strings.Contains(text, "shell init zsh") {
		t.Fatalf("an unknown custom folder must fall back to loading directly, theme unchanged:\n%s\n%s", text, out2)
	}
	runShell(io2, []string{"uninstall"})
	if got := readString(filepath.Join(home2, ".zshrc")); got != original {
		t.Fatalf("uninstall must restore the file:\n%q", got)
	}
}

// Uninstall gives back exactly the bytes install found, whatever the file looked like.
func TestShellUninstallRestoresEveryShapeOfFile(t *testing.T) {
	for name, original := range map[string]string{
		"no final newline":     "export EDITOR=vim",
		"blank line at end":    "export EDITOR=vim\n\n",
		"CRLF":                 "export EDITOR=vim\r\n",
		"empty":                "",
		"omz source on line 1": "source $ZSH/oh-my-zsh.sh\nZSH_THEME=robbyrussell # mine\n",
		"export ZSH_THEME":     "export ZSH_THEME='ys'\t\nsource $ZSH/oh-my-zsh.sh\n",
	} {
		home := t.TempDir()
		if strings.Contains(original, "oh-my-zsh") {
			writeOMZ(t, home)
		}
		rc := filepath.Join(home, ".zshrc")
		os.WriteFile(rc, []byte(original), 0o644)
		io, out := shellIO(home, "/bin/zsh", nil)
		runShell(io, []string{"install", "--theme"})
		if strings.Contains(original, "ZSH_THEME") && !strings.Contains(readString(rc), `"steelgate"`) {
			t.Errorf("%s: the theme was not switched:\n%s\n%s", name, readString(rc), out)
		}
		runShell(io, []string{"uninstall"})
		if got := readString(rc); got != original {
			t.Errorf("%s: got %q, want %q", name, got, original)
		}
	}
	// No .zshrc at all: install creates one, uninstall removes it again.
	home := t.TempDir()
	io, _ := shellIO(home, "/bin/zsh", nil)
	runShell(io, []string{"install"})
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); err != nil {
		t.Fatal("install should create .zshrc")
	}
	runShell(io, []string{"uninstall"})
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); err == nil {
		t.Fatal("uninstall must remove the .zshrc that install created")
	}
}

func TestShellInstallPlainZshKeepsTheDotfilesLink(t *testing.T) {
	home := t.TempDir()
	dotfiles := filepath.Join(home, "dotfiles")
	os.MkdirAll(dotfiles, 0o755)
	original := "export EDITOR=vim\n"
	os.WriteFile(filepath.Join(dotfiles, "zshrc"), []byte(original), 0o644)
	os.Symlink(filepath.Join(dotfiles, "zshrc"), filepath.Join(home, ".zshrc"))
	io, out := shellIO(home, "/bin/zsh", nil)
	if code := runShell(io, []string{"install"}); code != ExitOK {
		t.Fatalf("install: %s", out)
	}
	if info, err := os.Lstat(filepath.Join(home, ".zshrc")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the ~/.zshrc link must stay a link")
	}
	if got := readString(filepath.Join(dotfiles, "zshrc")); !strings.Contains(got, "shell init zsh") || !strings.Contains(got, shQuote(selfPath())) {
		t.Fatalf("the block goes into the linked file and finds steelgate without PATH:\n%s", got)
	}
	runShell(io, []string{"uninstall"})
	if got := readString(filepath.Join(dotfiles, "zshrc")); got != original {
		t.Fatalf("uninstall must restore the file:\n%q", got)
	}
}

// macOS terminals start login shells: bash reads ~/.bash_profile (or .bash_login, .profile) there.
func TestBashStartFileOnMacOS(t *testing.T) {
	saved := shellGOOS
	t.Cleanup(func() { shellGOOS = saved })
	shellGOOS = "darwin"
	for name, want := range map[string]struct{ files map[string]string }{
		".bash_profile": {map[string]string{".bash_profile": "export A=1\n", ".bashrc": "x\n"}},
		".bashrc":       {map[string]string{".bash_profile": "[ -f ~/.bashrc ] && . ~/.bashrc\n"}},
		".bash_login":   {map[string]string{".bash_login": "# remember to load .bashrc one day\nalias b='vim ~/.bashrc'\n"}},
		".profile":      {map[string]string{".profile": "export A=1\n"}},
	} {
		home := t.TempDir()
		for f, body := range want.files {
			os.WriteFile(filepath.Join(home, f), []byte(body), 0o644)
		}
		if got := filepath.Base(bashStartFile(home)); got != name {
			t.Errorf("want %s, got %s for %v", name, got, want.files)
		}
	}
	if got := filepath.Base(bashStartFile(t.TempDir())); got != ".bash_profile" {
		t.Errorf("with no start-up file, use .bash_profile, got %s", got)
	}
	shellGOOS = "linux"
	if got := filepath.Base(bashStartFile(t.TempDir())); got != ".bashrc" {
		t.Errorf("Linux: .bashrc, got %s", got)
	}
}

// The prompt runs before every command line: it must not start git (or anything else).
func TestShellPromptStartsNoProgram(t *testing.T) {
	home := t.TempDir()
	marker := filepath.Join(t.TempDir(), "git-ran")
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\n/usr/bin/touch "+marker+"\nexit 1\n"), 0o755)
	t.Setenv("PATH", bin)
	dir := t.TempDir() // not a repository
	wd, _ := os.Getwd()
	os.Chdir(dir)
	t.Cleanup(func() { os.Chdir(wd) })
	forge := filepath.Join(home, ".steelgate")
	os.MkdirAll(forge, 0o755)
	os.WriteFile(setup.ManifestPath(forge), []byte(`{}`), 0o644)
	db, err := store.Open(store.Path(forge)) // a database, so the gate lookup really runs
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	io, _ := shellIO(home, "/bin/zsh", nil)
	if got := shellPrompt(io, true, false); got == "" {
		t.Fatal("the prompt segment is empty, so the test checks nothing")
	}
	shellBanner(io)
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the prompt or banner started git")
	}
	// Without Steelgate's database the banner leaves it uncreated.
	other := t.TempDir()
	io2, _ := shellIO(other, "/bin/zsh", nil)
	shellBanner(io2)
	if _, err := os.Stat(store.Path(filepath.Join(other, ".steelgate"))); err == nil {
		t.Error("the banner must not create the history database")
	}
}

// After a rollback to a steelgate without the shell command, new terminals stay quiet.
func TestShellLoaderIsQuietWithAnOlderSteelgate(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "steelgate"), []byte("#!/bin/sh\necho 'steelgate: unknown command' >&2\necho 'Usage: ...'\nexit 2\n"), 0o755)
	for _, shell := range []string{"zsh", "bash"} {
		out, ok := runShellScript(t, shell, loader(shell)+"echo end", dir)
		out = strings.TrimSpace(strings.ReplaceAll(out, "bash: no job control in this shell\n", ""))
		if ok && out != "end" {
			t.Errorf("%s: an older steelgate must not print anything at start-up:\n%s", shell, out)
		}
	}
}

// The user's cd hooks (an auto-ls chpwd, nvm's cd alias) must not run while the integration loads:
// what they print would be evaluated.
func TestShellLoaderSkipsTheUsersCdHooks(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "steelgate"), []byte("#!/bin/sh\n[ \"$1 $2\" = 'shell init' ] && echo 'echo LOADED'\n"), 0o755)
	for shell, hooks := range map[string]string{
		"zsh":  "chpwd() { echo HOOK; }; alias cd='echo ALIAS; builtin cd'; ",
		"bash": "cd() { echo HOOK; builtin cd \"$@\"; }; ",
	} {
		out, ok := runShellScript(t, shell, hooks+loader(shell)+"echo end", dir)
		out = strings.TrimSpace(strings.ReplaceAll(out, "bash: no job control in this shell\n", ""))
		if ok && out != "LOADED\nend" {
			t.Errorf("%s: a cd hook ran or its output was evaluated:\n%s", shell, out)
		}
	}
}

func TestExpandPathOnlyWholeNames(t *testing.T) {
	for in, want := range map[string]string{
		"~/omz":                  "/h/omz",
		"$HOME/omz":              "/h/omz",
		"${HOME}/omz":            "/h/omz",
		"$ZSH/custom":            "/h/.oh-my-zsh/custom",
		"$ZSH_DOTFILES/custom":   "",
		"$HOMEBREW_PREFIX/share": "",
		"$XDG_CONFIG_HOME/omz":   "",
		"relative/custom":        "",
	} {
		got, ok := expandPath(in, "/h", "/h/.oh-my-zsh")
		if (want == "") == ok || got != want {
			t.Errorf("%q: got %q (%v), want %q", in, got, ok, want)
		}
	}
}

func TestShellThemeIsLeftAloneWhenSetTwice(t *testing.T) {
	home := t.TempDir()
	writeOMZ(t, home)
	original := "if [[ $TERM == linux ]]; then\n  ZSH_THEME=\"robbyrussell\"\nelse\n  ZSH_THEME=\"agnoster\"\nfi\nsource $ZSH/oh-my-zsh.sh\n"
	rc := filepath.Join(home, ".zshrc")
	os.WriteFile(rc, []byte(original), 0o644)
	io, out := shellIO(home, "/bin/zsh", nil)
	runShell(io, []string{"install", "--theme"})
	if strings.Contains(readString(rc), `"steelgate"`) || !strings.Contains(out.String(), "more than once") {
		t.Fatalf("two ZSH_THEME lines: leave the theme and say so:\n%s\n%s", readString(rc), out)
	}
	runShell(io, []string{"uninstall"})
	if readString(rc) != original {
		t.Fatalf("uninstall must restore the file:\n%q", readString(rc))
	}
}

func TestShellRefusesOtherShells(t *testing.T) {
	io, _ := shellIO(t.TempDir(), "/usr/bin/fish", nil)
	if code := runShell(io, []string{"install"}); code == ExitOK {
		t.Fatal("fish is not supported and must not be edited")
	}
}

// Tab completion offers only sub-commands that exist: each must be a word in its command's usage
// (the first word of a line, or one of the choices on the usage line), or in its summary.
func TestCompletionNamesRealSubcommands(t *testing.T) {
	for name, subs := range subcommands {
		c := commands[name]
		if c == nil {
			t.Errorf("completion names %q, which is not a command", name)
			continue
		}
		var out bytes.Buffer
		c.Run(IO{Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }}, []string{"--help"})
		words := map[string]bool{}
		for _, line := range strings.Split(out.String(), "\n") {
			if f := strings.Fields(line); len(f) > 0 {
				words[f[0]] = true
			}
			if strings.HasPrefix(strings.TrimSpace(line), "usage:") {
				for _, w := range strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" <>[]|", r) }) {
					words[w] = true
				}
			}
		}
		for _, w := range strings.FieldsFunc(c.Summary, func(r rune) bool { return strings.ContainsRune(" ,:", r) }) {
			words[w] = true
		}
		for _, sub := range subs {
			if !words[sub] {
				t.Errorf("completion offers %s %s, which its usage does not list", name, sub)
			}
		}
	}
}

func readString(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
}
