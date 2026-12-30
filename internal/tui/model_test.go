package tui

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
)

func key(s string) tea.KeyPressMsg {
	switch s {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "shift+up":
		return tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift}
	case "shift+down":
		return tea.KeyPressMsg{Code: tea.KeyDown, Mod: tea.ModShift}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "ctrl+s":
		return tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}
	case "ctrl+u":
		return tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

// send presses keys in order and returns the model and the last command.
func send(t *testing.T, m Model, keys ...string) (Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var mm tea.Model
		mm, cmd = m.Update(key(k))
		m = mm.(Model)
	}
	return m, cmd
}

func typed(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m, _ = send(t, m, string(r))
	}
	return m
}

func newModel(t *testing.T, presetName string) Model {
	t.Helper()
	cfg, err := app.LoadPreset(presetName)
	if err != nil {
		t.Fatal(err)
	}
	cache := t.TempDir()
	return New(cfg, filepath.Join(t.TempDir(), "config.toml"), func(k string) string {
		if k == "CSL_CACHE_DIR" {
			return cache
		}
		return ""
	})
}

func sel(m Model) *config.Segment {
	if m.seg < 0 {
		return nil
	}
	return &m.cfg.Lines[m.line].Segments[m.seg]
}

func TestNavigateAcrossLines(t *testing.T) {
	m := newModel(t, "catppuccin-3l")
	if sel(m).Type != "prefix" {
		t.Fatal(sel(m).Type)
	}
	n := len(m.cfg.Lines[0].Segments)
	for range n {
		m, _ = send(t, m, "down")
	}
	if m.line != 1 || m.seg != 0 {
		t.Fatalf("line %d seg %d", m.line, m.seg)
	}
	m, _ = send(t, m, "up")
	if m.line != 0 || m.seg != n-1 {
		t.Fatalf("line %d seg %d", m.line, m.seg)
	}
	m, _ = send(t, m, "up", "up", "up", "up", "up", "up", "up", "up")
	if m.line != 0 || m.seg != 0 {
		t.Fatal("moved past the top")
	}
}

func TestNavigateEmptyConfig(t *testing.T) {
	m := newModel(t, "minimal")
	m.cfg.Lines = nil
	m.line, m.seg = 0, -1
	m, _ = send(t, m, "up", "down", "d", "x", "shift+up", "shift+down", "tab", "enter")
	m, _ = send(t, m, "a")
	m = typed(t, m, "model")
	m, _ = send(t, m, "enter")
	if len(m.cfg.Lines) != 1 || sel(m) == nil || sel(m).Type != "model" {
		t.Fatalf("%+v", m.cfg.Lines)
	}
}

func TestAddSegment(t *testing.T) {
	m := newModel(t, "minimal")
	before := len(m.cfg.Lines[0].Segments)
	m, _ = send(t, m, "a")
	m = typed(t, m, "cost")
	m, _ = send(t, m, "enter")
	if len(m.cfg.Lines[0].Segments) != before+1 || m.cfg.Lines[0].Segments[1].Type != "cost" ||
		m.seg != 1 ||
		!m.Dirty() {
		t.Fatalf("%+v seg=%d", m.cfg.Lines[0].Segments, m.seg)
	}
	m, _ = send(t, m, "a", "esc")
	if len(m.cfg.Lines[0].Segments) != before+1 {
		t.Fatal("esc added a segment")
	}
}

func TestDeleteSegmentAndLine(t *testing.T) {
	m := newModel(t, "catppuccin-3l")
	n := len(m.cfg.Lines[0].Segments)
	m, _ = send(t, m, "d")
	if len(m.cfg.Lines[0].Segments) != n-1 || m.seg != 0 {
		t.Fatal("segment not deleted")
	}
	m, _ = send(t, m, "x")
	if len(m.cfg.Lines) != 2 || m.line != 0 {
		t.Fatal("line not deleted")
	}
	for range 20 {
		m, _ = send(t, m, "x")
	}
	if len(m.cfg.Lines) != 0 {
		t.Fatal("lines left")
	}
	m.View()
}

func TestMoveSegment(t *testing.T) {
	m := newModel(t, "catppuccin-3l")
	m, _ = send(t, m, "shift+down")
	if m.cfg.Lines[0].Segments[1].Type != "prefix" || m.seg != 1 {
		t.Fatal("not moved right")
	}
	n := len(m.cfg.Lines[0].Segments)
	for range n - 1 { // n-2 steps to the end of line 1, one more crosses into line 2
		m, _ = send(t, m, "shift+down")
	}
	if m.line != 1 || m.seg != 0 || len(m.cfg.Lines[0].Segments) != n-1 ||
		len(m.cfg.Lines[1].Segments) != 5 {
		t.Fatalf("line %d seg %d", m.line, m.seg)
	}
	m, _ = send(t, m, "shift+up")
	if m.line != 0 || m.seg != n-1 {
		t.Fatalf("back: line %d seg %d", m.line, m.seg)
	}
}

func TestNewLine(t *testing.T) {
	m := newModel(t, "minimal")
	m, _ = send(t, m, "n")
	if len(m.cfg.Lines) != 2 || m.line != 1 || m.seg != -1 {
		t.Fatal("no new line")
	}
	m, _ = send(t, m, "a")
	m = typed(t, m, "time")
	m, _ = send(t, m, "enter")
	if sel(m).Type != "time" || m.line != 1 {
		t.Fatal("segment not added to the new line")
	}
}

func TestCycleThemePresetScenarioWidth(t *testing.T) {
	m := newModel(t, "catppuccin-3l")
	old := m.cfg.Theme
	m, _ = send(t, m, "t")
	if m.cfg.Theme == old || !m.Dirty() {
		t.Fatal("theme not cycled")
	}
	m, _ = send(t, m, "p", "y") // dirty after the theme change: p asks first
	if m.presetName() == "" {
		t.Fatal("no preset")
	}
	s := m.scenario
	m, _ = send(t, m, "s")
	if m.scenario == s {
		t.Fatal("scenario not cycled")
	}
	for range 50 {
		m, _ = send(t, m, "-")
	}
	if m.previewWidth != minWidth {
		t.Fatal(m.previewWidth)
	}
	for range 50 {
		m, _ = send(t, m, "+")
	}
	if m.previewWidth != maxWidth {
		t.Fatal(m.previewWidth)
	}
	if len(preset.SampleNames()) < 2 {
		t.Fatal("samples")
	}
}

func TestPreviewReflectsEdits(t *testing.T) {
	m := newModel(t, "minimal")
	if !strings.Contains(plain(m.preview()), "Opus 5.5") {
		t.Fatal(m.preview())
	}
	for i, s := range m.cfg.Lines[0].Segments {
		if s.Type == "model" {
			m.seg = i
		}
	}
	m, _ = send(t, m, "d")
	if strings.Contains(plain(m.preview()), "Opus 5.5") {
		t.Fatal("model still in preview")
	}
}

func TestViewSmallTerminal(t *testing.T) {
	m := newModel(t, "catppuccin-3l")
	for _, size := range [][2]int{{20, 5}, {1, 1}, {0, 0}, {200, 60}} {
		mm, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = mm.(Model)
		m.View()
	}
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;:]*m|\x1b\]8;;[^\a\x1b]*(\a|\x1b\\)`)

func plain(s string) string { return ansiRE.ReplaceAllString(s, "") }

func TestDefaultScenarioIsFull(t *testing.T) {
	m := newModel(t, "minimal")
	if preset.SampleNames()[m.scenario] != "full" {
		t.Fatal(preset.SampleNames()[m.scenario])
	}
}

func TestViewHasNoBrokenEscapes(t *testing.T) {
	m := newModel(t, "catppuccin-3l")
	for _, keys := range [][]string{nil, {"tab"}, {"down"}} {
		mm, _ := send(t, m, keys...)
		if regexp.MustCompile(`(^|[^\x1b])\[[0-9;]*m`).MatchString(mm.render()) {
			t.Fatalf("raw SGR without ESC after %v", keys)
		}
	}
}

func TestPresetAsksWhenDirty(t *testing.T) {
	m := newModel(t, "minimal")
	m, _ = send(t, m, "d")
	n := len(m.cfg.Lines[0].Segments)
	m, _ = send(t, m, "p")
	if m.mode != modeConfirm {
		t.Fatal("preset replaced the edits without asking")
	}
	m, _ = send(t, m, "n")
	if len(m.cfg.Lines[0].Segments) != n || m.presetName() != "" {
		t.Fatal("n loaded the preset")
	}
	m, _ = send(t, m, "p", "y")
	if m.presetName() == "" {
		t.Fatal("y did not load the preset")
	}
}
