// Package recents keeps the notes opened on this device across every
// book, for Início's "Recentes" (HOME.md, owner 2026-12-03).
//
// The record lives in the user's config dir next to last-notes.json
// (~/.config/lumi/state/recents.json, 0600). It is per device, never
// synced and never written into a book folder (LGPD: local only), and a
// sign-out drops the entries of that account's books.
package recents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

// Max is how many notes the record keeps (Início's per-book filter
// needs more history than the 12 it lists at once).
const Max = 60

// Show is how many notes Início lists (all books, or one book).
const Show = 12

// Entry is one opened note.
type Entry struct {
	BookID string `json:"book_id,omitempty"` // books.yaml id ("" for a loose folder)
	Book   string `json:"book,omitempty"`    // book name when it was opened
	Root   string `json:"root"`              // the book's absolute folder
	Path   string `json:"path"`              // note path inside the book, slash-separated
	Title  string `json:"title,omitempty"`
	// Account is "username@host" for a bound book ("" for local).
	Account string    `json:"account,omitempty"`
	At      time.Time `json:"at"`
}

// Abs is the note's absolute path.
func (e Entry) Abs() string { return filepath.Join(e.Root, filepath.FromSlash(e.Path)) }

type file struct {
	Notes []Entry `json:"notes"`
}

// FileFn is where the record lives ("" disables it). Tests override it.
var FileFn = func() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".config", "lumi", "state", "recents.json")
}

// Load returns the recent notes, newest first (at most Max; Início
// shows Show of them).
func Load() []Entry {
	f := FileFn()
	if f == "" {
		return nil
	}
	data, err := os.ReadFile(f)
	if err != nil {
		return nil
	}
	var r file
	if json.Unmarshal(data, &r) != nil {
		return nil
	}
	sort.SliceStable(r.Notes, func(i, j int) bool { return r.Notes[i].At.After(r.Notes[j].At) })
	if len(r.Notes) > Max {
		r.Notes = r.Notes[:Max]
	}
	return r.Notes
}

func save(list []Entry) error {
	f := FileFn()
	if f == "" {
		return nil
	}
	if len(list) > Max {
		list = list[:Max]
	}
	data, err := json.MarshalIndent(file{Notes: list}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f), ".recents-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	tmp.Close()
	_ = os.Chmod(tmp.Name(), 0o600)
	return os.Rename(tmp.Name(), f)
}

// Opened moves e to the front (the same note is never listed twice).
func Opened(e Entry) error {
	if e.Root == "" || e.Path == "" {
		return nil
	}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	list := Load()
	out := []Entry{e}
	for _, x := range list {
		if filepath.Clean(x.Root) == filepath.Clean(e.Root) && x.Path == e.Path {
			continue
		}
		out = append(out, x)
	}
	return save(out)
}

// Forget drops one note (deleted, or gone from disk).
func Forget(root, path string) error {
	return filter(func(x Entry) bool { return filepath.Clean(x.Root) == filepath.Clean(root) && x.Path == path })
}

// ClearAccount drops every note of a signed-out account's books (key is
// "username@host", the Account of its entries).
func ClearAccount(key string) error {
	if key == "" {
		return nil
	}
	return filter(func(x Entry) bool { return x.Account == key })
}

func filter(drop func(Entry) bool) error {
	list := Load()
	var out []Entry
	for _, x := range list {
		if !drop(x) {
			out = append(out, x)
		}
	}
	if len(out) == len(list) {
		return nil
	}
	return save(out)
}

// Of is the entries of one book (by id, else by folder), newest first,
// at most limit (0: no limit).
func Of(list []Entry, bookID, root string, limit int) []Entry {
	var out []Entry
	for _, e := range list {
		if (bookID != "" && e.BookID == bookID) || (root != "" && filepath.Clean(e.Root) == filepath.Clean(root)) {
			out = append(out, e)
			if limit > 0 && len(out) == limit {
				break
			}
		}
	}
	return out
}

// Relative is a pt-BR relative time ("agora", "há 5 min", "há 2 h",
// "ontem", "há 3 dias", else "2 dez").
func Relative(at, now time.Time) string {
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return "agora"
	case d < time.Hour:
		return "há " + itoa(int(d.Minutes())) + " min"
	case d < 24*time.Hour && at.Day() == now.Day():
		return "há " + itoa(int(d.Hours())) + " h"
	}
	y1, m1, d1 := at.Date()
	y2, m2, d2 := now.Date()
	days := int(time.Date(y2, m2, d2, 0, 0, 0, 0, time.UTC).Sub(time.Date(y1, m1, d1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	switch {
	case days <= 1:
		return "ontem"
	case days < 7:
		return "há " + itoa(days) + " dias"
	}
	return itoa(at.Day()) + " " + monthsShort[at.Month()-1]
}

var monthsShort = []string{"jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"}

func itoa(n int) string { return strconv.Itoa(n) }
