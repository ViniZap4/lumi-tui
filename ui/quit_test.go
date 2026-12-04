package ui

import (
	"reflect"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// quits reports whether cmd (batches and sequences included) ends in
// tea.Quit. Timers are not waited for.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(50 * time.Millisecond):
		return false
	}
	if _, ok := msg.(tea.QuitMsg); ok {
		return true
	}
	if v := reflect.ValueOf(msg); v.IsValid() && v.Kind() == reflect.Slice {
		for i := 0; i < v.Len(); i++ {
			if c, ok := v.Index(i).Interface().(tea.Cmd); ok && quits(c) {
				return true
			}
		}
	}
	return false
}

// Ctrl-c is predictable everywhere: it cancels what is transient (a
// text input, a prompt, the palette, help, hint mode, insert mode) and
// otherwise quits lumi, whatever the view.
func TestCtrlCQuitsFromEveryView(t *testing.T) {
	book := func() Model { return newTreeModel(t, notesVault(t)) }
	start, _, _, _ := newStartModel(t)
	cal, _, _ := calModel(t)
	proj, _ := projViewModel(t)
	views := map[string]Model{
		"explorer": book(),
		"backdrop": keys(t, book(), "esc"),
		"reader":   openNamed(t, book(), "One"),
		"source":   keys(t, openNamed(t, book(), "One"), "e"),
		"board":    openNamed(t, book(), "Board"),
		"canvas":   openNamed(t, book(), "map"),
		"inicio":   start,
		"books":    keys(t, start, "g", "b"),
		"calendar": cal,
		"project":  openNamed(t, proj, "App"),
		"settings": keys(t, book(), "esc", ","),
	}
	for name, m := range views {
		if _, cmd := m.Update(keyMsg("ctrl+c")); !quits(cmd) {
			t.Errorf("%s: Ctrl-c should quit", name)
		}
	}
	transient := map[string]Model{
		"palette": keys(t, book(), "esc", " "),
		"help":    keys(t, book(), "esc", "?"),
		"filter":  keys(t, book(), "/"),
	}
	for name, m := range transient {
		next, cmd := m.Update(keyMsg("ctrl+c"))
		if quits(cmd) {
			t.Errorf("%s: Ctrl-c should cancel, not quit", name)
		}
		if n := next.(Model); n.showPalette || n.showHelp || n.filterTyping {
			t.Errorf("%s: Ctrl-c should close it", name)
		}
	}
}
