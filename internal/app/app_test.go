package app

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/preset"
)

var update = flag.Bool("update", false, "rewrite golden files")

var truecolor = func(k string) string {
	if k == "COLORTERM" {
		return "truecolor"
	}
	return ""
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m|\x1b\]8;;[^\a]*\a`)

func stripANSI(s string) string { return ansi.ReplaceAllString(s, "") }

func loadPreset(t testing.TB, name string) *config.Config {
	b, err := preset.Config(name)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestGolden(t *testing.T) {
	inputs, _ := filepath.Glob("../../testdata/inputs/*")
	if len(inputs) == 0 {
		t.Fatal("no inputs")
	}
	for _, p := range preset.Names() {
		cfg := loadPreset(t, p)
		for _, in := range inputs {
			f, err := os.Open(in)
			if err != nil {
				t.Fatal(err)
			}
			got := Render(cfg, input.Decode(f), truecolor, time.Unix(1796990000, 0).UTC())
			f.Close()
			name := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
			gold := filepath.Join("../../testdata/golden", p, name+".txt")
			// The golden produced by running the real script is never rewritten by -update.
			if *update && (p != "catppuccin-3l" || name != "full") {
				os.MkdirAll(filepath.Dir(gold), 0o755)
				os.WriteFile(gold, got, 0o644)
			}
			want, err := os.ReadFile(gold)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("%s/%s:\n got %q\nwant %q (%v)", p, name, got, want, err)
			}
		}
	}
}

func TestDropsDecorOnlyLines(t *testing.T) {
	cfg := loadPreset(t, "catppuccin-3l")
	got := Render(cfg, input.Decode(strings.NewReader(`{}`)), truecolor, time.Unix(0, 0))
	if len(got) != 0 {
		t.Fatalf("%q", got)
	}
}

func TestTruncatesToColumns(t *testing.T) {
	cfg := loadPreset(t, "catppuccin-3l")
	f, err := os.Open("../../testdata/inputs/full.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	env := func(k string) string {
		if k == "COLUMNS" {
			return "30"
		}
		return ""
	}
	out := string(Render(cfg, input.Decode(f), env, time.Unix(0, 0)))
	if out == "" {
		t.Fatal("empty output")
	}
	for _, line := range strings.Split(out, "\n") {
		if w := runewidth.StringWidth(stripANSI(line)); w > 26 {
			t.Errorf("width %d: %q", w, line)
		}
	}
}

func TestUnknownThemeFallsBack(t *testing.T) {
	cfg := loadPreset(t, "minimal")
	cfg.Theme = "does-not-exist"
	got := Render(
		cfg,
		input.Decode(strings.NewReader(`{"model":{"display_name":"Opus"}}`)),
		truecolor,
		time.Unix(0, 0),
	)
	if !strings.Contains(stripANSI(string(got)), "Opus") {
		t.Fatalf("%q", got)
	}
}

func TestNoColorEnv(t *testing.T) {
	cfg := loadPreset(t, "catppuccin-3l")
	env := func(k string) string {
		if k == "NO_COLOR" {
			return "1"
		}
		return ""
	}
	got := string(
		Render(
			cfg,
			input.Decode(strings.NewReader(`{"model":{"display_name":"Opus"}}`)),
			env,
			time.Unix(0, 0),
		),
	)
	if strings.Contains(got, "\x1b") || !strings.Contains(got, "Opus") {
		t.Fatalf("%q", got)
	}
}

func BenchmarkRender(b *testing.B) {
	raw, _ := os.ReadFile("../../testdata/inputs/full.json")
	cfg := loadPreset(b, "catppuccin-3l")
	for b.Loop() {
		Render(cfg, input.Decode(bytes.NewReader(raw)), truecolor, time.Unix(0, 0))
	}
}

func TestNarrowTerminalNeverLeavesLoneDecor(t *testing.T) {
	cfg := loadPreset(t, "catppuccin-3l")
	raw, err := os.ReadFile("../../testdata/inputs/full.json")
	if err != nil {
		t.Fatal(err)
	}
	for cols := 6; cols <= 40; cols++ {
		env := func(k string) string {
			if k == "COLUMNS" {
				return strconv.Itoa(cols)
			}
			return ""
		}
		out := string(Render(cfg, input.Decode(bytes.NewReader(raw)), env, time.Unix(0, 0)))
		if out == "" {
			continue
		}
		for _, line := range strings.Split(out, "\n") {
			if plain := strings.TrimSpace(stripANSI(line)); plain == "" || plain == "▸" {
				t.Errorf("COLUMNS=%d produced a decoration-only line: %q", cols, line)
			}
		}
	}
}

// The embedded "full" sample carries the v1.x fields so `csl preview` can show them.
func TestV1xSegmentsOnSample(t *testing.T) {
	cfg, err := ParseConfig([]byte(`version = 1
color_mode = "none"
[[line]]
segments = [
  { type = "added_dirs" },
  { type = "prompt_cache", icon = "cache" },
  { type = "user", format = "{value}@" },
  { type = "rotator", interval = 10, glue = true, children = [
    { type = "agent" },
    { type = "model" },
    { type = "version" },
  ] },
]
`))
	if err != nil {
		t.Fatal(err)
	}
	sample, err := preset.Sample("full")
	if err != nil {
		t.Fatal(err)
	}
	env := func(k string) string {
		if k == "USER" {
			return "ana"
		}
		return ""
	}
	// agent is hidden in the sample, so the rotator cycles model, version every 10s.
	for sec, want := range map[int64]string{
		1796990000: "+2 dirs cache warm 87% 4m 10s ana@Opus 5.5",
		1796990010: "+2 dirs cache warm 87% 4m 10s ana@v2.1.90",
	} {
		got := string(Render(cfg, input.Decode(bytes.NewReader(sample)), env, time.Unix(sec, 0)))
		if got != want {
			t.Errorf("t=%d:\n got %q\nwant %q", sec, got, want)
		}
	}
}
