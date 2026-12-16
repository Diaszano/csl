package tui

import tea "charm.land/bubbletea/v2"

func (m Model) updateConfirm(_ string) (tea.Model, tea.Cmd) { return m, nil }
func (m Model) requestSave() (tea.Model, tea.Cmd)           { return m, nil }
func (m Model) requestQuit() (tea.Model, tea.Cmd)           { return m, tea.Quit }
