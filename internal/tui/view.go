package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/Diaszano/csl/internal/preset"
)

var (
	boxStyle   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	titleStyle = lipgloss.NewStyle().Bold(true)
	cursor     = lipgloss.NewStyle().Reverse(true)
	dim        = lipgloss.NewStyle().Faint(true)
	errStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

const help = "a add  n line  d del  x del line  shift+↑↓ move  tab edit  t theme  p preset  s sample  +/- width  ctrl+s save  q quit"

func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

func (m Model) render() string {
	w := m.width
	if w <= 0 {
		w = 100
	}
	w = max(w, 24)
	leftW := max(w*2/5, 12)
	rightW := max(w-leftW, 12)

	left := box("Lines", m.listView(), leftW)
	var title, body string
	switch m.mode {
	case modeTypes:
		title, body = "Segment type", m.typesView()
	case modePicker:
		title, body = "Color", m.pickerView()
	default:
		title, body = "Segment", m.fieldsView()
	}
	right := box(title, body, rightW)
	top := lipgloss.JoinHorizontal(lipgloss.Top, left, right)

	names := preset.SampleNames()
	head := fmt.Sprintf("── Preview · width %d · sample %s · theme %s ", m.previewWidth, names[m.scenario%len(names)], m.cfg.Theme)
	status := m.status
	if m.mode == modeConfirm {
		status = m.confirmText()
	}
	if m.dirty && status == "" {
		status = "unsaved changes"
	}
	return lipgloss.JoinVertical(lipgloss.Left, top, head, m.preview(), "", status, dim.Render(help))
}

func box(title, body string, w int) string {
	return boxStyle.Width(w).Render(titleStyle.Render(title) + "\n" + body)
}

func (m Model) listView() string {
	if len(m.cfg.Lines) == 0 {
		return dim.Render("no lines: press a to add a segment")
	}
	var b strings.Builder
	for l, ln := range m.cfg.Lines {
		row := fmt.Sprintf("line %d", l+1)
		if len(ln.Segments) == 0 {
			row += " (empty)"
			if m.line == l && m.seg == -1 {
				row = cursor.Render(row)
			}
		}
		b.WriteString(row + "\n")
		for s, sg := range ln.Segments {
			row := "  " + sg.Type
			if sg.Style != "" {
				row += " " + dim.Render(sg.Style)
			}
			if m.line == l && m.seg == s {
				row = cursor.Render("  "+sg.Type) + " " + dim.Render(sg.Style)
				if m.mode == modeList {
					row = "▸" + row[1:]
				}
			}
			b.WriteString(row + "\n")
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (m Model) typesView() string {
	var b strings.Builder
	fmt.Fprintf(&b, "filter: %s_\n", m.filter)
	types := m.filteredTypes()
	start := max(0, m.pick-10)
	for i := start; i < len(types) && i < start+20; i++ {
		row := "  " + types[i]
		if i == m.pick {
			row = cursor.Render(row)
		}
		b.WriteString(row + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (m Model) pickerView() string { return "" }

func (m Model) confirmText() string { return "" }

var _ = errStyle
