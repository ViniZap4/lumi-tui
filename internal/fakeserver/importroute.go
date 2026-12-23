package fakeserver

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
)

var idLine = regexp.MustCompile(`(?m)^id:\s*"?([^"\s]+)"?\s*(?:#.*)?$`)

// ImportedPaths lists the paths POST .../import created, in order.
func (s *Server) ImportedPaths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.imported...)
}

// importRoute is a minimal POST /api/vaults/:v/import: a new id (the
// frontmatter id, else the path slug) is created, identical text is
// "exists", anything else is a keep_both copy at "<stem> (importado).md".
func (s *Server) importRoute(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Job    string `json:"job"`
		DryRun bool   `json:"dry_run"`
		Notes  []struct {
			Key, Path, Content string
		} `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid_body"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	results := []map[string]any{}
	for _, e := range req.Notes {
		front, body := "", e.Content
		if strings.HasPrefix(e.Content, "---\n") {
			if i := strings.Index(e.Content[4:], "\n---\n"); i >= 0 {
				front, body = e.Content[4:4+i], e.Content[4+i+5:]
			}
		}
		id := ""
		if m := idLine.FindStringSubmatch(front); m != nil {
			id = m[1]
		}
		if id == "" {
			id = strings.NewReplacer("/", "-", ".md", "", " ", "-").Replace(strings.ToLower(e.Path))
		}
		if s.Retired[id] {
			results = append(results, map[string]any{"key": e.Key, "path": e.Path, "status": "invalid", "error": "id_retired"})
			continue
		}
		if other := s.TakenIDs[id]; other != "" {
			id = other
		}
		path, status, ext := e.Path, "created", ".md"
		if strings.HasSuffix(e.Path, ".canvas") {
			ext = ".canvas"
		}
		if cur, ok := s.notes[id]; ok {
			if strings.TrimSpace(cur.Text) == strings.TrimSpace(body) {
				status = "exists"
			} else {
				id += "-importado"
				path = strings.TrimSuffix(e.Path, ext) + " (importado)" + ext
			}
		}
		res := map[string]any{"key": e.Key, "note_id": id, "path": path, "status": status}
		if status == "created" && !req.DryRun {
			s.head++
			n := &Note{ID: id, Path: path, Title: id, Text: body, Seq: s.head}
			n.Epoch, n.client = s.newEpochLocked()
			s.notes[id] = n
			s.order = append(s.order, id)
			s.stateLocked(n)
			s.imported = append(s.imported, path)
			res["epoch"] = n.Epoch
		}
		results = append(results, res)
	}
	writeJSON(w, 200, map[string]any{"job": req.Job, "dry_run": req.DryRun, "vault_head": s.head, "results": results})
}
