package fakeserver

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"sort"
	"strings"
)

// Attachments (SPEC.md "Files"): GET .../files (list), GET/PUT
// .../files/*path. Bytes are kept in memory; sha256 is the ETag.

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// PutFile stores an attachment as if another client uploaded it.
func (s *Server) PutFile(path string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.files == nil {
		s.files = map[string][]byte{}
	}
	s.files[path] = append([]byte(nil), data...)
	s.head++
}

// DeleteFile removes an attachment as if another client deleted it.
func (s *Server) DeleteFile(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.files, path)
	s.head++
}

// File returns an attachment's bytes.
func (s *Server) File(path string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.files[path]
	return b, ok
}

// Uploads lists every PUT path in order.
func (s *Server) Uploads() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.uploads...)
}

func (s *Server) fileRoute(w http.ResponseWriter, r *http.Request) {
	prefix := "/api/vaults/" + s.VaultID + "/files"
	rel := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, prefix), "/")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.files == nil {
		s.files = map[string][]byte{}
	}
	if rel == "" {
		if r.Method != http.MethodGet {
			writeJSON(w, 405, map[string]string{"error": "method"})
			return
		}
		paths := make([]string, 0, len(s.files))
		for p := range s.files {
			if strings.HasPrefix(p, r.URL.Query().Get("prefix")) {
				paths = append(paths, p)
			}
		}
		sort.Strings(paths)
		out := []map[string]any{}
		for _, p := range paths {
			out = append(out, fileRow(p, s.files[p]))
		}
		writeJSON(w, 200, out)
		return
	}
	switch r.Method {
	case http.MethodGet:
		b, ok := s.files[rel]
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "not_found"})
			return
		}
		w.Header().Set("ETag", `"`+sum(b)+`"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(b)
	case http.MethodPut:
		_, exists := s.files[rel]
		if exists && r.Header.Get("If-None-Match") == "*" {
			writeJSON(w, 412, map[string]string{"error": "exists"})
			return
		}
		b, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": "body"})
			return
		}
		s.files[rel] = b
		s.uploads = append(s.uploads, rel)
		s.head++
		code := 201
		if exists {
			code = 200
		}
		writeJSON(w, code, fileRow(rel, b))
	default:
		writeJSON(w, 405, map[string]string{"error": "method"})
	}
}

func fileRow(p string, b []byte) map[string]any {
	return map[string]any{"path": p, "size": len(b), "mime": "application/octet-stream", "sha256": sum(b), "updated_at": "2026-12-02T10:00:00Z"}
}
