package main

// Typed properties (docs/SPEC-PROPRIEDADES.md): what the issue panel's
// editors read from a book. A local book keeps its schema in
// <root>/.lumi/book.yaml (`properties:`); a bound book serves it in
// GET /api/vaults/:vault/settings, with its members for person
// suggestions in GET /api/vaults/:vault/members.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"

	"gopkg.in/yaml.v3"
)

// localPropertiesSchema reads book.yaml `properties:` (nil when absent or
// unreadable; entries the resolver does not understand are ignored there).
func localPropertiesSchema(root string) map[string]any {
	if root == "" {
		return nil
	}
	b, err := os.ReadFile(bookYAMLPath(root))
	if err != nil {
		return nil
	}
	var y struct {
		Properties map[string]any `yaml:"properties"`
	}
	if yaml.Unmarshal(b, &y) != nil {
		return nil
	}
	return y.Properties
}

// homePropsInfo is ui.PropsInfo: the book's property schema and its
// members' usernames (nil when unknown or unreachable).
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
			schema = v.Properties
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
			for _, m := range v.Members {
				if m.Username != "" {
					members = append(members, m.Username)
				}
			}
		}
	}
	return schema, members
}
