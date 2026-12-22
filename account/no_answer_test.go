package account

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A failing server can answer 200 with nothing in it. No call may read that as
// an empty note, an empty list or a book without files.
func TestA200WithoutAnAnswerIsAnError(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }))
	defer srv.Close()
	c, _ := NewClient(srv.URL)
	c.SetToken("tok")
	ctx := context.Background()
	note := map[string]func() error{
		"snapshot":     func() error { _, err := c.GetNoteSnapshot(ctx, "v", "n"); return err },
		"push":         func() error { _, err := c.PushEdit(ctx, "v", "n", EditBase{State: "AA=="}, "x"); return err },
		"content":      func() error { _, err := c.GetNoteContent(ctx, "v", "n"); return err },
		"state vector": func() error { _, err := c.GetStateVector(ctx, "v", "n"); return err },
		"notes":        func() error { _, err := c.ListAllNotes(ctx, "v"); return err },
	}
	other := map[string]func() error{
		"note":     func() error { _, err := c.GetNote(ctx, "v", "n"); return err },
		"books":    func() error { _, err := c.ListVaults(ctx); return err },
		"changes":  func() error { _, err := c.Changes(ctx, "v", 0, 10); return err },
		"files":    func() error { _, err := c.ListFiles(ctx, "v", ""); return err },
		"login":    func() error { _, err := c.Login(ctx, "a", "p"); return err },
		"settings": func() error { return c.PatchBookSettings(ctx, "v", map[string]any{"x": 1}) },
	}
	for _, body = range []string{"", " \n", "<html></html>", "{}", "null", `{"id":"n","vector_clock":"AA=="}`, `{"id":"n","text":null,"body":null,"vector_clock":"AA=="}`} {
		for name, call := range note {
			if err := call(); err == nil || body != "<html></html>" && !errors.Is(err, ErrNoAnswer) {
				t.Errorf("%s, body %q: %v", name, body, err)
			}
		}
	}
	for _, body = range []string{"", " \n", "<html></html>"} {
		for name, call := range other {
			if err := call(); err == nil {
				t.Errorf("%s, body %q: no error", name, body)
			}
		}
	}
	body = "null"
	if err := other["settings"](); !errors.Is(err, ErrNoAnswer) {
		t.Errorf("settings, body null: %v", err)
	}
	body = `{"id":"n","path":"n.md","text":"","body":"","vector_clock":"AA==","state_vector":"AA==","notes":[]}` // a note, and a book, that is empty
	for name, call := range note {
		if err := call(); err != nil {
			t.Errorf("%s of an empty note: %v", name, err)
		}
	}
}
