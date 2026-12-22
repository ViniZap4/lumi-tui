// Package folderstyle reads and writes a book's folder styles
// (docs/SPEC-CORES-TIPOS.md §7): `explorer.folders` of the book settings.
// Local books keep them in <book>/.lumi/book.yaml (package bookyaml: only
// the lines of the entry change); bound books on the server (PATCH
// /api/vaults/:vault/settings, vault.manage), cached per book in the user
// cache dir so the explorer paints them offline. Validation and the
// inheritance rule are the kindstyle port held to the spec vectors.
package folderstyle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/bookyaml"
	"github.com/vinizap/lumi/tui-client/kindstyle"
)

// Folder is one entry (kindstyle.Folder).
type Folder = kindstyle.Folder

// Change edits one folder's entry. Tone "" clears the tone, Icon "" or
// "folder" clears the icon, Inherit false stops the tone at this folder
// (true is the default, not stored). Clear removes the entry.
type Change struct {
	Tone    *string
	Icon    *string
	Inherit *bool
	Clear   bool
}

// ErrInvalid wraps a validation message of ValidateFolderStyles.
var ErrInvalid = errors.New("explorer.folders")

// Maps is the list as the raw maps the validator and the wire take.
func Maps(list []Folder) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, f := range list {
		m := map[string]any{"path": f.Path}
		if f.Tone != "" {
			m["tone"] = f.Tone
		}
		if f.Icon != "" {
			m["icon"] = f.Icon
		}
		if f.Inherit != nil {
			m["inherit"] = *f.Inherit
		}
		out = append(out, m)
	}
	return out
}

// Validate is kindstyle.ValidateFolderStyles over the list ("" = valid).
func Validate(list []Folder) string { return kindstyle.ValidateFolderStyles(Maps(list)) }

// Find is the entry of path, if any.
func Find(list []Folder, path string) (Folder, bool) {
	for _, f := range list {
		if f.Path == path {
			return f, true
		}
	}
	return Folder{}, false
}

// Apply returns list with path's entry changed (added when new, removed
// when left without a tone and an icon). The result is validated.
func Apply(list []Folder, path string, ch Change) ([]Folder, error) {
	path = strings.Trim(path, "/")
	out := make([]Folder, 0, len(list)+1)
	cur, idx := Folder{Path: path}, -1
	for i, f := range list {
		if f.Path == path {
			cur, idx = f, i
		}
		out = append(out, f)
	}
	if !ch.Clear {
		if ch.Tone != nil {
			cur.Tone = *ch.Tone
		}
		if ch.Icon != nil {
			cur.Icon = *ch.Icon
			if cur.Icon == "folder" {
				cur.Icon = ""
			}
		}
		if ch.Inherit != nil {
			cur.Inherit = nil
			if !*ch.Inherit {
				off := false
				cur.Inherit = &off
			}
		}
	}
	keep := !ch.Clear && (cur.Tone != "" || cur.Icon != "")
	switch {
	case idx >= 0 && keep:
		out[idx] = cur
	case idx >= 0:
		out = append(out[:idx], out[idx+1:]...)
	case keep:
		out = append(out, cur)
	}
	if msg := Validate(out); msg != "" {
		return list, errors.Join(ErrInvalid, errors.New(msg))
	}
	return out, nil
}

// ---- local books: <root>/.lumi/book.yaml ----------------------------------

// ReadLocal is a local book's list with the read rule (§7.1): invalid
// entries are dropped one by one, never an error.
func ReadLocal(root string) []Folder {
	b, err := os.ReadFile(bookyaml.Path(root))
	if err != nil {
		return nil
	}
	var y struct {
		Explorer struct {
			Folders []any `yaml:"folders"`
		} `yaml:"explorer"`
	}
	if yaml.Unmarshal(b, &y) != nil {
		return nil
	}
	return FromRaw(y.Explorer.Folders)
}

func valid(e any) bool {
	m, ok := e.(map[string]any)
	return ok && kindstyle.ValidateFolderStyles([]map[string]any{m}) == ""
}

func folderOf(e any) Folder {
	m, _ := e.(map[string]any)
	f := Folder{}
	f.Path, _ = m["path"].(string)
	f.Tone, _ = m["tone"].(string)
	f.Icon, _ = m["icon"].(string)
	if v, ok := m["inherit"].(bool); ok && !v {
		f.Inherit = &v
	}
	return f
}

// FromRaw is the list as shown (§7.1): entries this version does not
// understand are left out here, and only here. What is stored keeps them.
func FromRaw(raw []any) []Folder {
	var out []Folder
	seen := map[string]bool{}
	for _, e := range raw {
		f := folderOf(e)
		if !valid(e) || seen[f.Path] {
			continue
		}
		seen[f.Path] = true
		out = append(out, f)
	}
	return out
}

// pathOf is the entry's path in NFC, the form the setting has (§7.1): file
// systems and other tools may give the same name in another one.
func pathOf(e any) string { return norm.NFC.String(folderOf(e).Path) }

// FindRaw is path's entry in the list as stored, also when it holds
// something this version does not know.
func FindRaw(raw []any, path string) (Folder, bool) {
	if i := indexOf(raw, path); i >= 0 {
		return folderOf(raw[i]), true
	}
	return Folder{}, false
}

// indexOf is the entry that counts for path: the first valid one, else
// the first.
func indexOf(raw []any, path string) int {
	path = norm.NFC.String(path)
	first := -1
	for i, e := range raw {
		if path == "" || pathOf(e) != path {
			continue
		}
		if valid(e) {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}

func invalid(msg string) error { return errors.Join(ErrInvalid, errors.New(msg)) }

// changeEdits is what ch does to the stored list: one entry changes, is
// added or goes, and only in the keys ch names.
func changeEdits(raw []any, path string, ch Change) (edits []bookyaml.Edit, add [][]bookyaml.KV, err error) {
	path = norm.NFC.String(strings.Trim(path, "/"))
	if ch.Clear {
		for i, e := range raw {
			if path != "" && pathOf(e) == path {
				edits = append(edits, bookyaml.Edit{Index: i, Remove: true})
			}
		}
		return edits, nil, nil
	}
	// only what ch brings is checked: the rest may be from a newer version
	probe := Folder{Path: path, Tone: "ink"}
	if ch.Tone != nil && *ch.Tone != "" {
		probe.Tone = *ch.Tone
	}
	if ch.Icon != nil {
		probe.Icon = *ch.Icon
	}
	if msg := Validate([]Folder{probe}); msg != "" {
		return nil, nil, invalid(msg)
	}
	at := indexOf(raw, path)
	cur := map[string]any{}
	if at >= 0 {
		cur = raw[at].(map[string]any)
	}
	var set []bookyaml.KV
	put := func(k string, v any) {
		if old, has := cur[k]; v == nil && has || v != nil && !reflect.DeepEqual(old, v) {
			set = append(set, bookyaml.KV{K: k, V: v})
		}
	}
	text := func(k string, v *string, none string) {
		switch {
		case v == nil:
		case *v == "" || *v == none:
			put(k, nil)
		default:
			put(k, *v)
		}
	}
	text("tone", ch.Tone, "")
	text("icon", ch.Icon, "folder")
	if ch.Inherit != nil {
		if *ch.Inherit {
			put("inherit", nil)
		} else {
			put("inherit", false)
		}
	}
	if len(set) == 0 {
		return nil, nil, nil
	}
	if at >= 0 {
		one := []bookyaml.Edit{{Index: at, Set: set}}
		for k := range bookyaml.Apply(raw, one, nil)[at].(map[string]any) {
			if k != "path" && k != "inherit" { // a tone, an icon or something unknown
				return one, nil, nil
			}
		}
		return []bookyaml.Edit{{Index: at, Remove: true}}, nil, nil
	}
	if set[0].K == "inherit" {
		return nil, nil, nil // no tone and no icon: nothing to store
	}
	size := len(path) + 32
	for _, e := range raw {
		size += len(pathOf(e)) + 32
	}
	switch { // the limits of ValidateFolderStyles
	case len(raw) >= 500:
		return nil, nil, invalid("too many entries")
	case size > 64<<10:
		return nil, nil, invalid("too large")
	}
	return nil, [][]bookyaml.KV{append([]bookyaml.KV{{K: "path", V: path}}, set...)}, nil
}

// ChangeRaw is the stored list with path's entry changed; every other
// entry is the one that was there.
func ChangeRaw(raw []any, path string, ch Change) ([]any, error) {
	edits, add, err := changeEdits(raw, path, ch)
	if err != nil {
		return nil, err
	}
	return bookyaml.Apply(raw, edits, add), nil
}

// ChangeLocal changes path's entry in the list <root>/.lumi/book.yaml
// holds now, and returns the list stored. wait is for another program that
// is writing it (bookyaml.WaitUI, WaitCommand).
func ChangeLocal(root, path string, wait time.Duration, ch Change) ([]any, error) {
	return bookyaml.EditList(root, "explorer", "folders", wait, func(raw []any) ([]bookyaml.Edit, [][]bookyaml.KV, error) {
		return changeEdits(raw, path, ch)
	})
}

// followEdits is the §7.4 rewrite of a folder move (to != nil) or delete:
// the entries at from or below it get the new prefix or go, also those
// this version does not understand. A moved entry whose new path already
// has an entry that did not move is dropped.
func followEdits(raw []any, from string, to *string) (edits []bookyaml.Edit) {
	from = norm.NFC.String(from)
	if to != nil {
		n := norm.NFC.String(*to)
		to = &n
	}
	stay := map[string]bool{}
	hit := map[int]string{}
	for i, e := range raw {
		p := pathOf(e)
		if rest, ok := strings.CutPrefix(p, from); ok && (rest == "" || rest[0] == '/') && from != "" {
			hit[i] = rest
		} else {
			stay[p] = true
		}
	}
	for i := range raw {
		rest, ok := hit[i]
		switch {
		case !ok || to != nil && *to == from:
		case to == nil || stay[*to+rest]:
			edits = append(edits, bookyaml.Edit{Index: i, Remove: true})
		default:
			edits = append(edits, bookyaml.Edit{Index: i, Set: []bookyaml.KV{{K: "path", V: *to + rest}}})
		}
	}
	return edits
}

// FollowLocal rewrites a local book's entries after its folder from was
// renamed or deleted. The move already happened: an error only means that
// the styles did not follow.
func FollowLocal(root, from string, wait time.Duration, to *string) error {
	_, err := bookyaml.EditList(root, "explorer", "folders", wait, func(raw []any) ([]bookyaml.Edit, [][]bookyaml.KV, error) {
		return followEdits(raw, from, to), nil, nil
	})
	return err
}

// ---- bound books: the server, cached --------------------------------------

func cachePath(bookID string) (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "lumi", "books", bookID+".folders.json"), nil
}

// Cached is the last list the server gave for a bound book.
func Cached(bookID string) ([]Folder, bool) {
	if bookID == "" {
		return nil, false
	}
	p, err := cachePath(bookID)
	if err != nil {
		return nil, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var raw []any
	if json.Unmarshal(b, &raw) != nil {
		return nil, false
	}
	return FromRaw(raw), true
}

// SaveCache stores a bound book's list (0600: folder names are private).
func SaveCache(bookID string, list []Folder) error {
	if bookID == "" {
		return nil
	}
	p, err := cachePath(bookID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(Maps(list))
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Client is the server side (account.Client). Entries travel as the server
// wrote them, so that a change here does not lose what is new to lumi.
type Client interface {
	GetFolderStyles(ctx context.Context, vaultID string) ([]json.RawMessage, error)
	SetFolderStyles(ctx context.Context, vaultID string, folders []any) ([]json.RawMessage, error)
}

func decode(list []json.RawMessage) ([]any, error) {
	out := make([]any, len(list))
	for i, e := range list {
		dec := json.NewDecoder(bytes.NewReader(e))
		dec.UseNumber()
		if err := dec.Decode(&out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Refresh fetches a bound book's list and caches it.
func Refresh(ctx context.Context, c Client, bookID, vaultID string) ([]Folder, error) {
	got, err := c.GetFolderStyles(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	return keep(bookID, got)
}

func keep(bookID string, got []json.RawMessage) ([]Folder, error) {
	raw, err := decode(got)
	if err != nil {
		return nil, err
	}
	list := FromRaw(raw)
	_ = SaveCache(bookID, list)
	return list, nil
}

var boundMu sync.Mutex // two changes here never read the same list

// ChangeBound changes path's entry in the list the server has now
// (vault.manage) and caches what it kept. The server only takes whole
// lists, so it is read right before.
func ChangeBound(ctx context.Context, c Client, bookID, vaultID, path string, ch Change) ([]Folder, error) {
	boundMu.Lock()
	defer boundMu.Unlock()
	got, err := c.GetFolderStyles(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	raw, err := decode(got)
	if err != nil {
		return nil, err
	}
	if raw, err = ChangeRaw(raw, path, ch); err != nil {
		return nil, err
	}
	if got, err = c.SetFolderStyles(ctx, vaultID, raw); err != nil {
		return nil, err
	}
	return keep(bookID, got)
}

// Forbidden reports a server refusal for lack of vault.manage.
func Forbidden(err error) bool {
	var ae *account.APIError
	return errors.As(err, &ae) && ae.Status == 403
}
