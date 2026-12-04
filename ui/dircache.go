package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vinizap/lumi/tui-client/filesystem"
)

// viewCache holds what drawing the explorer would otherwise recompute
// on every frame: the parent column's listing, the folder preview's
// listing and the duplicate-title marks of the current list. Shared by
// Model copies (pointer), like the prose cache. View never lists a
// folder twice: a listing is trusted for dirFresh, then revalidated
// with one stat of the folder (its mtime moves on add, remove and
// rename); reset drops everything when the app reloads a listing.
type viewCache struct {
	mu   sync.Mutex
	dirs map[string]*dirSnap

	// dupTitles memo for one items slice (identity + length).
	dupFirst *Item
	dupLen   int
	dupOut   map[int]bool
}

// dirFresh is how long a listing is reused without a stat.
const dirFresh = time.Second

type dirSnap struct {
	mod     time.Time
	checked time.Time
	items   []Item // full listing (parent column)
	// folder preview: sub-folder names and note paths, titles read
	// lazily for the rows on screen only.
	light  bool
	sub    []string
	notes  []string
	titles map[string]string
}

func newViewCache() *viewCache { return &viewCache{dirs: map[string]*dirSnap{}} }

// reset forgets every listing (a reload, a save, a file operation).
func (c *viewCache) reset() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.dirs = map[string]*dirSnap{}
	c.dupFirst, c.dupLen, c.dupOut = nil, 0, nil
	c.mu.Unlock()
}

// snap returns the cached snapshot for key when it is still valid.
func (c *viewCache) snap(key, dir string) *dirSnap {
	s := c.dirs[key]
	if s == nil {
		return nil
	}
	now := time.Now()
	if now.Sub(s.checked) < dirFresh {
		return s
	}
	st, err := os.Stat(dir)
	if err != nil || !st.ModTime().Equal(s.mod) {
		delete(c.dirs, key)
		return nil
	}
	s.checked = now
	return s
}

func dirMod(dir string) time.Time {
	if st, err := os.Stat(dir); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}

// list is listDir(dir, hidden), cached.
func (c *viewCache) list(dir string, hidden bool) []Item {
	if c == nil {
		return listDir(dir, hidden)
	}
	key := "L\x00" + dir
	if hidden {
		key += "\x00h"
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.snap(key, dir); s != nil {
		return s.items
	}
	mod := dirMod(dir)
	items := listDir(dir, hidden)
	c.dirs[key] = &dirSnap{mod: mod, checked: time.Now(), items: items}
	return items
}

// folderPeek is a folder's sub-folders and note files (sorted by name,
// no dot entries) without reading any note.
func (c *viewCache) folderPeek(dir string) (sub, notes []string) {
	if c == nil {
		return peekDir(dir)
	}
	key := "P\x00" + dir
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.snap(key, dir); s != nil {
		return s.sub, s.notes
	}
	mod := dirMod(dir)
	sub, notes = peekDir(dir)
	c.dirs[key] = &dirSnap{mod: mod, checked: time.Now(), light: true, sub: sub, notes: notes, titles: map[string]string{}}
	return sub, notes
}

// noteTitle is a peeked note's title, read once.
func (c *viewCache) noteTitle(dir, path string) string {
	if c == nil {
		return readTitle(path)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.dirs["P\x00"+dir]; s != nil {
		if t, ok := s.titles[path]; ok {
			return t
		}
		t := readTitle(path)
		s.titles[path] = t
		return t
	}
	return readTitle(path)
}

func readTitle(path string) string {
	if n, _ := filesystem.ReadNote(path); n != nil {
		return n.Title
	}
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func peekDir(dir string) (sub, notes []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() {
			sub = append(sub, name)
		} else if strings.HasSuffix(name, ".md") {
			notes = append(notes, filepath.Join(dir, name))
		}
	}
	return sub, notes
}

// dups is dupTitles(items), computed once per items slice.
func (c *viewCache) dups(items []Item) map[int]bool {
	if c == nil || len(items) == 0 {
		return dupTitles(items)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dupFirst == &items[0] && c.dupLen == len(items) && c.dupOut != nil {
		return c.dupOut
	}
	c.dupFirst, c.dupLen, c.dupOut = &items[0], len(items), dupTitles(items)
	return c.dupOut
}
