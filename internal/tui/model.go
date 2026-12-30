// Package tui is the terminal builder behind `csl edit`.
package tui

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/Diaszano/csl/internal/app"
	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/input"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/segment"
)

const (
	minWidth     = 20
	maxWidth     = 300
	defaultWidth = 120
	widthStep    = 10
)

type mode int

const (
	modeList    mode = iota // segment list has focus
	modeFields              // field editor has focus
	modeTypes               // choosing a segment type
	modeInput               // editing a field value
	modePicker              // choosing a color
	modeConfirm             // answering a y/n question
)

type confirmKind int

const (
	confirmSave confirmKind = iota
	confirmQuit
	confirmPreset
)

// Model is the whole builder state. The config being edited is the only source of truth;
// the preview is rendered from it on every View.
type Model struct {
	cfg    *config.Config
	path   string
	getenv func(string) string

	line, seg int // selection; seg == -1 selects an empty line
	field     int
	mode      mode
	prevMode  mode // where esc returns from the type list

	filter    string // type list / color picker filter
	pick      int    // highlighted entry in the type list / color picker
	typesAdd  bool   // the type list adds a segment (true) or changes the selected one
	pickBG    bool   // the color picker sets bg:<color>
	input     textinput.Model
	inputErr  string
	confirm   confirmKind
	presetIdx int

	width, height int
	previewWidth  int
	scenario      int

	dirty, savedOnce bool
	status           string
}

// New starts the builder on cfg, which will be saved to path.
func New(cfg *config.Config, path string, getenv func(string) string) Model {
	m := Model{
		cfg: cfg, path: path, getenv: getenv, seg: -1, previewWidth: defaultWidth, presetIdx: -1,
		scenario: max(slices.Index(preset.SampleNames(), "full"), 0),
	}
	if len(cfg.Lines) > 0 && len(cfg.Lines[0].Segments) > 0 {
		m.seg = 0
	}
	m.input = textinput.New()
	return m
}

// Dirty reports unsaved changes.
func (m Model) Dirty() bool { return m.dirty }

// Config is the config being edited.
func (m Model) Config() *config.Config { return m.cfg }

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyPressMsg:
		k := msg.String()
		if k == "ctrl+c" && m.mode != modeConfirm {
			// Leave the sub-mode first, so cancelling the quit prompt lands where esc still works.
			switch m.mode {
			case modeTypes:
				m.mode = m.prevMode
			case modeInput:
				m.mode, m.inputErr = modeFields, ""
				m.input.Blur()
			case modePicker:
				m.mode = modeFields
			}
			return m.requestQuit()
		}
		switch m.mode {
		case modeTypes:
			return m.updateTypes(msg, k)
		case modeInput:
			return m.updateInput(msg, k)
		case modePicker:
			return m.updatePicker(msg, k)
		case modeConfirm:
			return m.updateConfirm(k)
		case modeFields:
			if mm, cmd, ok := m.updateFields(k); ok {
				return mm, cmd
			}
		default:
			if mm, cmd, ok := m.updateList(k); ok {
				return mm, cmd
			}
		}
		return m.updateGlobal(k)
	}
	if m.mode == modeInput {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateGlobal(k string) (tea.Model, tea.Cmd) {
	switch k {
	case "t":
		names := preset.ThemeNames()
		i := slices.Index(names, m.cfg.Theme)
		m.cfg.Theme = names[(i+1)%len(names)]
		m.dirty = true
	case "p":
		if m.dirty {
			return m.ask(confirmPreset), nil
		}
		m.nextPreset()
	case "s":
		m.scenario = (m.scenario + 1) % len(preset.SampleNames())
	case "+", "=":
		m.previewWidth = min(m.previewWidth+widthStep, maxWidth)
	case "-":
		m.previewWidth = max(m.previewWidth-widthStep, minWidth)
	case "ctrl+s":
		return m.requestSave()
	case "q", "ctrl+c":
		return m.requestQuit()
	}
	return m, nil
}

// nextPreset replaces the whole config with the next built-in preset.
func (m *Model) nextPreset() {
	names := preset.Names()
	m.presetIdx = (m.presetIdx + 1) % len(names)
	if cfg, err := app.LoadPreset(names[m.presetIdx]); err == nil {
		m.cfg = cfg
		m.line, m.seg, m.mode = 0, -1, modeList
		if len(cfg.Lines) > 0 && len(cfg.Lines[0].Segments) > 0 {
			m.seg = 0
		}
		m.dirty = true
		m.status = "loaded preset " + names[m.presetIdx]
	}
}

// presetName is the last preset loaded with p ("" if none).
func (m Model) presetName() string {
	if m.presetIdx < 0 {
		return ""
	}
	return preset.Names()[m.presetIdx]
}

type pos struct{ line, seg int }

// rows lists every selectable row: each segment, and each empty line as (line, -1).
func (m Model) rows() []pos {
	var out []pos
	for l, ln := range m.cfg.Lines {
		if len(ln.Segments) == 0 {
			out = append(out, pos{l, -1})
		}
		for s := range ln.Segments {
			out = append(out, pos{l, s})
		}
	}
	return out
}

func (m Model) selected() *config.Segment {
	if m.line < len(m.cfg.Lines) && m.seg >= 0 && m.seg < len(m.cfg.Lines[m.line].Segments) {
		return &m.cfg.Lines[m.line].Segments[m.seg]
	}
	return nil
}

func (m *Model) clamp() {
	if len(m.cfg.Lines) == 0 {
		m.line, m.seg = 0, -1
		return
	}
	m.line = min(max(m.line, 0), len(m.cfg.Lines)-1)
	n := len(m.cfg.Lines[m.line].Segments)
	if n == 0 {
		m.seg = -1
	} else {
		m.seg = min(max(m.seg, 0), n-1)
	}
}

func (m Model) updateList(k string) (tea.Model, tea.Cmd, bool) {
	rows := m.rows()
	cur := slices.Index(rows, pos{m.line, m.seg})
	switch k {
	case "up", "k", "down", "j":
		if len(rows) == 0 {
			break
		}
		d := 1
		if k == "up" || k == "k" {
			d = -1
		}
		p := rows[min(max(cur+d, 0), len(rows)-1)]
		m.line, m.seg = p.line, p.seg
	case "shift+up", "K", "shift+down", "J":
		m.move(k == "shift+up" || k == "K")
	case "a":
		m.openTypes(true)
	case "n":
		at := min(m.line+1, len(m.cfg.Lines))
		m.cfg.Lines = slices.Insert(m.cfg.Lines, at, config.Line{})
		m.line, m.seg, m.dirty = at, -1, true
	case "d":
		if m.selected() != nil {
			l := &m.cfg.Lines[m.line]
			l.Segments = slices.Delete(l.Segments, m.seg, m.seg+1)
			m.dirty = true
			m.clamp()
		}
	case "x":
		if m.line < len(m.cfg.Lines) {
			m.cfg.Lines = slices.Delete(m.cfg.Lines, m.line, m.line+1)
			m.dirty = true
			m.clamp()
		}
	case "tab", "enter":
		if m.selected() != nil {
			m.mode, m.field = modeFields, 0
		}
	default:
		return m, nil, false
	}
	return m, nil, true
}

// move shifts the selected segment one place, crossing into the neighbor line at the ends.
func (m *Model) move(up bool) {
	s := m.selected()
	if s == nil {
		return
	}
	segs := &m.cfg.Lines[m.line].Segments
	switch {
	case up && m.seg > 0:
		(*segs)[m.seg], (*segs)[m.seg-1] = (*segs)[m.seg-1], (*segs)[m.seg]
		m.seg--
	case !up && m.seg < len(*segs)-1:
		(*segs)[m.seg], (*segs)[m.seg+1] = (*segs)[m.seg+1], (*segs)[m.seg]
		m.seg++
	case up && m.line > 0:
		v := *s
		*segs = slices.Delete(*segs, m.seg, m.seg+1)
		m.line--
		m.cfg.Lines[m.line].Segments = append(m.cfg.Lines[m.line].Segments, v)
		m.seg = len(m.cfg.Lines[m.line].Segments) - 1
	case !up && m.line < len(m.cfg.Lines)-1:
		v := *s
		*segs = slices.Delete(*segs, m.seg, m.seg+1)
		m.line++
		m.cfg.Lines[m.line].Segments = slices.Insert(m.cfg.Lines[m.line].Segments, 0, v)
		m.seg = 0
	default:
		return
	}
	m.dirty = true
}

func (m *Model) openTypes(add bool) {
	m.prevMode, m.mode = m.mode, modeTypes
	m.typesAdd, m.filter, m.pick = add, "", 0
}

func (m Model) filteredTypes() []string {
	var out []string
	for _, t := range segment.Types() {
		if strings.Contains(t, m.filter) {
			out = append(out, t)
		}
	}
	return out
}

func (m Model) updateTypes(msg tea.KeyPressMsg, k string) (tea.Model, tea.Cmd) {
	types := m.filteredTypes()
	switch k {
	case "esc":
		m.mode = m.prevMode
	case "up":
		m.pick = max(m.pick-1, 0)
	case "down":
		m.pick = min(m.pick+1, max(len(types)-1, 0))
	case "backspace":
		if m.filter != "" {
			m.filter = dropLastRune(m.filter)
			m.pick = 0
		}
	case "enter":
		if len(types) == 0 {
			break
		}
		t := types[min(m.pick, len(types)-1)]
		// Exact filter match wins over the highlighted entry ("cost" vs "cost" in a longer list).
		if slices.Contains(types, m.filter) {
			t = m.filter
		}
		m.mode = m.prevMode
		if m.typesAdd {
			m.insert(config.Segment{Type: t})
		} else if s := m.selected(); s != nil {
			s.Type = t
		}
		m.dirty = true
	default:
		if msg.Text != "" {
			m.filter += msg.Text
			m.pick = 0
		}
	}
	return m, nil
}

func dropLastRune(s string) string {
	_, n := utf8.DecodeLastRuneInString(s)
	return s[:len(s)-n]
}

// insert adds s after the selection (creating the first line if there is none) and selects it.
func (m *Model) insert(s config.Segment) {
	if len(m.cfg.Lines) == 0 {
		m.cfg.Lines = []config.Line{{}}
		m.line, m.seg = 0, -1
	}
	l := &m.cfg.Lines[m.line]
	at := m.seg + 1
	l.Segments = slices.Insert(l.Segments, at, s)
	m.seg = at
}

// preview renders the config with the current sample, theme and width, exactly as the binary would.
func (m Model) preview() string {
	names := preset.SampleNames()
	data, _ := preset.Sample(names[m.scenario%len(names)])
	env := func(k string) string {
		switch k {
		case "COLUMNS":
			return strconv.Itoa(m.previewWidth)
		case "COLORTERM":
			return "truecolor"
		case "NO_COLOR":
			return ""
		}
		return m.getenv(k)
	}
	now := time.Now() //nolint:clock-seam
	return string(app.Render(m.cfg, input.Decode(bytes.NewReader(data)), env, now))
}
