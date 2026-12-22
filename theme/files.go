package theme

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ViniZap4/lumi-spec/go/themes"
)

// Themes by file (docs/SPEC-THEMES.md §3, §8.3): the .yaml and .yml files
// of ~/.config/lumi/themes. They come from anyone, so nothing here trusts
// one: a bounded read of regular files only, the reference's line reader
// (never a YAML library), and a bad file is reported and skipped.

const maxFiles = 200

// Dir is the themes folder, shared with the Mac app ("" without a home).
// lumi never creates it by reading.
func Dir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "lumi", "themes")
}

// Diag is an error or a warning about a theme file, by its stable code.
type Diag = themes.Diag

// fileEntry is one file as last read. It never changes after it is built.
type fileEntry struct {
	name  string // in the folder
	stamp string
	file  *themes.File      // nil when the text is not a theme
	raw   map[string]string // legacyWritten, for an older file
	errs  []Diag
	warns []Diag
	// kept: errs is about the file as it is now, the theme is its last
	// good version (§8.2).
	kept bool

	once  sync.Once
	theme *Theme
}

// newEntry parses a file. Its colours are resolved on first use, so that
// starting up only pays for the theme in use.
func newEntry(name, stamp string, data []byte, err error) *fileEntry {
	e := &fileEntry{name: name, stamp: stamp}
	if err != nil {
		e.errs = []Diag{{Code: "unreadable"}}
		return e
	}
	e.file, e.errs, e.warns = themes.Parse(data, strings.TrimSuffix(name, filepath.Ext(name)))
	if e.file != nil && e.file.Legacy {
		e.raw = legacyWritten(string(data))
	}
	return e
}

// load resolves the colours: the theme, or nil and errs.
func (e *fileEntry) load() *Theme {
	e.once.Do(func() {
		if e.kept || e.file == nil {
			return
		}
		r, errs, warns := themes.Resolve(e.file)
		if errs != nil {
			e.errs = errs
			return
		}
		e.warns = append(e.warns, warns...)
		t := build(r)
		t.fromFile = true
		if e.file.Legacy {
			drawAsWritten(&t, e.file, e.raw)
		}
		e.theme = &t
	})
	return e.theme
}

// folder is what the themes folder held when it was last read.
type folder struct {
	dir, stamp string
	entries    []*fileEntry // byte order of the file name
}

// folderMu guards current only, never a read of the disk: the interface
// takes it to draw, and the folder can be on a mount that stopped
// answering. refreshMu keeps one Refresh at a time.
var (
	folderMu  sync.Mutex
	current   *folder
	refreshMu sync.Mutex
	list      = listFolder // tests stall it
)

// files is the folder as last read, reading it on first use.
func files() *folder {
	dir := Dir()
	folderMu.Lock()
	f := current
	folderMu.Unlock()
	if f != nil && f.dir == dir {
		return f
	}
	f = readFolder(dir, nil)
	folderMu.Lock()
	defer folderMu.Unlock()
	if current == nil || current.dir != dir {
		current = f
	}
	return current
}

// Refresh reads the files that changed since the last read and reports
// whether anything did. It only stats the folder while nothing changes,
// and does nothing before the first theme was resolved. Safe to call from
// any goroutine; the caller then resolves again.
func Refresh() bool {
	refreshMu.Lock()
	defer refreshMu.Unlock()
	folderMu.Lock()
	was := current
	folderMu.Unlock()
	if was == nil {
		return false
	}
	if _, stamp := list(was.dir); stamp == was.stamp {
		return false
	}
	now := readFolder(was.dir, was)
	folderMu.Lock()
	defer folderMu.Unlock()
	if current != was {
		return false // another folder was read meanwhile
	}
	current = now
	return true
}

type listed struct{ name, stamp string }

// listFolder is the theme files of dir (§8.3: no dot files, no
// subfolders, byte order, at most 200) and the stamp of them all. Links
// are followed, so editing the target of one counts as a change.
func listFolder(dir string) (out []listed, stamp string) {
	if dir == "" {
		return nil, ""
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, ""
	}
	des, _ := os.ReadDir(dir) // sorted by name
	var b strings.Builder
	for _, de := range des {
		n := de.Name()
		if ext := filepath.Ext(n); n[0] == '.' || ext != ".yaml" && ext != ".yml" || de.IsDir() {
			continue
		}
		if len(out) == maxFiles {
			break
		}
		l := listed{name: n, stamp: "?"}
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil {
			if st.IsDir() {
				continue
			}
			l.stamp = fmt.Sprintf("%d:%d:%o", st.ModTime().UnixNano(), st.Size(), st.Mode())
		}
		out = append(out, l)
		fmt.Fprintf(&b, "%s\x00%s\x00", n, l.stamp)
	}
	return out, b.String()
}

// readFolder reads dir, taking the entries of prev that did not change. A
// file that stopped being a theme keeps the last version that was one.
func readFolder(dir string, prev *folder) *folder {
	old := map[string]*fileEntry{}
	if prev != nil {
		for _, e := range prev.entries {
			old[e.name] = e
		}
	}
	found, stamp := list(dir)
	f := &folder{dir: dir, stamp: stamp}
	for _, l := range found {
		was := old[l.name]
		if was != nil && was.stamp == l.stamp {
			f.entries = append(f.entries, was)
			continue
		}
		data, err := ReadFile(filepath.Join(dir, l.name))
		e := newEntry(l.name, l.stamp, data, err)
		if was != nil && e.load() == nil {
			if t := was.load(); t != nil {
				e = &fileEntry{name: l.name, stamp: l.stamp, file: was.file, errs: e.errs, warns: e.warns, kept: true, theme: t}
			}
		}
		f.entries = append(f.entries, e)
	}
	return f
}

// find is the file that gives the theme id: the last one in byte order
// that works (§8.1).
func (f *folder) find(id string) *fileEntry {
	for i := len(f.entries) - 1; i >= 0; i-- {
		if e := f.entries[i]; e.file != nil && e.file.ID == id && e.load() != nil {
			return e
		}
	}
	return nil
}

var errNotRegular = errors.New("not a regular file")

// ReadFile reads a theme file: a regular file, up to one byte over the
// limit so that the parser can refuse it (§8.3). A pipe or a device never
// blocks the caller.
func ReadFile(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errNotRegular
	}
	f, err := os.OpenFile(path, os.O_RDONLY|openFlags, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// again on the descriptor: the name may point elsewhere by now
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		return nil, errNotRegular
	}
	return io.ReadAll(io.LimitReader(f, themes.MaxBytes+1))
}

// FileState is one file of the folder, for `lumi theme list` and the
// settings screen.
type FileState struct {
	File string
	ID   string // "" when the file never gave a theme
	Name string
	Dark bool
	// Shadowed names the file with the same id that is used instead.
	Shadowed string
	Errors   []Diag
	Warnings []Diag
	Legacy   bool
}

// state is the file as the lists show it, without its place among others.
func (e *fileEntry) state() FileState {
	t := e.load() // first: it completes errs and warns
	s := FileState{File: e.name, Errors: e.errs, Warnings: e.warns}
	if t != nil {
		s.ID, s.Name, s.Dark, s.Legacy = e.file.ID, e.file.Name, e.file.Appearance == "dark", e.file.Legacy
		if e.file.Appearance == "" {
			s.Dark = t.IsDark
		}
	}
	return s
}

// Files is every file of the folder, in byte order.
func Files() []FileState {
	f := files()
	var out []FileState
	for _, e := range f.entries {
		s := e.state()
		if s.ID != "" {
			if u := f.find(s.ID); u != e {
				s.Shadowed = u.name
			}
		}
		out = append(out, s)
	}
	return out
}

// Check reads any file as a theme file.
func Check(path string) FileState {
	data, err := ReadFile(path)
	return newEntry(filepath.Base(path), "", data, err).state()
}
