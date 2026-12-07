package ui

import tea "github.com/charmbracelet/bubbletea"

type p2View struct{ cur int }

func (v *p2View) histExtra() string       { return "" }
func (v *p2View) histID() string          { return "" }
func (v *p2View) restore(x string)        {}
func (m *Model) loadP2(v *p2View) tea.Cmd { return nil }
