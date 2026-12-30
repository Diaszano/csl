package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (te *testEnv) settingsPath() string { return filepath.Join(te.home, ".claude", "settings.json") }

func statusLine(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	sl, _ := m["statusLine"].(map[string]any)
	return sl
}

func TestInstallFresh(t *testing.T) {
	te := newEnv(t)
	if code := Main([]string{"install"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	sl := statusLine(t, te.settingsPath())
	if sl["type"] != "command" || sl["command"] != te.command(te.Exe) {
		t.Fatal(sl)
	}
	if _, err := os.Stat(te.configPath()); err != nil {
		t.Fatal("config not created")
	}
	if !strings.Contains(plain(te.out.String()), "▸ project Opus 5.5") {
		t.Fatalf("no preview: %q", te.out.String())
	}
}

func TestInstallAsksBeforeReplacing(t *testing.T) {
	te := newEnv(t)
	os.MkdirAll(filepath.Dir(te.settingsPath()), 0o755)
	orig := `{"statusLine":{"type":"command","command":"bash ~/.claude/statusline.sh"}}`
	os.WriteFile(te.settingsPath(), []byte(orig), 0o644)
	te.Stdin = strings.NewReader("n\n")
	if code := Main([]string{"install"}, te.Env); code != 1 {
		t.Fatal(code)
	}
	if b, _ := os.ReadFile(te.settingsPath()); string(b) != orig {
		t.Fatalf("changed: %s", b)
	}
	if !strings.Contains(te.out.String(), "statusline.sh") {
		t.Fatalf("current command not shown: %q", te.out.String())
	}
	te.Stdin = strings.NewReader("y\n")
	if code := Main(
		[]string{"install"},
		te.Env,
	); code != 0 ||
		statusLine(t, te.settingsPath())["command"] != te.command(te.Exe) {
		t.Fatal(code, te.err.String())
	}
}

func TestInstallYesReplaces(t *testing.T) {
	te := newEnv(t)
	os.MkdirAll(filepath.Dir(te.settingsPath()), 0o755)
	os.WriteFile(
		te.settingsPath(),
		[]byte(`{"statusLine":{"type":"command","command":"other"}}`),
		0o644,
	)
	if code := Main(
		[]string{"install", "--yes"},
		te.Env,
	); code != 0 ||
		statusLine(t, te.settingsPath())["command"] != te.command(te.Exe) {
		t.Fatal(code, te.err.String())
	}
}

func TestInstallSameCommandNoPrompt(t *testing.T) {
	te := newEnv(t)
	Main([]string{"install"}, te.Env)
	te.out.Reset()
	if code := Main(
		[]string{"install"},
		te.Env,
	); code != 0 ||
		strings.Contains(te.out.String(), "Replace") {
		t.Fatal(code, te.out.String())
	}
}

func TestInstallProject(t *testing.T) {
	te := newEnv(t)
	if code := Main([]string{"install", "--project"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if statusLine(t, filepath.Join(te.Cwd, ".claude", "settings.json"))["command"] != te.command(
		te.Exe,
	) {
		t.Fatal("project settings not written")
	}
	if _, err := os.Stat(te.settingsPath()); err == nil {
		t.Fatal("user settings touched")
	}
}

func TestInstallPaddingAndRefresh(t *testing.T) {
	te := newEnv(t)
	if code := Main(
		[]string{"install", "--padding", "2", "--refresh-interval", "10"},
		te.Env,
	); code != 0 {
		t.Fatal(code, te.err.String())
	}
	sl := statusLine(t, te.settingsPath())
	if sl["padding"] != 2.0 || sl["refreshInterval"] != 10.0 {
		t.Fatal(sl)
	}
	if b, _ := os.ReadFile(te.configPath()); !strings.Contains(string(b), "padding = 2") {
		t.Fatalf("config padding missing: %s", b)
	}
}

func TestInstallPrefersPathEntry(t *testing.T) {
	te := newEnv(t)
	bin := t.TempDir()
	link := filepath.Join(bin, "csl")
	if err := os.Symlink(te.Exe, link); err != nil {
		t.Skip(err)
	}
	te.vars["PATH"] = bin
	Main([]string{"install"}, te.Env)
	if got := statusLine(t, te.settingsPath())["command"]; got != te.command(link) {
		t.Fatalf("got %v want %s", got, link)
	}
}

func TestInstallInvalidSettings(t *testing.T) {
	te := newEnv(t)
	os.MkdirAll(filepath.Dir(te.settingsPath()), 0o755)
	os.WriteFile(te.settingsPath(), []byte(`{"a":`), 0o644)
	if code := Main(
		[]string{"install", "--yes"},
		te.Env,
	); code != 1 ||
		!strings.Contains(te.err.String(), "settings.json") {
		t.Fatal(code, te.err.String())
	}
	if b, _ := os.ReadFile(te.settingsPath()); string(b) != `{"a":` {
		t.Fatal("changed")
	}
}

func TestUninstall(t *testing.T) {
	te := newEnv(t)
	Main([]string{"install"}, te.Env)
	if code := Main(
		[]string{"uninstall"},
		te.Env,
	); code != 0 ||
		statusLine(t, te.settingsPath()) != nil {
		t.Fatal(code, te.err.String())
	}
	if _, err := os.Stat(te.configPath()); err != nil {
		t.Fatal("config removed by uninstall")
	}
	te.out.Reset()
	if code := Main(
		[]string{"uninstall"},
		te.Env,
	); code != 0 ||
		!strings.Contains(te.out.String(), "nothing to remove") {
		t.Fatal(code, te.out.String())
	}
}

func TestReinstallKeepsPaddingAndRefresh(t *testing.T) {
	te := newEnv(t)
	Main([]string{"install", "--padding", "2", "--refresh-interval", "10"}, te.Env)
	if code := Main([]string{"install"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if sl := statusLine(
		t,
		te.settingsPath(),
	); sl["padding"] != 2.0 ||
		sl["refreshInterval"] != 10.0 {
		t.Fatalf("dropped: %v", sl)
	}
	Main([]string{"install", "--padding", "0"}, te.Env)
	if sl := statusLine(
		t,
		te.settingsPath(),
	); sl["padding"] != 0.0 ||
		sl["refreshInterval"] != 10.0 {
		t.Fatalf("flag must win: %v", sl)
	}
}

func TestInstallDoesNotInheritFromOtherCommand(t *testing.T) {
	te := newEnv(t)
	os.MkdirAll(filepath.Dir(te.settingsPath()), 0o755)
	os.WriteFile(
		te.settingsPath(),
		[]byte(`{"statusLine":{"type":"command","command":"other","padding":7}}`),
		0o644,
	)
	Main([]string{"install", "--yes"}, te.Env)
	if sl := statusLine(t, te.settingsPath()); sl["padding"] != nil {
		t.Fatal(sl)
	}
}

func TestReinstallUnchangedWritesNothing(t *testing.T) {
	te := newEnv(t)
	os.MkdirAll(filepath.Dir(te.settingsPath()), 0o755)
	os.WriteFile(te.settingsPath(), []byte(`{"a":1}`), 0o644)
	Main([]string{"install"}, te.Env)
	before, _ := os.Stat(te.settingsPath())
	te.out.Reset()
	if code := Main([]string{"install"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if m, _ := filepath.Glob(te.settingsPath() + ".csl-backup-*"); len(m) != 1 {
		t.Fatalf("backups: %v", m)
	}
	if after, _ := os.Stat(te.settingsPath()); !os.SameFile(before, after) {
		t.Fatal("settings rewritten")
	}
	if out := te.out.String(); !strings.Contains(out, "nothing to change") ||
		strings.Contains(out, "backup:") {
		t.Fatal(out)
	}
}

func TestInstallPrefersHomebrewBinOverCellar(t *testing.T) {
	for _, kind := range []string{"Cellar", "Caskroom"} {
		te := newEnv(t)
		prefix := t.TempDir()
		te.Exe = filepath.Join(prefix, kind, "csl", "1.2.3", "bin", "csl")
		os.MkdirAll(filepath.Dir(te.Exe), 0o755)
		os.WriteFile(te.Exe, []byte("bin"), 0o755)
		// No bin/csl link yet (or one that is another program): keep the executable path.
		if got := binaryPath(te.Env); got != te.Exe {
			t.Fatalf("%s: got %s", kind, got)
		}
		link := filepath.Join(prefix, "bin", "csl")
		os.MkdirAll(filepath.Dir(link), 0o755)
		os.WriteFile(link, []byte("other"), 0o755)
		if got := binaryPath(te.Env); got != te.Exe {
			t.Fatalf("%s: got %s", kind, got)
		}
		os.Remove(link)
		if err := os.Symlink(te.Exe, link); err != nil {
			t.Skip(err)
		}
		if got := binaryPath(te.Env); got != link {
			t.Fatalf("%s: got %s want %s", kind, got, link)
		}
	}
}

func TestInstallHintsRefreshInterval(t *testing.T) {
	const hint = "--refresh-interval"
	for name, tc := range map[string]struct {
		segments string
		args     []string
		want     bool
	}{
		"time":            {`{ type = "time" }`, nil, true},
		"nested rotator":  {`{ type = "group", children = [ { type = "rotator", children = [ { type = "model" } ] } ] }`, nil, true},
		"already set":     {`{ type = "time" }`, []string{"--refresh-interval", "10"}, false},
		"nothing to tick": {`{ type = "model" }`, nil, false},
	} {
		te := newEnv(t)
		os.MkdirAll(filepath.Dir(te.configPath()), 0o755)
		os.WriteFile(
			te.configPath(),
			[]byte("version = 1\n[[line]]\nsegments = [ "+tc.segments+" ]\n"),
			0o644,
		)
		if code := Main(append([]string{"install"}, tc.args...), te.Env); code != 0 {
			t.Fatal(name, code, te.err.String())
		}
		if got := strings.Contains(te.out.String(), hint); got != tc.want {
			t.Errorf("%s: hint shown = %v, want %v\n%s", name, got, tc.want, te.out.String())
		}
		if _, set := statusLine(t, te.settingsPath())["refreshInterval"]; set != (len(tc.args) > 0) {
			t.Errorf("%s: the hint must not change what is written", name)
		}
	}
}
