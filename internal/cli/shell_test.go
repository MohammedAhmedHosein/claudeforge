package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func shellIO(home, shell string, extra map[string]string) (IO, *bytes.Buffer) {
	var out bytes.Buffer
	vars := map[string]string{"HOME": home, "SHELL": shell, "STEELGATE_HOME": filepath.Join(home, ".steelgate"), "STEELGATE_STYLE": "plain"}
	for k, v := range extra {
		vars[k] = v
	}
	return IO{Stdout: &out, Stderr: &out, Getenv: func(k string) string { return vars[k] }}, &out
}

func TestShellInitIsValidZshAndBash(t *testing.T) {
	for _, sh := range []string{"zsh", "bash"} {
		bin, err := exec.LookPath(sh)
		if err != nil {
			continue
		}
		io, out := shellIO(t.TempDir(), "/bin/"+sh, nil)
		if code := runShell(io, []string{"init", sh, "--theme"}); code != ExitOK {
			t.Fatalf("init %s: %d %s", sh, code, out)
		}
		script := filepath.Join(t.TempDir(), "init."+sh)
		os.WriteFile(script, out.Bytes(), 0o644)
		if msg, err := exec.Command(bin, "-n", script).CombinedOutput(); err != nil {
			t.Fatalf("%s rejects the integration: %v %s", sh, err, msg)
		}
		// Loaded by a non-interactive shell it must do nothing and print nothing.
		if msg, err := exec.Command(bin, "-c", "source "+script+"; echo end").CombinedOutput(); err != nil || strings.TrimSpace(string(msg)) != "end" {
			t.Fatalf("%s: a non-interactive shell must stay untouched: %v %q", sh, err, msg)
		}
	}
}

func TestShellInstallWithOhMyZshAndUninstall(t *testing.T) {
	home := t.TempDir()
	omz := filepath.Join(home, ".oh-my-zsh")
	os.MkdirAll(omz, 0o755)
	os.WriteFile(filepath.Join(omz, "oh-my-zsh.sh"), []byte("# omz\n"), 0o644)
	original := "export ZSH=\"$HOME/.oh-my-zsh\"\nZSH_THEME=\"robbyrussell\"\nplugins=(\n  git\n)\nsource $ZSH/oh-my-zsh.sh\nalias ll='ls -l'\n"
	rc := filepath.Join(home, ".zshrc")
	os.WriteFile(rc, []byte(original), 0o644)
	io, out := shellIO(home, "/bin/zsh", nil)
	if code := runShell(io, []string{"install", "--theme"}); code != ExitOK {
		t.Fatalf("install: %d %s", code, out)
	}
	got, _ := os.ReadFile(rc)
	text := string(got)
	if !strings.Contains(text, "plugins+=(steelgate)") || strings.Index(text, "plugins+=(steelgate)") > strings.Index(text, "source $ZSH/oh-my-zsh.sh") {
		t.Fatalf("the plugin must be listed before Oh My Zsh loads:\n%s", text)
	}
	if !strings.Contains(text, `ZSH_THEME="steelgate"`) || !strings.Contains(text, "robbyrussell") {
		t.Fatalf("--theme switches the theme and remembers the old one:\n%s", text)
	}
	for _, f := range []string{"custom/plugins/steelgate/steelgate.plugin.zsh", "custom/themes/steelgate.zsh-theme"} {
		if _, err := os.Stat(filepath.Join(omz, f)); err != nil {
			t.Errorf("%s was not written", f)
		}
	}
	if code := runShell(io, []string{"install", "--theme"}); code != ExitOK { // again: nothing doubles
		t.Fatal("second install failed")
	}
	again, _ := os.ReadFile(rc)
	if strings.Count(string(again), "plugins+=(steelgate)") != 1 {
		t.Fatalf("a second install must not add the plugin twice:\n%s", again)
	}
	if code := runShell(io, []string{"uninstall"}); code != ExitOK {
		t.Fatalf("uninstall: %s", out)
	}
	after, _ := os.ReadFile(rc)
	if string(after) != original {
		t.Fatalf("uninstall must restore the file exactly:\n%q\nwant\n%q", after, original)
	}
	if _, err := os.Stat(filepath.Join(omz, "custom/plugins/steelgate")); err == nil {
		t.Error("the plugin folder must be removed")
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
	got, _ := os.ReadFile(filepath.Join(dotfiles, "zshrc"))
	if !strings.Contains(string(got), `eval "$(steelgate shell init zsh)"`) {
		t.Fatalf("the block goes into the linked file:\n%s", got)
	}
	runShell(io, []string{"uninstall"})
	if after, _ := os.ReadFile(filepath.Join(dotfiles, "zshrc")); string(after) != original {
		t.Fatalf("uninstall must restore the file:\n%q", after)
	}
}

func TestShellRefusesOtherShells(t *testing.T) {
	io, _ := shellIO(t.TempDir(), "/usr/bin/fish", nil)
	if code := runShell(io, []string{"install"}); code == ExitOK {
		t.Fatal("fish is not supported and must not be edited")
	}
}

// Tab completion offers only sub-commands that exist: each one must appear in its command's usage.
func TestCompletionNamesRealSubcommands(t *testing.T) {
	for name, subs := range subcommands {
		c := commands[name]
		if c == nil {
			t.Errorf("completion names %q, which is not a command", name)
			continue
		}
		var out bytes.Buffer
		c.Run(IO{Stdout: &out, Stderr: &out, Getenv: func(string) string { return "" }}, []string{"--help"})
		for _, sub := range subs {
			if !strings.Contains(out.String()+" "+c.Summary, sub) {
				t.Errorf("completion offers %s %s, which its usage does not mention", name, sub)
			}
		}
	}
}
