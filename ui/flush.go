package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/notestate"
)

// Edits is the open notes of a Model and of every one that comes from it.
// After a panic bubbletea gives no model back: main keeps this.
type Edits struct{ ws *workspace }

// Edits is what main saves when the program ends.
func (m Model) Edits() *Edits { return m.edits }

// follow runs after every update: the workspace may be another, and a note
// just opened belongs to the account the book has now.
func (e *Edits) follow(m *Model) {
	if e.ws = m.ws; e.ws == nil {
		return
	}
	for _, b := range e.ws.bufs {
		if b.owner == nil {
			k := m.noteKey(m.relOf(b.path))
			b.owner, b.ownerGen = &k, notestate.Gen()
		}
	}
}

// Flush saves every unsaved edit, whatever ended the program. The push happens
// on the next sync. A text that cannot go to its note is kept in a file only
// the user can read, out of the book (notestate.Recover). stderr names those
// files and the conflict copies. crashed: the program panicked, maybe halfway
// through a change, so what the note's file has now is kept too.
func (e *Edits) Flush(stderr io.Writer, crashed bool) {
	if e == nil || e.ws == nil {
		return
	}
	say := func(k i18n.Key, args ...any) { fmt.Fprintln(stderr, i18n.T(k, args...)) }
	for _, b := range e.ws.bufs {
		if !b.dirty() {
			continue
		}
		name, safe := filepath.Base(b.path), true
		if crashed {
			data, err := os.ReadFile(b.path)
			if err == nil {
				var f string
				if f, err = b.keep(string(data)); err == nil {
					say(i18n.CoreFlushBefore, name, f)
				}
			}
			safe = err == nil || os.IsNotExist(err) // else the file stays as it is
		}
		if safe && e.save(b) {
			if b.copied != "" {
				say(i18n.CoreFlushConflict, name, b.copied)
			}
			continue
		}
		if f, err := b.keep(b.eng.Text()); err != nil {
			say(i18n.CoreFlushLost, name, err)
		} else {
			say(i18n.CoreFlushRecovered, name, f)
		}
	}
}

// save is saveBuffer without a program around it. A second panic is a failure
// like any other.
func (e *Edits) save(b *noteBuffer) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	b.copied = ""
	m := Model{ws: e.ws} // no bookMgr: no push while exiting
	m.saveBuffer(b)
	return !b.dirty()
}

// TellRecovered makes m say at start that there are recovered texts, and where.
func (m Model) TellRecovered() Model {
	m.tellRecovered = true
	return m
}

type recoveredMsg struct {
	dir string
	n   int
}

// sweepRecovered deletes the old ones and reports the others.
func sweepRecovered() tea.Msg {
	dir, n := notestate.SweepRecovered(time.Now())
	if n == 0 {
		return nil
	}
	return recoveredMsg{dir, n}
}

// keep writes text to a recovery file of b's note.
func (b *noteBuffer) keep(text string) (string, error) {
	k := notestate.Key{Book: filepath.Dir(b.path), Note: filepath.Base(b.path)}
	if b.owner != nil {
		k = *b.owner
	}
	return notestate.Recover(k, b.ownerGen, text, saveNow())
}
