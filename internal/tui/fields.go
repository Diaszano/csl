package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/Diaszano/gocore/errorsx"

	"github.com/Diaszano/csl/internal/config"
	"github.com/Diaszano/csl/internal/preset"
	"github.com/Diaszano/csl/internal/theme"
)

type fieldKind int

const (
	kindText   fieldKind = iota
	kindToggle           // enter flips it
	kindType             // enter opens the type list
)

type field struct {
	name string
	kind fieldKind
	get  func(*config.Segment) string
	set  func(*config.Segment, string) error
}

func text(name string, p func(*config.Segment) *string) field {
	return field{
		name, kindText,
		func(s *config.Segment) string { return *p(s) },
		func(s *config.Segment, v string) error { *p(s) = v; return nil },
	}
}

func toggle(name string, p func(*config.Segment) *bool) field {
	return field{
		name, kindToggle,
		func(s *config.Segment) string { return strconv.FormatBool(*p(s)) },
		func(s *config.Segment, _ string) error { *p(s) = !*p(s); return nil },
	}
}

var fields = []field{
	{"type", kindType, func(s *config.Segment) string { return s.Type }, nil},
	{
		"style",
		kindText,
		func(s *config.Segment) string { return s.Style },
		func(s *config.Segment, v string) error {
			if err := theme.ValidStyle(v); err != nil {
				return err
			}
			s.Style = v
			return nil
		},
	},
	text("format", func(s *config.Segment) *string { return &s.Format }),
	text("label", func(s *config.Segment) *string { return &s.Label }),
	text("text", func(s *config.Segment) *string { return &s.Text }),
	text("display", func(s *config.Segment) *string { return &s.Display }),
	text("mode", func(s *config.Segment) *string { return &s.Mode }),
	text("icon", func(s *config.Segment) *string { return &s.Icon }),
	text("link", func(s *config.Segment) *string { return &s.Link }),
	{
		"priority",
		kindText,
		func(s *config.Segment) string { return strconv.Itoa(s.Priority) },
		func(s *config.Segment, v string) error {
			n, err := strconv.Atoi(strings.TrimSpace(v))
			if err != nil {
				return errorsx.New("priority must be a whole number")
			}
			s.Priority = n
			return nil
		},
	},
	toggle("show_empty", func(s *config.Segment) *bool { return &s.ShowEmpty }),
	toggle("glue", func(s *config.Segment) *bool { return &s.Glue }),
	{"levels", kindText, levelsText, setLevels},
}

func fieldIndex(name string) int {
	return slices.IndexFunc(fields, func(f field) bool { return f.name == name })
}

// levelsText shows levels as "70:yellow, 90:bold red".
func levelsText(s *config.Segment) string {
	parts := make([]string, len(s.Levels))
	for i, l := range s.Levels {
		parts[i] = strconv.FormatFloat(l.At, 'f', -1, 64) + ":" + l.Style
	}
	return strings.Join(parts, ", ")
}

func setLevels(s *config.Segment, v string) error {
	var out []config.Level
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		at, style, ok := strings.Cut(part, ":")
		n, err := strconv.ParseFloat(strings.TrimSpace(at), 64)
		if !ok || err != nil {
			return errorsx.Errorf("%q: use number:style, e.g. 70:yellow", part)
		}
		style = strings.TrimSpace(style)
		if err := theme.ValidStyle(style); err != nil {
			return err
		}
		out = append(out, config.Level{At: n, Style: style})
	}
	s.Levels = out
	return nil
}

func (m Model) updateFields(k string) (tea.Model, tea.Cmd, bool) {
	s := m.selected()
	if s == nil {
		m.mode = modeList
		return m, nil, false
	}
	switch k {
	case "esc", "tab":
		m.mode = modeList
	case "up", "k":
		m.field = max(m.field-1, 0)
	case "down", "j":
		m.field = min(m.field+1, len(fields)-1)
	case "c":
		if fields[m.field].name != "style" {
			return m, nil, false
		}
		m.mode, m.filter, m.pick, m.pickBG = modePicker, "", 0, false
	case "enter":
		f := fields[m.field]
		switch f.kind {
		case kindType:
			m.openTypes(false)
		case kindToggle:
			f.set(s, "")
			m.dirty = true
		default:
			m.mode, m.inputErr = modeInput, ""
			m.input.SetValue(f.get(s))
			m.input.CursorEnd()
			return m, m.input.Focus(), true
		}
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m Model) updateInput(msg tea.KeyPressMsg, k string) (tea.Model, tea.Cmd) {
	switch k {
	case "esc":
		m.mode, m.inputErr = modeFields, ""
		m.input.Blur()
		return m, nil
	case "enter":
		s := m.selected()
		if s == nil {
			m.mode = modeList
			return m, nil
		}
		if err := fields[m.field].set(s, m.input.Value()); err != nil {
			m.inputErr = err.Error()
			return m, nil
		}
		m.mode, m.inputErr, m.dirty = modeFields, "", true
		m.input.Blur()
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m Model) fieldsView() string {
	s := m.selected()
	if s == nil {
		return dim.Render("select a segment")
	}
	var b strings.Builder
	for i, f := range fields {
		val := f.get(s)
		row := fmt.Sprintf("%-11s %s", f.name, val)
		if i == m.field && m.mode == modeInput {
			row = fmt.Sprintf("%-11s %s", f.name, m.input.View())
		} else if i == m.field && m.mode == modeFields {
			row = cursor.Render(row)
		}
		b.WriteString(row + "\n")
		if i == m.field && m.mode == modeInput && m.inputErr != "" {
			b.WriteString(errStyle.Render("  "+m.inputErr) + "\n")
		}
	}
	if m.mode == modeFields {
		b.WriteString(dim.Render("enter edit · c color (on style) · esc back"))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// colorChoices: theme keys first, then ANSI names, then the 256-color palette.
func colorChoices() []string {
	out := slices.Clone(theme.RequiredKeys)
	for _, n := range []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"} {
		out = append(out, n, "bright-"+n)
	}
	for i := range 256 {
		out = append(out, strconv.Itoa(i))
	}
	return out
}

func (m Model) filteredColors() []string {
	var out []string
	for _, c := range colorChoices() {
		if strings.Contains(c, m.filter) {
			out = append(out, c)
		}
	}
	return out
}

func (m Model) updatePicker(msg tea.KeyPressMsg, k string) (tea.Model, tea.Cmd) {
	colors := m.filteredColors()
	switch k {
	case "esc":
		m.mode = modeFields
	case "tab":
		m.pickBG = !m.pickBG
	case "up":
		m.pick = max(m.pick-1, 0)
	case "down":
		m.pick = min(m.pick+1, max(len(colors)-1, 0))
	case "backspace":
		if m.filter != "" {
			m.filter = dropLastRune(m.filter)
			m.pick = 0
		}
	case "enter":
		var c string
		switch {
		case slices.Contains(colors, m.filter):
			c = m.filter
		case len(colors) > 0:
			c = colors[min(m.pick, len(colors)-1)]
		case typedColor(m.filter):
			c = m.filter // a literal the list does not hold, e.g. #112233
		default:
			return m, nil
		}
		if s := m.selected(); s != nil {
			s.Style = setColor(s.Style, c, m.pickBG)
			m.dirty = true
		}
		m.mode = modeFields
	default:
		if msg.Text != "" {
			m.filter += msg.Text
			m.pick = 0
		}
	}
	return m, nil
}

// typedColor reports whether f is exactly one color word, not an attribute or a bg: form.
func typedColor(f string) bool {
	return f != "" && !strings.ContainsFunc(f, unicode.IsSpace) &&
		!strings.HasPrefix(f, "bg:") && !theme.IsAttr(f) && theme.ValidStyle(f) == nil
}

// setColor replaces the foreground (or bg:) color of a style, keeping its attributes.
func setColor(style, color string, bg bool) string {
	var attrs, fg, bgs []string
	for _, w := range strings.Fields(style) {
		switch {
		case strings.HasPrefix(w, "bg:"):
			bgs = append(bgs, w)
		case theme.IsAttr(w):
			attrs = append(attrs, w)
		default:
			fg = append(fg, w)
		}
	}
	if bg {
		bgs = []string{"bg:" + color}
	} else {
		fg = []string{color}
	}
	return strings.Join(slices.Concat(attrs, fg, bgs), " ")
}

func (m Model) pickerView() string {
	th, err := preset.Theme(m.cfg.Theme)
	if err != nil {
		th, _ = preset.Theme("catppuccin-mocha")
	}
	target := "foreground"
	if m.pickBG {
		target = "background"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · filter: %s_ · tab fg/bg\n", target, m.filter)
	colors := m.filteredColors()
	start := max(0, m.pick-8)
	for i := start; i < len(colors) && i < start+16; i++ {
		st, _ := theme.ParseStyle(colors[i], th)
		swatch := "\x1b[" + st.SGR(theme.ModeTrue) + "m██\x1b[0m"
		row := "  " + colors[i]
		if i == m.pick {
			row = cursor.Render(row)
		}
		b.WriteString(swatch + row + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}
