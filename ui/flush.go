package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// Edits is the open notes of a Model and of every one that comes from it.
// After a panic bubbletea gives no model back: main keeps this.
type Edits struct{ ws *workspace }

// Edits is what main saves when the program ends.
func (m Model) Edits() *Edits { return m.edits }

// Flush saves every unsaved edit, whatever ended the program. The push happens
// on the next sync. A text that cannot go to its note goes to a file only the
// user can read, out of the book, that stderr names.
func (e *Edits) Flush(stderr io.Writer) {
	if e == nil || e.ws == nil {
		return
	}
	for _, b := range e.ws.bufs {
		if !b.dirty() || e.save(b) {
			continue
		}
		name := filepath.Base(b.path)
		if f, err := recoverText(name, b.eng.Text()); err != nil {
			fmt.Fprintln(stderr, i18n.T(i18n.CoreFlushLost, name, err))
		} else {
			fmt.Fprintln(stderr, i18n.T(i18n.CoreFlushRecovered, name, f))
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
	m := Model{ws: e.ws} // no bookMgr: no push while exiting
	m.saveBuffer(b)
	return !b.dirty()
}

// recoverText writes text next to lumi's state (~/.config/lumi/state).
func recoverText(name, text string) (path string, err error) {
	dir, err := account.Dir()
	if err != nil {
		return "", err
	}
	dir = filepath.Join(dir, "state", "recovered")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if len(name) > 100 { // room for the rest of the file name
		name = strings.ToValidUTF8(name[len(name)-100:], "")
	}
	name = strings.ReplaceAll(name, "*", "_")
	f, err := os.CreateTemp(dir, saveNow().Format("2006-01-02-150405")+"-*-"+name) // 0600
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	if serr := f.Sync(); err == nil {
		err = serr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
