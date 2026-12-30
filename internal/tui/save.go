package tui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/Diaszano/gocore/errorsx"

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
	if m.confirm == confirmPreset {
		return "Load the next preset and discard your unsaved changes? (y/n)"
	}
	if m.confirm == confirmSave {
		return fmt.Sprintf(
			"Comments in %s will be lost; the current file is kept as a .bak backup. Save? (y/n)",
			m.path,
		)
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
		if m.confirm == confirmPreset {
			m.nextPreset()
			return m, nil
		}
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

// backup writes name, or name-YYYYMMDD-HHMMSS(-N) when name exists: a backup is never overwritten.
func backup(name string, data []byte, mode os.FileMode) error {
	stamp := name + "-" + time.Now().Format("20060102-150405") //nolint:clock-seam
	for i := 0; i < 100; i++ {
		p := name
		if i == 1 {
			p = stamp
		} else if i > 1 {
			p = fmt.Sprintf("%s-%d", stamp, i)
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	}
	return errorsx.New("too many backups of " + name)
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
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(target); err == nil {
		mode = fi.Mode().Perm()
	}
	if old, err := os.ReadFile(target); err == nil && !m.savedOnce {
		if err := backup(m.path+".bak", old, mode); err != nil {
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
		werr = os.Chmod(f.Name(), mode)
	}
	if werr == nil {
		werr = os.Rename(f.Name(), target)
	}
	if werr != nil {
		os.Remove(f.Name())
	}
	return werr
}
