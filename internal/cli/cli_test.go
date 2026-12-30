package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"

	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/settings"
)

type testEnv struct {
	Env
	out, err *bytes.Buffer
	vars     map[string]string
	home     string
}

// newEnv has an empty HOME, no config and no settings, and an "exe" that exists on disk.
func newEnv(t *testing.T) *testEnv {
	t.Helper()
	home := t.TempDir()
	exe := filepath.Join(t.TempDir(), "csl")
	os.WriteFile(exe, []byte("bin"), 0o755)
	te := &testEnv{
		out:  &bytes.Buffer{},
		err:  &bytes.Buffer{},
		home: home,
		vars: map[string]string{
			"HOME":          home,
			"CSL_CACHE_DIR": filepath.Join(home, "cache"),
			"PATH":          "",
		},
	}
	te.Env = Env{
		Stdin:  strings.NewReader(""),
		Stdout: te.out, Stderr: te.err,
		Getenv: func(k string) string { return te.vars[k] },
		Now:    time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC),
		Exe:    exe, GOOS: "linux", Cwd: t.TempDir(),
	}
	return te
}

// command is what install writes for a binary: the temp dir of a runner may need quoting.
func (te *testEnv) command(exe string) string { return settings.Command(exe, te.GOOS) }

func (te *testEnv) configPath() string {
	return filepath.Join(te.home, ".config", "csl", "config.toml")
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*m|\x1b\]8;;[^\a]*\a`)

func plain(s string) string { return ansiRE.ReplaceAllString(s, "") }

func TestUnknownCommandExit2(t *testing.T) {
	te := newEnv(t)
	if code := Main(
		[]string{"bogus"},
		te.Env,
	); code != 2 ||
		!strings.Contains(te.err.String(), "bogus") {
		t.Fatal(code, te.err.String())
	}
	if code := Main([]string{"init", "--nope"}, te.Env); code != 2 {
		t.Fatal(code)
	}
}

func TestHelp(t *testing.T) {
	te := newEnv(t)
	if code := Main(
		[]string{"help"},
		te.Env,
	); code != 0 ||
		!strings.Contains(te.out.String(), "install") {
		t.Fatal(code, te.out.String())
	}
}

func TestVersion(t *testing.T) {
	te := newEnv(t)
	if code := Main(
		[]string{"version"},
		te.Env,
	); code != 0 ||
		!strings.HasPrefix(te.out.String(), "csl ") {
		t.Fatal(code, te.out.String())
	}
}

func TestInitWritesPreset(t *testing.T) {
	te := newEnv(t)
	if code := Main([]string{"init", "--preset", "minimal"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	got, _ := os.ReadFile(te.configPath())
	want, _ := preset.Config("minimal")
	if !bytes.Equal(got, want) {
		t.Fatalf("%s", got)
	}
}

func TestInitRefusesOverwrite(t *testing.T) {
	te := newEnv(t)
	Main([]string{"init"}, te.Env)
	os.WriteFile(te.configPath(), []byte("mine"), 0o644)
	if code := Main(
		[]string{"init"},
		te.Env,
	); code != 1 ||
		!strings.Contains(te.err.String(), "--force") {
		t.Fatal(code, te.err.String())
	}
	if b, _ := os.ReadFile(te.configPath()); string(b) != "mine" {
		t.Fatal("overwritten")
	}
	if code := Main([]string{"init", "--force"}, te.Env); code != 0 {
		t.Fatal(code)
	}
	if b, _ := os.ReadFile(te.configPath()); string(b) == "mine" {
		t.Fatal("not overwritten with --force")
	}
}

func TestInitUnknownPreset(t *testing.T) {
	te := newEnv(t)
	if code := Main([]string{"init", "--preset", "nope"}, te.Env); code != 1 {
		t.Fatal(code)
	}
}

func TestPreviewSampleWidth(t *testing.T) {
	te := newEnv(t)
	if code := Main([]string{"preview", "--width", "30"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	out := strings.TrimSuffix(te.out.String(), "\n")
	if out == "" {
		t.Fatal("empty preview")
	}
	for _, l := range strings.Split(out, "\n") {
		if w := runewidth.StringWidth(plain(l)); w > 26 {
			t.Errorf("width %d: %q", w, l)
		}
	}
}

func TestPreviewInputFile(t *testing.T) {
	te := newEnv(t)
	p := filepath.Join(t.TempDir(), "in.json")
	os.WriteFile(p, []byte(`{"model":{"display_name":"Zeta"}}`), 0o644)
	if code := Main([]string{"preview", "--input", p, "--preset", "minimal"}, te.Env); code != 0 {
		t.Fatal(code, te.err.String())
	}
	if !strings.Contains(plain(te.out.String()), "Zeta") {
		t.Fatal(te.out.String())
	}
	if code := Main([]string{"preview", "--input", "/nonexistent.json"}, te.Env); code != 1 {
		t.Fatal(code)
	}
}

func TestThemesListsAll(t *testing.T) {
	te := newEnv(t)
	Main([]string{"themes"}, te.Env)
	for _, n := range preset.ThemeNames() {
		if !strings.Contains(te.out.String(), n) {
			t.Fatalf("missing %s", n)
		}
	}
}

func TestPresetsListsAll(t *testing.T) {
	te := newEnv(t)
	Main([]string{"presets"}, te.Env)
	for _, n := range preset.Names() {
		if !strings.Contains(te.out.String(), n) {
			t.Fatalf("missing %s", n)
		}
	}
}

func TestSamplesRender(t *testing.T) {
	if len(preset.SampleNames()) < 7 {
		t.Fatal(preset.SampleNames())
	}
	for _, n := range preset.SampleNames() {
		te := newEnv(t)
		if code := Main(
			[]string{"preview", "--sample", n},
			te.Env,
		); code != 0 ||
			!strings.Contains(plain(te.out.String()), "▸") {
			t.Errorf("%s: %d %q %q", n, code, te.out.String(), te.err.String())
		}
	}
}

func TestEditNeedsTerminal(t *testing.T) {
	te := newEnv(t)
	if code := Main(
		[]string{"edit"},
		te.Env,
	); code != 1 ||
		!strings.Contains(te.err.String(), "terminal") {
		t.Fatal(code, te.err.String())
	}
}
