package account

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func filesClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	c.SetToken("tok")
	return c
}

func TestUploadFileEncodesPathAndHeaders(t *testing.T) {
	var gotPath, gotINM, gotType, gotTok string
	var gotBody []byte
	c := filesClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotINM, gotType, gotTok = r.URL.EscapedPath(), r.Header.Get("If-None-Match"), r.Header.Get("Content-Type"), r.Header.Get("X-Lumi-Token")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(201)
		_, _ = w.Write([]byte(`{"path":"attachments/colado 2.png","size":3,"mime":"image/png","sha256":"abc","updated_at":"x"}`))
	})
	got, err := c.UploadFile(context.Background(), "v1", "attachments/colado 2#.png", bytes.NewReader([]byte("abc")), 3, true)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/vaults/v1/files/attachments/colado%202%23.png" || gotINM != "*" || gotType != "image/png" || gotTok != "tok" || string(gotBody) != "abc" {
		t.Fatalf("path %q inm %q type %q tok %q body %q", gotPath, gotINM, gotType, gotTok, gotBody)
	}
	if got.SHA256 != "abc" {
		t.Fatalf("reply %+v", got)
	}
}

func TestUploadFileErrors(t *testing.T) {
	status := 412
	c := filesClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"x"}`))
	})
	_, err := c.UploadFile(context.Background(), "v1", "a.png", strings.NewReader("x"), 1, true)
	if !errors.Is(err, ErrFileExists) {
		t.Fatalf("412: %v", err)
	}
	status = 413
	_, err = c.UploadFile(context.Background(), "v1", "a.png", strings.NewReader("x"), 1, false)
	var api *APIError
	if !errors.As(err, &api) || api.Status != 413 {
		t.Fatalf("413: %v", err)
	}
}

func TestListFilesOldServerIsUnsupported(t *testing.T) {
	plain := true
	c := filesClient(t, func(w http.ResponseWriter, r *http.Request) {
		if plain {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(404)
		_, _ = w.Write([]byte(`{"error":"not_found"}`))
	})
	if _, err := c.ListFiles(context.Background(), "v1", ""); !errors.Is(err, ErrFilesUnsupported) {
		t.Fatalf("plain 404: %v", err)
	}
	plain = false
	if _, err := c.ListFiles(context.Background(), "v1", ""); !errors.Is(err, ErrFilesUnsupported) {
		t.Fatalf("json 404: %v", err)
	}
}

func TestListAndDownloadFile(t *testing.T) {
	c := filesClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.EscapedPath() {
		case "/api/vaults/v1/files":
			if r.URL.Query().Get("prefix") != "attachments/" {
				t.Errorf("prefix %q", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[{"path":"attachments/a.png","size":2,"mime":"image/png","sha256":"s","updated_at":"t"}]`))
		case "/api/vaults/v1/files/attachments/a.png":
			w.Header().Set("ETag", `"s"`)
			_, _ = w.Write([]byte("hi"))
		default:
			http.NotFound(w, r)
		}
	})
	list, err := c.ListFiles(context.Background(), "v1", "attachments/")
	if err != nil || len(list) != 1 || list[0].Path != "attachments/a.png" {
		t.Fatalf("list %+v %v", list, err)
	}
	var buf bytes.Buffer
	tag, err := c.DownloadFile(context.Background(), "v1", "attachments/a.png", &buf)
	if err != nil || tag != "s" || buf.String() != "hi" {
		t.Fatalf("download %q %q %v", tag, buf.String(), err)
	}
}
