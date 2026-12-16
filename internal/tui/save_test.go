package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/input"
)

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func dirtyModel(t *testing.T) Model {
	t.Helper()
	m := newModel(t, "minimal")
	m, _ = send(t, m, "d")
	if !m.Dirty() {
		t.Fatal("not dirty")
	}
	return m
}

func TestSaveFirstTimeAsksAndBacksUp(t *testing.T) {
	m := dirtyModel(t)
	os.WriteFile(m.path, []byte("# my comments\n"), 0o644)
	m, _ = send(t, m, "ctrl+s")
	if m.mode != modeConfirm {
		t.Fatal("no confirmation before the first save")
	}
	m, _ = send(t, m, "y")
	if m.Dirty() || m.mode != modeList {
		t.Fatalf("dirty %v mode %v status %q", m.Dirty(), m.mode, m.status)
	}
	if bak, _ := os.ReadFile(m.path + ".bak"); string(bak) != "# my comments\n" {
		t.Fatalf("backup %q", bak)
	}
	m, _ = send(t, m, "d", "ctrl+s")
	if m.mode == modeConfirm || m.Dirty() {
		t.Fatal("second save asked again or failed")
	}
	if bak, _ := os.ReadFile(m.path + ".bak"); string(bak) != "# my comments\n" {
		t.Fatal("backup overwritten by the second save")
	}
}

func TestSaveNewFileNoPrompt(t *testing.T) {
	m := dirtyModel(t)
	m, _ = send(t, m, "ctrl+s")
	if m.mode == modeConfirm || m.Dirty() {
		t.Fatalf("mode %v status %q", m.mode, m.status)
	}
	if _, err := os.Stat(m.path + ".bak"); err == nil {
		t.Fatal("backup of a file that did not exist")
	}
}

func TestSaveErrorKeepsDirty(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a read-only directory does not stop file creation on Windows")
	}
	m := dirtyModel(t)
	dir := filepath.Join(t.TempDir(), "ro")
	os.MkdirAll(dir, 0o555)
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	m.path = filepath.Join(dir, "sub", "config.toml")
	m, _ = send(t, m, "ctrl+s")
	if !m.Dirty() || m.status == "" {
		t.Fatalf("dirty %v status %q", m.Dirty(), m.status)
	}
}

func TestQuitCleanQuits(t *testing.T) {
	m := newModel(t, "minimal")
	if _, cmd := send(t, m, "q"); !isQuit(cmd) {
		t.Fatal("did not quit")
	}
}

func TestQuitDirtyAsks(t *testing.T) {
	m := dirtyModel(t)
	m, cmd := send(t, m, "q")
	if m.mode != modeConfirm || isQuit(cmd) {
		t.Fatal("quit without asking")
	}
	m, cmd = send(t, m, "esc")
	if m.mode == modeConfirm || isQuit(cmd) {
		t.Fatal("esc did not cancel")
	}
	m, _ = send(t, m, "q")
	if _, cmd = send(t, m, "n"); !isQuit(cmd) {
		t.Fatal("n did not quit")
	}
	if _, err := os.Stat(m.path); err == nil {
		t.Fatal("n saved")
	}
}

func TestQuitDirtySaves(t *testing.T) {
	m := dirtyModel(t)
	m, _ = send(t, m, "q")
	m, cmd := send(t, m, "y")
	if !isQuit(cmd) || m.Dirty() {
		t.Fatal("y did not save and quit")
	}
	if _, err := os.Stat(m.path); err != nil {
		t.Fatal(err)
	}
}

func TestSavedFileParses(t *testing.T) {
	m := onField(t, newModel(t, "catppuccin-3l"), "model", "format")
	m = edit(t, m, "[{value}]")
	m, _ = send(t, m, "esc", "ctrl+s")
	data, err := os.ReadFile(m.path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := app.ParseConfig(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	sample, _ := os.ReadFile("../preset/samples/full.json")
	env := func(string) string { return "" }
	a := app.Render(cfg, input.Decode(bytes.NewReader(sample)), env, fixedNow)
	b := app.Render(m.cfg, input.Decode(bytes.NewReader(sample)), env, fixedNow)
	if !bytes.Equal(a, b) || !bytes.Contains(a, []byte("[Opus 5.5]")) {
		t.Fatalf("%q\n%q", a, b)
	}
}

var fixedNow = time.Unix(1796990000, 0)

func TestSaveKeepsExistingBackup(t *testing.T) {
	m := dirtyModel(t)
	os.WriteFile(m.path, []byte("orig"), 0o600)
	os.WriteFile(m.path+".bak", []byte("mine"), 0o644)
	m, _ = send(t, m, "ctrl+s", "y")
	if bak, _ := os.ReadFile(m.path + ".bak"); string(bak) != "mine" {
		t.Fatalf("user backup overwritten: %q", bak)
	}
	found := false
	matches, _ := filepath.Glob(m.path + ".bak-*")
	for _, p := range matches {
		if b, _ := os.ReadFile(p); string(b) == "orig" {
			found = true
		}
	}
	if !found {
		t.Fatalf("original not backed up: %v", matches)
	}
	if fi, _ := os.Stat(m.path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}
