package main

// Typed properties (docs/SPEC-PROPRIEDADES.md): what the issue panel's
// editors read from a book. A local book keeps its schema in
// <root>/.lumi/book.yaml (`properties:`); a bound book serves it in
// GET /api/vaults/:vault/settings, with its members for person
// suggestions in GET /api/vaults/:vault/members.

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"

	"gopkg.in/yaml.v3"
)

// localPropertiesSchema reads book.yaml `properties:`: an empty map when
// the book has none (or no book.yaml), nil when it cannot be read (the
// view keeps what it had). Entries the resolver does not understand are
// ignored there.
func localPropertiesSchema(root string) map[string]any {
	if root == "" {
		return map[string]any{}
	}
	b, err := os.ReadFile(bookYAMLPath(root))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}
	}
	if err != nil {
		return nil
	}
	var y struct {
		Properties map[string]any `yaml:"properties"`
	}
	if yaml.Unmarshal(b, &y) != nil {
		return nil
	}
	return orEmpty(y.Properties)
}

// orEmpty is a read schema, never nil (nil means "could not read").
func orEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// homePropsInfo is ui.PropsInfo: the book's property schema and its
// members' usernames; nil when unreachable (ui.PropsInfo keeps the
// previous value then), empty when known to be empty.
func homePropsInfo(bookID, root string) (map[string]any, []string) {
	t, err := itemTarget(bookID, root, "", "")
	if err != nil {
		return localPropertiesSchema(root), nil
	}
	if !t.remote() {
		return localPropertiesSchema(t.root), nil
	}
	s, cerr := bookSession(t.book, "", nil)
	if cerr != nil {
		return nil, nil
	}
	vault := "/api/vaults/" + url.PathEscape(t.book.VaultID)
	var schema map[string]any
	if status, _, data, cerr := s.do(http.MethodGet, vault+"/settings", nil); cerr == nil && status == http.StatusOK {
		var v struct {
			Properties map[string]any `json:"properties"`
		}
		if json.Unmarshal(data, &v) == nil {
			schema = orEmpty(v.Properties)
		}
	}
	var members []string
	if status, _, data, cerr := s.do(http.MethodGet, vault+"/members", nil); cerr == nil && status == http.StatusOK {
		var v struct {
			Members []struct {
				Username string `json:"username"`
			} `json:"members"`
		}
		if json.Unmarshal(data, &v) == nil {
			members = []string{}
			for _, m := range v.Members {
				if m.Username != "" {
					members = append(members, m.Username)
				}
			}
		}
	}
	return schema, members
}
