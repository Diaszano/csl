package tui

import (
	"fmt"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/segment"
)

// WithStatus shows a message in the status bar when the builder opens.
func (m Model) WithStatus(s string) Model {
	m.status = s
	return m
}

func (m Model) ask(c confirmKind) Model {
	m.confirm, m.prevMode, m.mode = c, m.mode, modeConfirm
	return m
}

// needsWarning: the first save over an existing file drops its comments, so it asks first.
func (m Model) needsWarning() bool {
	_, err := os.Stat(m.path)
	return err == nil && !m.savedOnce
}

func (m Model) requestSave() (tea.Model, tea.Cmd) {
	if m.needsWarning() {
		return m.ask(confirmSave), nil
	}
	m.save()
	return m, nil
}

func (m Model) requestQuit() (tea.Model, tea.Cmd) {
	if m.dirty {
		return m.ask(confirmQuit), nil
	}
	return m, tea.Quit
}

func (m Model) confirmText() string {
	if m.confirm == confirmSave {
		return fmt.Sprintf("Comments in %s will be lost; a backup goes to %s.bak. Save? (y/n)", m.path, filepath.Base(m.path))
	}
	extra := ""
	if m.needsWarning() {
		extra = " (comments are not kept; backup in .bak)"
	}
	return "Unsaved changes. Save before quitting?" + extra + " (y/n, esc to stay)"
}

func (m Model) updateConfirm(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "y", "Y":
		m.mode = m.prevMode
		ok := m.save()
		if m.confirm == confirmQuit && ok {
			return m, tea.Quit
		}
	case "n", "N":
		m.mode = m.prevMode
		if m.confirm == confirmQuit {
			return m, tea.Quit
		}
	case "esc":
		m.mode = m.prevMode
	}
	return m, nil
}

// save writes the config atomically. The first save over an existing file copies it to .bak.
// It reports success; on failure the error goes to the status bar and the changes stay dirty.
func (m *Model) save() bool {
	if err := m.write(); err != nil {
		m.status = "save failed: " + err.Error()
		return false
	}
	m.dirty, m.savedOnce = false, true
	m.status = "saved " + m.path
	return true
}

func (m *Model) write() error {
	if err := segment.Validate(m.cfg); err != nil {
		return err
	}
	data, err := config.Encode(m.cfg)
	if err != nil {
		return err
	}
	target := m.path
	if r, err := filepath.EvalSymlinks(m.path); err == nil {
		target = r
	}
	if old, err := os.ReadFile(target); err == nil && !m.savedOnce {
		if err := os.WriteFile(m.path+".bak", old, 0o644); err != nil {
			return err
		}
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(f.Name(), 0o644)
	}
	if werr == nil {
		werr = os.Rename(f.Name(), target)
	}
	if werr != nil {
		os.Remove(f.Name())
	}
	return werr
}
