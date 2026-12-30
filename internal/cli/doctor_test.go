package cli

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDoctorHealthy(t *testing.T) {
	te := newEnv(t)
	Main([]string{"install"}, te.Env)
	te.out.Reset()
	code := Main([]string{"doctor"}, te.Env)
	out := te.out.String()
	if code != 0 || strings.Contains(out, "✗") {
		t.Fatalf("%d\n%s", code, out)
	}
	for _, want := range []string{"config", "statusLine", "colors", "git", "cache", "render"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestDoctorBadConfig(t *testing.T) {
	te := newEnv(t)
	Main([]string{"install"}, te.Env)
	os.WriteFile(te.configPath(), []byte("version = 7\n"), 0o644)
	te.out.Reset()
	if code := Main(
		[]string{"doctor"},
		te.Env,
	); code != 1 || !strings.Contains(te.out.String(), "✗ config") ||
		!strings.Contains(te.out.String(), "version 7") {
		t.Fatalf("%d\n%s", code, te.out.String())
	}
}

func TestDoctorNotInstalled(t *testing.T) {
	te := newEnv(t)
	if code := Main(
		[]string{"doctor"},
		te.Env,
	); code != 1 ||
		!strings.Contains(te.out.String(), "csl install") {
		t.Fatalf("%d\n%s", code, te.out.String())
	}
	if !strings.Contains(te.out.String(), "! config") {
		t.Fatalf("missing config should warn:\n%s", te.out.String())
	}
}

func TestDoctorOtherCommand(t *testing.T) {
	te := newEnv(t)
	os.MkdirAll(filepath.Dir(te.settingsPath()), 0o755)
	os.WriteFile(
		te.settingsPath(),
		[]byte(`{"statusLine":{"type":"command","command":"bash ~/.claude/statusline.sh"}}`),
		0o644,
	)
	Main([]string{"doctor"}, te.Env)
	if !strings.Contains(te.out.String(), "! statusLine") ||
		!strings.Contains(te.out.String(), "statusline.sh") {
		t.Fatal(te.out.String())
	}
}

func TestDoctorBareCommandOnPath(t *testing.T) {
	te := newEnv(t)
	te.vars["PATH"] = filepath.Dir(te.Exe)
	os.MkdirAll(filepath.Dir(te.settingsPath()), 0o755)
	os.WriteFile(
		te.settingsPath(),
		[]byte(`{"statusLine":{"type":"command","command":"csl"}}`),
		0o644,
	)
	Main([]string{"doctor"}, te.Env)
	if !strings.Contains(te.out.String(), "✓ statusLine") {
		t.Fatal(te.out.String())
	}
}

func TestDoctorFromHomeChecksSettingsOnce(t *testing.T) {
	te := newEnv(t)
	Main([]string{"install"}, te.Env)
	te.Cwd = te.vars["HOME"] // ./.claude/settings.json is the user file here
	te.out.Reset()
	Main([]string{"doctor"}, te.Env)
	if n := strings.Count(te.out.String(), "statusLine in"); n != 1 {
		t.Fatalf("%d statusLine lines:\n%s", n, te.out.String())
	}
}

func TestDoctorRecognizesQuotedCommand(t *testing.T) {
	te := newEnv(t)
	dir := filepath.Join(t.TempDir(), "it's $x (1)")
	os.MkdirAll(dir, 0o755)
	te.Exe = filepath.Join(dir, "csl")
	os.WriteFile(te.Exe, []byte("bin"), 0o755)
	if code := Main([]string{"install"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if got := statusLine(t, te.settingsPath())["command"]; got != "'"+strings.ReplaceAll(
		te.Exe,
		"'",
		`'\''`,
	)+"'" {
		t.Fatal(got)
	}
	te.out.Reset()
	Main([]string{"doctor"}, te.Env)
	if !strings.Contains(te.out.String(), "✓ statusLine") {
		t.Fatal(te.out.String())
	}
}

func TestInstallOldQuotingNoPrompt(t *testing.T) {
	te := newEnv(t)
	dir := filepath.Join(t.TempDir(), "a b")
	os.MkdirAll(dir, 0o755)
	te.Exe = filepath.Join(dir, "csl")
	os.WriteFile(te.Exe, []byte("bin"), 0o755)
	os.MkdirAll(filepath.Dir(te.settingsPath()), 0o755)
	os.WriteFile(
		te.settingsPath(),
		[]byte(`{"statusLine":{"type":"command","command":`+strconv.Quote(`"`+te.Exe+`"`)+`}}`),
		0o644,
	)
	if code := Main(
		[]string{"install"},
		te.Env,
	); code != 0 ||
		strings.Contains(te.out.String(), "Replace") {
		t.Fatal(code, te.out.String())
	}
}
