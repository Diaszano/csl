package tui

import tea "charm.land/bubbletea/v2"

func (m Model) updateFields(k string) (tea.Model, tea.Cmd, bool) {
	switch k {
	case "esc", "tab":
		m.mode = modeList
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) updateInput(_ tea.KeyPressMsg, _ string) (tea.Model, tea.Cmd)  { return m, nil }
func (m Model) updatePicker(_ tea.KeyPressMsg, _ string) (tea.Model, tea.Cmd) { return m, nil }

func (m Model) fieldsView() string { return "" }
