// Package folderstyle reads and writes a book's folder styles
// (docs/SPEC-CORES-TIPOS.md §7): `explorer.folders` of the book settings.
// Local books keep them in <book>/.lumi/book.yaml (edited in place: only
// the explorer.folders node changes); bound books on the server (PATCH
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
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/vinizap/lumi/tui-client/account"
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

// Follow is the §7.4 rewrite of a folder move (to != nil) or delete: the
// entries at from or below it get the new prefix or go. A moved entry
// whose new path already has an entry that did not move is dropped.
// changed is false when no entry was touched.
func Follow(list []Folder, from string, to *string) (out []Folder, changed bool) {
	after := kindstyle.RewriteFolders(list, from, to)
	if to == nil {
		return after, len(after) != len(list)
	}
	stay := map[string]bool{}
	for i := range after {
		if after[i].Path == list[i].Path {
			stay[after[i].Path] = true
		} else {
			changed = true
		}
	}
	if !changed {
		return list, false
	}
	out = make([]Folder, 0, len(after))
	for i, f := range after {
		if f.Path != list[i].Path && stay[f.Path] {
			continue
		}
		out = append(out, f)
	}
	return out, true
}

// ---- local books: <root>/.lumi/book.yaml ----------------------------------

func bookYAML(root string) string { return filepath.Join(root, ".lumi", "book.yaml") }

// ReadLocal is a local book's list with the read rule (§7.1): invalid
// entries are dropped one by one, never an error.
func ReadLocal(root string) []Folder {
	b, err := os.ReadFile(bookYAML(root))
	if err != nil {
		return nil
	}
	var y struct {
		Explorer struct {
			Folders []map[string]any `yaml:"folders"`
		} `yaml:"explorer"`
	}
	if yaml.Unmarshal(b, &y) != nil {
		return nil
	}
	return fromMaps(y.Explorer.Folders)
}

func fromMaps(raw []map[string]any) []Folder {
	var out []Folder
	seen := map[string]bool{}
	for _, e := range raw {
		if kindstyle.ValidateFolderStyles([]map[string]any{e}) != "" {
			continue
		}
		f := Folder{}
		f.Path, _ = e["path"].(string)
		if seen[f.Path] {
			continue
		}
		seen[f.Path] = true
		f.Tone, _ = e["tone"].(string)
		f.Icon, _ = e["icon"].(string)
		if v, ok := e["inherit"].(bool); ok && !v {
			f.Inherit = &v
		}
		out = append(out, f)
	}
	return out
}

// WriteLocal stores the list in <root>/.lumi/book.yaml. Only the
// explorer.folders node changes (every other key and its comments stay);
// an empty list removes it, and `explorer` when nothing else is left.
func WriteLocal(root string, list []Folder) error {
	if msg := Validate(list); msg != "" {
		return errors.Join(ErrInvalid, errors.New(msg))
	}
	p := bookYAML(root)
	var doc yaml.Node
	if b, err := os.ReadFile(p); err == nil {
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		if len(list) == 0 {
			return nil
		}
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return errors.New(".lumi/book.yaml is not a mapping")
	}
	exp := mapValue(top, "explorer")
	if len(list) == 0 {
		if exp == nil {
			return nil
		}
		delKey(exp, "folders")
		if len(exp.Content) == 0 {
			delKey(top, "explorer")
		}
	} else {
		if exp == nil {
			exp = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			top.Content = append(top.Content, str("explorer"), exp)
		}
		seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, f := range list {
			m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle}
			m.Content = append(m.Content, str("path"), str(f.Path))
			if f.Tone != "" {
				m.Content = append(m.Content, str("tone"), str(f.Tone))
			}
			if f.Icon != "" {
				m.Content = append(m.Content, str("icon"), str(f.Icon))
			}
			if f.Inherit != nil && !*f.Inherit {
				m.Content = append(m.Content, str("inherit"), &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "false"})
			}
			seq.Content = append(seq.Content, m)
		}
		setKey(exp, "folders", seq)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	_ = enc.Close()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// FollowLocal applies Follow to a local book (folder renamed or deleted
// in the explorer). Best effort for the caller: the move already happened.
func FollowLocal(root, from string, to *string) error {
	list := ReadLocal(root)
	out, changed := Follow(list, from, to)
	if !changed {
		return nil
	}
	return WriteLocal(root, out)
}

func str(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }

func mapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			if m.Content[i+1].Kind != yaml.MappingNode {
				m.Content[i+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			}
			return m.Content[i+1]
		}
	}
	return nil
}

func setKey(m *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = v
			return
		}
	}
	m.Content = append(m.Content, str(key), v)
}

func delKey(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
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
	var raw []map[string]any
	if json.Unmarshal(b, &raw) != nil {
		return nil, false
	}
	return fromMaps(raw), true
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

// Client is the server side (account.Client).
type Client interface {
	GetFolderStyles(ctx context.Context, vaultID string) ([]account.FolderStyleEntry, error)
	SetFolderStyles(ctx context.Context, vaultID string, folders []account.FolderStyleEntry) ([]account.FolderStyleEntry, error)
}

func toWire(list []Folder) []account.FolderStyleEntry {
	out := make([]account.FolderStyleEntry, len(list))
	for i, f := range list {
		out[i] = account.FolderStyleEntry{Path: f.Path, Tone: f.Tone, Icon: f.Icon, Inherit: f.Inherit}
	}
	return out
}

func fromWire(list []account.FolderStyleEntry) []Folder {
	raw := make([]map[string]any, len(list))
	for i, f := range list {
		raw[i] = Maps([]Folder{{Path: f.Path, Tone: f.Tone, Icon: f.Icon, Inherit: f.Inherit}})[0]
	}
	return fromMaps(raw)
}

// Refresh fetches a bound book's list and caches it.
func Refresh(ctx context.Context, c Client, bookID, vaultID string) ([]Folder, error) {
	got, err := c.GetFolderStyles(ctx, vaultID)
	if err != nil {
		return nil, err
	}
	list := fromWire(got)
	_ = SaveCache(bookID, list)
	return list, nil
}

// Put stores a bound book's whole list on the server (vault.manage) and
// caches what the server kept.
func Put(ctx context.Context, c Client, bookID, vaultID string, list []Folder) ([]Folder, error) {
	got, err := c.SetFolderStyles(ctx, vaultID, toWire(list))
	if err != nil {
		return nil, err
	}
	out := fromWire(got)
	_ = SaveCache(bookID, out)
	return out, nil
}

// Forbidden reports a server refusal for lack of vault.manage.
func Forbidden(err error) bool {
	var ae *account.APIError
	return errors.As(err, &ae) && ae.Status == 403
}
