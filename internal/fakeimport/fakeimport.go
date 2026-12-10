// Package fakeimport is an in-memory lumi server for the link-upload tests
// (httptest): /api/info, vault list/create, members, POST .../import with
// the real statuses (created/exists/conflict/updated/invalid/skipped),
// id and path conflicts, on_conflict policies, per-key idempotency and dry
// runs, plus the snapshot/content/files routes the post-link steps read.
package fakeimport

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Note is one server note; Raw is the file text verbatim.
type Note struct {
	ID, Path, Raw, Body string
	Epoch               string
}

// Server is the fake.
type Server struct {
	*httptest.Server
	MaxFileMB int

	mu       sync.Mutex
	Vault    string // the one vault id once created (or preset by AddVault)
	Name     string
	CanEdit  bool
	notes    map[string]*Note
	order    []string
	keys     map[string]string // key -> note id (idempotency)
	files    map[string][]byte
	Log      []string   // "METHOD path" of every request, in order
	Batches  [][]string // paths of every non-dry import batch
	epochSeq int
	writes   int

	// Settings is the last PATCH .../settings body (nil = never patched).
	Settings map[string]any

	// FailImport makes the next import calls answer these statuses first.
	FailImport []int
	// Unauthorized makes every call answer 401 when set.
	Unauthorized bool
}

// New starts the fake with no vault; POST /api/vaults creates one.
func New() *Server {
	s := &Server{MaxFileMB: 25, CanEdit: true, notes: map[string]*Note{}, keys: map[string]string{}, files: map[string][]byte{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// AddVault presets an existing vault (a merge target).
func (s *Server) AddVault(id, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Vault, s.Name = id, name
}

// AddNote seeds a server note from a raw file text.
func (s *Server) AddNote(path, raw string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, body := parse(path, raw)
	s.putLocked(id, path, raw, body)
}

func (s *Server) putLocked(id, path, raw, body string) *Note {
	s.epochSeq++
	n := &Note{ID: id, Path: path, Raw: raw, Body: body, Epoch: "ep" + strconv.Itoa(s.epochSeq)}
	if _, ok := s.notes[id]; !ok {
		s.order = append(s.order, id)
	}
	s.notes[id] = n
	return n
}

// Note returns the server note with id (nil when absent).
func (s *Server) Note(id string) *Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := s.notes[id]; n != nil {
		c := *n
		return &c
	}
	return nil
}

// ByPath returns the server note at path.
func (s *Server) ByPath(p string) *Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range s.notes {
		if n.Path == p {
			c := *n
			return &c
		}
	}
	return nil
}

// Paths lists every note path, sorted.
func (s *Server) Paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, n := range s.notes {
		out = append(out, n.Path)
	}
	sort.Strings(out)
	return out
}

// File returns an uploaded attachment.
func (s *Server) File(p string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.files[p]
	return b, ok
}

// Requests returns a copy of the request log.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.Log...)
}

// Writes counts requests that changed server state (vault create, file
// upload, non-dry import); dry runs and reads do not count.
func (s *Server) Writes() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writes
}

var idLine = regexp.MustCompile(`(?m)^id:\s*"?([^"\s]+)"?\s*$`)

func parse(path, raw string) (id, body string) {
	front, body := "", raw
	if strings.HasPrefix(raw, "---\n") {
		if i := strings.Index(raw[4:], "\n---\n"); i >= 0 {
			front, body = raw[4:4+i], raw[4+i+5:]
		}
	}
	if m := idLine.FindStringSubmatch(front); m != nil {
		return m[1], body
	}
	if strings.HasSuffix(path, ".canvas") {
		return path, body
	}
	return strings.NewReplacer("/", "-", " ", "-").Replace(strings.ToLower(strings.TrimSuffix(path, ".md"))), body
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) vaultDTO() map[string]any {
	return map[string]any{"id": s.Vault, "slug": strings.ToLower(strings.ReplaceAll(s.Name, " ", "-")), "name": s.Name,
		"role": "Admin", "can_edit": s.CanEdit}
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.Log = append(s.Log, r.Method+" "+r.URL.Path)
	unauth := s.Unauthorized
	s.mu.Unlock()
	if r.URL.Path == "/api/info" {
		writeJSON(w, 200, map[string]any{"name": "fake", "version": "test", "max_file_mb": s.MaxFileMB})
		return
	}
	if unauth || r.Header.Get("X-Lumi-Token") == "" {
		writeJSON(w, 401, map[string]string{"error": "unauthorized"})
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "api" || parts[1] != "vaults" {
		writeJSON(w, 404, map[string]string{"error": "not_found"})
		return
	}
	if len(parts) == 2 {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.Method == http.MethodPost {
			var req struct{ Name string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			s.writes++
			s.Vault, s.Name = "11111111-2222-4333-8444-555555555555", req.Name
			writeJSON(w, 201, s.vaultDTO())
			return
		}
		vs := []map[string]any{}
		if s.Vault != "" {
			vs = append(vs, s.vaultDTO())
		}
		writeJSON(w, 200, map[string]any{"vaults": vs})
		return
	}
	if parts[2] != s.Vault || len(parts) < 4 {
		writeJSON(w, 404, map[string]string{"error": "not_found"})
		return
	}
	switch {
	case parts[3] == "members":
		writeJSON(w, 200, map[string]any{"members": []map[string]string{{"username": "alice"}, {"username": "bob"}}})
	case parts[3] == "import" && r.Method == http.MethodPost:
		s.importRoute(w, r)
	case parts[3] == "notes" && len(parts) == 6 && parts[5] == "snapshot":
		s.mu.Lock()
		defer s.mu.Unlock()
		n := s.notes[parts[4]]
		if n == nil {
			writeJSON(w, 404, map[string]string{"error": "not_found"})
			return
		}
		writeJSON(w, 200, map[string]any{"id": n.ID, "path": n.Path, "crdt_epoch": n.Epoch, "text": n.Body,
			"vector_clock": "vc-" + n.Epoch, "state": "st-" + sum([]byte(n.Body))[:8]})
	case parts[3] == "notes" && len(parts) == 6 && parts[5] == "content":
		s.mu.Lock()
		defer s.mu.Unlock()
		n := s.notes[parts[4]]
		if n == nil {
			writeJSON(w, 404, map[string]string{"error": "not_found"})
			return
		}
		writeJSON(w, 200, map[string]any{"id": n.ID, "path": n.Path, "body": n.Body, "frontmatter": map[string]any{"id": n.ID}})
	case parts[3] == "settings" && r.Method == http.MethodPatch:
		s.mu.Lock()
		defer s.mu.Unlock()
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, 400, map[string]string{"error": "invalid_body"})
			return
		}
		s.writes++
		s.Settings = body
		writeJSON(w, 200, body)
	case parts[3] == "files":
		s.fileRoute(w, r, parts)
	default:
		writeJSON(w, 404, map[string]string{"error": "not_found"})
	}
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (s *Server) fileRoute(w http.ResponseWriter, r *http.Request, parts []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(parts) == 4 {
		out := []map[string]any{}
		keys := make([]string, 0, len(s.files))
		for k := range s.files {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, map[string]any{"path": k, "size": len(s.files[k]), "sha256": sum(s.files[k])})
		}
		writeJSON(w, 200, out)
		return
	}
	p := strings.Join(parts[4:], "/")
	if r.Method == http.MethodPut {
		if _, ok := s.files[p]; ok && r.Header.Get("If-None-Match") == "*" {
			writeJSON(w, 412, map[string]string{"error": "exists"})
			return
		}
		s.writes++
		b, _ := io.ReadAll(r.Body)
		if len(b) > s.MaxFileMB<<20 {
			writeJSON(w, 413, map[string]string{"error": "too_large"})
			return
		}
		s.files[p] = b
		writeJSON(w, 201, map[string]any{"path": p, "size": len(b), "sha256": sum(b)})
		return
	}
	writeJSON(w, 404, map[string]string{"error": "not_found"})
}

func (s *Server) importRoute(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if len(s.FailImport) > 0 {
		code := s.FailImport[0]
		s.FailImport = s.FailImport[1:]
		s.mu.Unlock()
		w.Header().Set("Retry-After", "1")
		writeJSON(w, code, map[string]string{"error": "busy"})
		return
	}
	s.mu.Unlock()
	var req struct {
		Job        string `json:"job"`
		DryRun     bool   `json:"dry_run"`
		OnConflict string `json:"on_conflict"`
		Notes      []struct {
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
	counts := map[string]int{}
	var batch []string
	for _, e := range req.Notes {
		res := s.entry(req.DryRun, req.OnConflict, e.Key, e.Path, e.Content)
		counts[res["status"].(string)]++
		results = append(results, res)
		if !req.DryRun && (res["status"] == "created" || res["status"] == "updated") {
			batch = append(batch, e.Path)
		}
	}
	if !req.DryRun {
		s.writes++
		s.Batches = append(s.Batches, batch)
	}
	writeJSON(w, 200, map[string]any{"job": req.Job, "dry_run": req.DryRun, "vault_head": len(s.order), "counts": counts, "results": results})
}

func (s *Server) entry(dry bool, policy, key, path, content string) map[string]any {
	if !dry {
		if id, ok := s.keys[key]; ok {
			if n := s.notes[id]; n != nil {
				return map[string]any{"key": key, "note_id": id, "path": n.Path, "status": "exists", "epoch": n.Epoch}
			}
		}
	}
	if strings.Contains(path, "..") || strings.HasPrefix(path, "/") {
		return map[string]any{"key": key, "path": path, "status": "invalid", "error": "invalid_path"}
	}
	id, body := parse(path, content)
	res := map[string]any{"key": key, "note_id": id, "path": path}
	var other *Note
	kind := ""
	if n := s.notes[id]; n != nil {
		other, kind = n, "id"
	} else {
		for _, n := range s.notes {
			if n.Path == path {
				other, kind = n, "path"
			}
		}
	}
	if other != nil && strings.TrimSpace(other.Body) == strings.TrimSpace(body) && other.Path == path {
		res["status"], res["note_id"], res["epoch"] = "exists", other.ID, other.Epoch
		return res
	}
	if other != nil {
		switch policy {
		case "skip":
			res["status"] = "conflict"
			res["conflict"] = map[string]any{"kind": kind, "other_note_id": other.ID, "other_path": other.Path}
			return res
		case "overwrite":
			res["status"], res["note_id"], res["path"], res["epoch"], res["resolution"] = "updated", other.ID, other.Path, other.Epoch, "overwrite"
			if !dry {
				other.Raw, other.Body = content, body
				s.keys[key] = other.ID
			}
			return res
		default: // keep_both
			copyPath := strings.TrimSuffix(path, ".md") + " (importado).md"
			copyID := id + "-importado"
			res["status"], res["note_id"], res["path"], res["resolution"] = "created", copyID, copyPath, "keep_both"
			if !dry {
				n := s.putLocked(copyID, copyPath, content, body)
				s.keys[key] = copyID
				res["epoch"] = n.Epoch
			}
			return res
		}
	}
	res["status"] = "created"
	if !dry {
		n := s.putLocked(id, path, content, body)
		s.keys[key] = id
		res["epoch"] = n.Epoch
	}
	return res
}
