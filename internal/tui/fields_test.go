package tui

import (
	"strings"
	"testing"

	"github.com/Diaszano/csl/internal/config"
)

// onField selects the segment of the given type and moves the editor to a field.
func onField(t *testing.T, m Model, segType, field string) Model {
	t.Helper()
	found := false
	for l, ln := range m.cfg.Lines {
		for s, sg := range ln.Segments {
			if sg.Type == segType && !found {
				m.line, m.seg, found = l, s, true
			}
		}
	}
	if !found {
		t.Fatalf("no %s segment", segType)
	}
	m, _ = send(t, m, "tab")
	i := fieldIndex(field)
	if i < 0 {
		t.Fatalf("no field %s", field)
	}
	for range i {
		m, _ = send(t, m, "down")
	}
	if m.mode != modeFields || fields[m.field].name != field {
		t.Fatalf("mode %v field %d", m.mode, m.field)
	}
	return m
}

func edit(t *testing.T, m Model, value string) Model {
	t.Helper()
	m, _ = send(t, m, "enter", "ctrl+u")
	m = typed(t, m, value)
	m, _ = send(t, m, "enter")
	return m
}

func TestEditFormat(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "model", "format")
	m = edit(t, m, "M:{value}")
	if sel(m).Format != "M:{value}" || m.mode != modeFields || !m.Dirty() {
		t.Fatalf("%q mode %v", sel(m).Format, m.mode)
	}
	if !strings.Contains(plain(m.preview()), "M:Opus 5.5") {
		t.Fatal(m.preview())
	}
}

func TestEditStyleInvalid(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "model", "style")
	old := sel(m).Style
	m = edit(t, m, "bold nocolor")
	if m.mode != modeInput || m.inputErr == "" || !strings.Contains(plain(m.render()), m.inputErr) {
		t.Fatalf("mode %v err %q", m.mode, m.inputErr)
	}
	m, _ = send(t, m, "esc")
	if sel(m).Style != old || m.mode != modeFields {
		t.Fatalf("%q", sel(m).Style)
	}
}

func TestEditLevelsRoundTrip(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "context", "levels")
	m = edit(t, m, "70:yellow, 90:bold red")
	want := []config.Level{{At: 70, Style: "yellow"}, {At: 90, Style: "bold red"}}
	if len(sel(m).Levels) != 2 || sel(m).Levels[0] != want[0] || sel(m).Levels[1] != want[1] {
		t.Fatalf("%+v", sel(m).Levels)
	}
	if got := fields[fieldIndex("levels")].get(sel(m)); got != "70:yellow, 90:bold red" {
		t.Fatal(got)
	}
	m = edit(t, m, "70")
	if m.inputErr == "" {
		t.Fatal("bad levels accepted")
	}
}

func TestToggleShowEmpty(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "model", "show_empty")
	v := sel(m).ShowEmpty
	m, _ = send(t, m, "enter")
	if sel(m).ShowEmpty == v || !m.Dirty() {
		t.Fatal("not toggled")
	}
}

func TestEditPriorityNumber(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "model", "priority")
	m = edit(t, m, "abc")
	if m.inputErr == "" {
		t.Fatal("non-number accepted")
	}
	m, _ = send(t, m, "esc")
	m = edit(t, m, "5")
	if sel(m).Priority != 5 {
		t.Fatal(sel(m).Priority)
	}
}

func TestChangeType(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "model", "type")
	m, _ = send(t, m, "enter")
	m = typed(t, m, "version")
	m, _ = send(t, m, "enter")
	if m.cfg.Lines[0].Segments[m.seg].Type != "version" || m.mode != modeFields {
		t.Fatalf("%+v mode %v", sel(m), m.mode)
	}
}

func TestColorPickerKeepsAttributes(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "model", "style")
	sel(m).Style = "bold italic blue"
	m, _ = send(t, m, "c")
	if m.mode != modePicker {
		t.Fatal("picker not open")
	}
	m = typed(t, m, "red")
	m, _ = send(t, m, "enter")
	if sel(m).Style != "bold italic red" || m.mode != modeFields {
		t.Fatalf("%q", sel(m).Style)
	}
	sel(m).Style = "bold italic blue bg:green"
	m, _ = send(t, m, "c", "tab")
	m = typed(t, m, "red")
	m, _ = send(t, m, "enter")
	if sel(m).Style != "bold italic blue bg:red" {
		t.Fatalf("%q", sel(m).Style)
	}
	m, _ = send(t, m, "c")
	m = typed(t, m, "200")
	m, _ = send(t, m, "enter")
	if sel(m).Style != "bold italic 200 bg:red" {
		t.Fatalf("%q", sel(m).Style)
	}
	m.View()
}

func TestEscCancels(t *testing.T) {
	m := onField(t, newModel(t, "minimal"), "model", "format")
	old := sel(m).Format
	m, _ = send(t, m, "enter", "ctrl+u")
	m = typed(t, m, "zzz")
	m, _ = send(t, m, "esc")
	if sel(m).Format != old || m.mode != modeFields {
		t.Fatal("esc applied the edit")
	}
	m, _ = send(t, m, "esc")
	if m.mode != modeList {
		t.Fatal("esc did not leave the editor")
	}
}
