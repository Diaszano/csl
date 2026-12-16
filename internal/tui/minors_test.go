package tui

import (
	"testing"
	"unicode/utf8"

	"github.com/Diaszano/csl/internal/theme"
)

func TestColorPickerAcceptsTypedHex(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "model", "style")
	sel(m).Style = "bold blue bg:green"
	m, _ = send(t, m, "c")
	m = typed(t, m, "#112233")
	m, _ = send(t, m, "enter")
	if sel(m).Style != "bold #112233 bg:green" || m.mode != modeFields || !m.Dirty() {
		t.Fatalf("%q mode %v", sel(m).Style, m.mode)
	}
	m, _ = send(t, m, "c", "tab")
	m = typed(t, m, "#445566")
	m, _ = send(t, m, "enter")
	if sel(m).Style != "bold #112233 bg:#445566" {
		t.Fatalf("%q", sel(m).Style)
	}
}

func TestColorPickerRejectsInvalidFilter(t *testing.T) {
	for _, f := range []string{"#12", "nocolor", "bold", "bg:#112233", "#112233 bold"} {
		m := onField(t, newModel(t, "minimal"), "model", "style")
		old := sel(m).Style
		m, _ = send(t, m, "c")
		m = typed(t, m, f)
		m, _ = send(t, m, "enter")
		if sel(m).Style != old || m.mode != modePicker || m.Dirty() {
			t.Fatalf("%q applied: %q mode %v", f, sel(m).Style, m.mode)
		}
	}
}

func TestCtrlCQuitsFromEveryMode(t *testing.T) {
	open := map[string]func(Model) Model{
		"types":  func(m Model) Model { m, _ = send(t, onField(t, m, "model", "type"), "enter"); return typed(t, m, "q") },
		"picker": func(m Model) Model { m, _ = send(t, onField(t, m, "model", "style"), "c"); return typed(t, m, "q") },
		"input": func(m Model) Model {
			m, _ = send(t, onField(t, m, "model", "format"), "enter")
			return typed(t, m, "q")
		},
	}
	for name, enter := range open {
		m := enter(newModel(t, "minimal"))
		if m.mode == modeFields || m.mode == modeList {
			t.Fatalf("%s: q left the mode", name)
		}
		if _, cmd := send(t, m, "ctrl+c"); !isQuit(cmd) {
			t.Fatalf("%s: ctrl+c did not quit", name)
		}

		m = enter(dirtyModel(t))
		m, cmd := send(t, m, "ctrl+c")
		if m.mode != modeConfirm || m.confirm != confirmQuit || isQuit(cmd) {
			t.Fatalf("%s: dirty ctrl+c mode %v", name, m.mode)
		}
		// Cancelling must land somewhere esc can still leave.
		m, _ = send(t, m, "esc", "esc", "esc")
		if m.mode != modeList {
			t.Fatalf("%s: stuck in mode %v after cancel", name, m.mode)
		}
	}
}

func TestBackspaceCutsOneRune(t *testing.T) {
	m, _ := send(t, newModel(t, "minimal"), "a")
	m = typed(t, m, "cé")
	m, _ = send(t, m, "backspace")
	if m.mode != modeTypes || m.filter != "c" {
		t.Fatalf("types filter %q", m.filter)
	}
	m, _ = send(t, onField(t, newModel(t, "minimal"), "model", "style"), "c")
	m = typed(t, m, "ré")
	m, _ = send(t, m, "backspace")
	if !utf8.ValidString(m.filter) || m.filter != "r" {
		t.Fatalf("color filter %q", m.filter)
	}
}

func TestSetColorKeepsEveryThemeAttribute(t *testing.T) {
	for _, a := range []string{"bold", "dim", "italic", "underline", "strikethrough", "reverse", "blink"} {
		if !theme.IsAttr(a) {
			continue
		}
		if got := setColor("blue "+a+" bg:green", "red", false); got != a+" red bg:green" {
			t.Fatalf("%s: %q", a, got)
		}
		if got := setColor("blue "+a, "red", true); got != a+" blue bg:red" {
			t.Fatalf("%s: %q", a, got)
		}
	}
	if theme.IsAttr("blue") || theme.IsAttr("bg:bold") || !theme.IsAttr("bold") {
		t.Fatal("IsAttr")
	}
}
