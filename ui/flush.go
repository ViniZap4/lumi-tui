package ui

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/domain"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/notestate"
)

// Edits is the open notes of a Model and of every one that comes from it.
// After a panic bubbletea gives no model back: main keeps this.
type Edits struct {
	ws   *workspace
	root string // the book's folder
	// what the feed knows of the book's notes; nil without one, and after a
	// panic, which may have left it locked
	mgr  *feed.Manager
	book string
}

// notePath is where the last sync left the note with the header of n, and the id
// it has now; read is when the file at rel was read.
func (e *Edits) notePath(n *domain.Note, rel string, read time.Time) (at, now string) {
	if e == nil || e.mgr == nil || e.book == "" {
		return "", ""
	}
	return e.mgr.NotePath(e.book, n, rel, read)
}

// canvasPath is where the last sync left the canvas of b.
func (e *Edits) canvasPath(b *noteBuffer, rel string) string {
	if e == nil || e.mgr == nil || e.book == "" {
		return ""
	}
	return e.mgr.CanvasPath(e.book, b.canvasID, rel, b.read)
}

// rememberCanvas notes which canvas b is while its file is where the sync left it.
func (e *Edits) rememberCanvas(b *noteBuffer, rel string) {
	if b.isCanvas && b.canvasID == "" && e != nil && e.mgr != nil && e.book != "" {
		b.canvasID = e.mgr.CanvasID(e.book, rel)
	}
}

// freed: the file at rel, read there at that time, was taken away since.
func (e *Edits) freed(rel string, read time.Time) bool {
	return e != nil && e.mgr != nil && e.book != "" && e.mgr.Freed(e.book, rel, read)
}

// wrote tells the marks of the hidden notes what was written.
func (e *Edits) wrote(w feed.Wrote) bool {
	return e != nil && e.mgr != nil && e.book != "" && e.mgr.Wrote(e.book, w)
}

// Edits is what main saves when the program ends.
func (m Model) Edits() *Edits { return m.edits }

// follow runs after every update: the workspace may be another; a note just
// opened, or of a book that was only local, belongs to the account the book has
// now; and that account may have signed out, or in again.
func (e *Edits) follow(m *Model) {
	e.mgr, e.book = m.bookMgr, m.activeBookID
	if e.ws, e.root = m.ws, m.rootDir; e.ws == nil || len(e.ws.bufs) == 0 {
		return
	}
	gen := notestate.Gen() // before asking who is signed in
	now, in := m.noteKey(""), true
	if now.Account != "" {
		v, ok := m.bookMgr.View(m.activeBookID)
		in = ok && v.SignedIn
	}
	for _, b := range e.ws.bufs {
		if b.owner == nil || b.owner.Server == "" && b.owner.Account == "" && now.Account != "" {
			k := now
			k.Note = m.relOf(b.path)
			b.owner = &k
			e.rememberCanvas(b, k.Note)
		}
		if k := *b.owner; k.Server != now.Server || k.Account != now.Account || k.Book != now.Book {
			continue
		}
		if b.ownerOut = !in; in {
			b.ownerGen = gen
		}
	}
}

// Flush saves every unsaved edit, whatever ended the program. The push happens
// on the next sync. A text that cannot go to its note is kept in a file only
// the user can read, out of the book (notestate.Recover). stderr names those
// files and the conflict copies. Nothing is kept there for an account that
// signed out: the text stays in the book, as a conflict copy. crashed: the
// program panicked, maybe halfway through a change, so what the note's file has
// now is kept too.
func (e *Edits) Flush(stderr io.Writer, crashed bool) {
	if e == nil || e.ws == nil {
		return
	}
	if crashed {
		e.mgr = nil
	}
	say := func(k i18n.Key, args ...any) { fmt.Fprintln(stderr, i18n.T(k, args...)) }
	for _, b := range slices.Collect(maps.Values(e.ws.bufs)) { // a moved note changes the map
		if !b.dirty() {
			continue
		}
		name, safe := filepath.Base(b.path), true
		if crashed {
			data, err := os.ReadFile(e.fileOf(b))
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
		f, err := b.keep(b.eng.Text())
		if err != nil {
			f, err = b.keepBeside()
		}
		if err != nil {
			say(i18n.CoreFlushLost, name, err)
		} else {
			say(i18n.CoreFlushRecovered, name, f)
		}
	}
}

// model is what saves when there is no program: no bookMgr, so nothing is
// pushed while exiting, and nobody types in a pane.
func (e *Edits) model() Model {
	ws := *e.ws
	ws.focus = nil
	return Model{ws: &ws, rootDir: e.root, edits: e}
}

// fileOf is the file the next save of b goes to.
func (e *Edits) fileOf(b *noteBuffer) (file string) {
	defer func() {
		if recover() != nil {
			file = b.path
		}
	}()
	if _, err := os.Stat(b.path); !os.IsNotExist(err) {
		return b.path
	}
	m := e.model()
	return firstNonEmptyStr(m.movedTo(b).to, b.path)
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
	m := e.model()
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
	at  time.Time // when they were counted
}

// sweepRecovered deletes the old ones and reports the others.
func sweepRecovered() tea.Msg {
	now := time.Now()
	dir, n := notestate.SweepRecovered(now)
	if n == 0 {
		return nil
	}
	return recoveredMsg{dir, n, now}
}

// keep writes text to a recovery file of b's note.
func (b *noteBuffer) keep(text string) (string, error) {
	k := notestate.Key{Book: filepath.Dir(b.path), Note: filepath.Base(b.path)}
	if b.ownerOut {
		return "", errSignedOut
	}
	if b.owner != nil {
		k = *b.owner
	}
	return notestate.Recover(k, b.ownerGen, text, saveNow())
}

var errSignedOut = errors.New("signed out")

// keepBeside writes b's text as a conflict copy, which is never sent.
func (b *noteBuffer) keepBeside() (file string, err error) {
	defer func() {
		if recover() != nil {
			file, err = "", errors.New("panic")
		}
	}()
	if _, err := os.Stat(b.path); err != nil {
		return "", err
	}
	return writeConflictCopy(b.path, b.eng.Text())
}
