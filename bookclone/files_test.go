package bookclone

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
)

type memFiles struct {
	files       map[string][]byte
	lie         map[string]string // path → sha the list claims (checksum test)
	unsupported bool
	uploads     []string
	createOnly  []bool
}

func hexSum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (m *memFiles) ListFiles(_ context.Context, _, _ string) ([]account.RemoteFile, error) {
	if m.unsupported {
		return nil, fmt.Errorf("%w: test", account.ErrFilesUnsupported)
	}
	var out []account.RemoteFile
	for p, b := range m.files {
		s := hexSum(b)
		if l, ok := m.lie[p]; ok {
			s = l
		}
		out = append(out, account.RemoteFile{Path: p, Size: int64(len(b)), SHA256: s})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (m *memFiles) DownloadFile(_ context.Context, _, rel string, w io.Writer) (string, error) {
	b, ok := m.files[rel]
	if !ok {
		return "", errors.New("404")
	}
	_, err := w.Write(b)
	return hexSum(b), err
}

func (m *memFiles) UploadFile(_ context.Context, _, rel string, body io.Reader, _ int64, createOnly bool) (*account.RemoteFile, error) {
	if _, ok := m.files[rel]; ok && createOnly {
		return nil, account.ErrFileExists
	}
	b, _ := io.ReadAll(body)
	m.files[rel] = b
	m.uploads = append(m.uploads, rel)
	m.createOnly = append(m.createOnly, createOnly)
	return &account.RemoteFile{Path: rel, SHA256: hexSum(b)}, nil
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSyncFilesCloneDownloadsAndSkips(t *testing.T) {
	root := t.TempDir()
	api := &memFiles{files: map[string][]byte{
		"attachments/a.png": []byte("A"),
		"b.pdf":             []byte("B"),
		"same.png":          []byte("S"),
		"mine.png":          []byte("server"),
	}}
	write(t, root, "same.png", "S")
	write(t, root, "mine.png", "local")
	base := map[string]string{}
	st, err := SyncFiles(context.Background(), FileOptions{API: api, VaultID: "v", Root: root, KeepLocal: true, Base: base})
	if err != nil {
		t.Fatal(err)
	}
	if st.Downloaded != 2 || st.Skipped != 2 || st.Failed != 0 || len(st.Written) != 2 {
		t.Fatalf("stats %+v", st)
	}
	if read(t, root, "attachments/a.png") != "A" || read(t, root, "mine.png") != "local" {
		t.Fatal("clone content wrong / overwrote a local file")
	}
	if base["attachments/a.png"] != hexSum([]byte("A")) || base["same.png"] == "" {
		t.Fatalf("base %v", base)
	}
	if _, ok := base["mine.png"]; ok {
		t.Fatal("kept local file recorded as synced")
	}
	// No temp files left.
	ents, _ := os.ReadDir(root)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".lumi-download") {
			t.Fatalf("temp left: %s", e.Name())
		}
	}
	// Force replaces it.
	if _, err := SyncFiles(context.Background(), FileOptions{API: api, VaultID: "v", Root: root, Force: true, Base: base}); err != nil {
		t.Fatal(err)
	}
	if read(t, root, "mine.png") != "server" {
		t.Fatal("force did not overwrite")
	}
}

func TestSyncFilesTwoWay(t *testing.T) {
	root := t.TempDir()
	api := &memFiles{files: map[string][]byte{
		"remote-changed.png": []byte("r2"),
		"local-changed.png":  []byte("l1"),
		"both.png":           []byte("b-server"),
	}}
	base := map[string]string{
		"remote-changed.png": hexSum([]byte("r1")),
		"local-changed.png":  hexSum([]byte("l1")),
		"both.png":           hexSum([]byte("b0")),
		"gone.png":           hexSum([]byte("g")),
	}
	write(t, root, "remote-changed.png", "r1")
	write(t, root, "local-changed.png", "l2")
	write(t, root, "both.png", "b-local")
	write(t, root, "gone.png", "g")      // deleted on the server since
	write(t, root, "new/pic.jpg", "new") // new here
	write(t, root, "note.md", "# not an attachment")
	write(t, root, ".hidden/x.png", "h")
	write(t, root, "x.conflict-20260101-000000.png", "old conflict copy")

	st, err := SyncFiles(context.Background(), FileOptions{API: api, VaultID: "v", Root: root, Upload: true, Base: base})
	if err != nil {
		t.Fatal(err)
	}
	if read(t, root, "remote-changed.png") != "r2" {
		t.Error("remote change not pulled")
	}
	if string(api.files["local-changed.png"]) != "l2" {
		t.Error("local change not pushed")
	}
	if read(t, root, "both.png") != "b-server" {
		t.Error("conflict: server version must take the name")
	}
	copies, _ := filepath.Glob(filepath.Join(root, "both.conflict-*.png"))
	if len(copies) != 1 || read(t, root, filepath.Base(copies[0])) != "b-local" {
		t.Fatalf("conflict copy %v", copies)
	}
	if _, ok := api.files["gone.png"]; ok {
		t.Error("a server delete was resurrected")
	}
	if string(api.files["new/pic.jpg"]) != "new" {
		t.Error("new local file not uploaded")
	}
	for _, p := range []string{"note.md", ".hidden/x.png", "x.conflict-20260101-000000.png"} {
		if _, ok := api.files[p]; ok {
			t.Errorf("%s uploaded", p)
		}
	}
	// local-changed: overwrite (not create-only); new/pic.jpg: create-only.
	want := map[string]bool{"local-changed.png": false, "new/pic.jpg": true}
	for i, p := range api.uploads {
		if want[p] != api.createOnly[i] {
			t.Errorf("%s createOnly=%v", p, api.createOnly[i])
		}
	}
	if st.Conflicts != 1 || st.Uploaded != 2 || st.Downloaded != 2 || st.Failed != 0 {
		t.Fatalf("stats %+v", st)
	}

	// Second pass: nothing to do.
	api.uploads = nil
	st, err = SyncFiles(context.Background(), FileOptions{API: api, VaultID: "v", Root: root, Upload: true, Base: base})
	if err != nil || st.Downloaded+st.Uploaded+st.Conflicts+st.Failed != 0 || len(api.uploads) != 0 {
		t.Fatalf("second pass %+v %v uploads %v", st, err, api.uploads)
	}
}

func TestSyncFilesRefusesUnsafeServerPaths(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "escape.png")
	api := &memFiles{files: map[string][]byte{
		"../escape.png": []byte("x"), ".lumi/x.png": []byte("x"), "a.md": []byte("x"), "/abs.png": []byte("x"),
	}}
	var warned []string
	st, err := SyncFiles(context.Background(), FileOptions{API: api, VaultID: "v", Root: root, Base: map[string]string{},
		Warn: func(rel string, _ error) { warned = append(warned, rel) }})
	if err != nil {
		t.Fatal(err)
	}
	if st.Failed != 4 || len(warned) != 4 {
		t.Fatalf("stats %+v warned %v", st, warned)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("wrote outside the book")
	}
}

func TestSyncFilesChecksumMismatchKeepsOld(t *testing.T) {
	root := t.TempDir()
	api := &memFiles{files: map[string][]byte{"a.png": []byte("new")}, lie: map[string]string{"a.png": "deadbeef"}}
	st, _ := SyncFiles(context.Background(), FileOptions{API: api, VaultID: "v", Root: root, Base: map[string]string{}})
	if st.Failed != 1 {
		t.Fatalf("stats %+v", st)
	}
	if _, err := os.Stat(filepath.Join(root, "a.png")); err == nil {
		t.Fatal("unverified bytes landed")
	}
}

func TestSyncFilesUnsupportedAndDryRun(t *testing.T) {
	root := t.TempDir()
	st, err := SyncFiles(context.Background(), FileOptions{API: &memFiles{unsupported: true}, Root: root, Upload: true})
	if err != nil || !st.Unsupported {
		t.Fatalf("unsupported: %+v %v", st, err)
	}
	api := &memFiles{files: map[string][]byte{"r.png": []byte("r")}}
	write(t, root, "l.png", "l")
	base := map[string]string{}
	st, err = SyncFiles(context.Background(), FileOptions{API: api, Root: root, Upload: true, DryRun: true, Base: base})
	if err != nil || st.Planned != 2 || len(api.uploads) != 0 || len(base) != 0 {
		t.Fatalf("dry run %+v %v", st, err)
	}
	if _, err := os.Stat(filepath.Join(root, "r.png")); err == nil {
		t.Fatal("dry run downloaded")
	}
}

func TestFileBaseRoundTrip(t *testing.T) {
	homeEnv(t)
	fb := LoadFileBase("https://lumi.example", vaultID, nil)
	fb.Files["a.png"] = "s1"
	if err := fb.Save(); err != nil {
		t.Fatal(err)
	}
	if got := LoadFileBase("https://lumi.example", vaultID, nil); got.Files["a.png"] != "s1" {
		t.Fatalf("reload %v", got.Files)
	}
	// Another server for the same id: history does not carry over.
	if got := LoadFileBase("https://other.example", vaultID, nil); len(got.Files) != 0 {
		t.Fatalf("foreign base reused: %v", got.Files)
	}
}

// Attachments: nothing is written, or sent, through a link out of the book.
func TestSyncFilesRefusesLinksOutOfTheBook(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	write(t, out, "chave.png", "segredo")
	for link, to := range map[string]string{"a.png": filepath.Join(out, "chave.png"), "novo.png": filepath.Join(out, "nada.png"), "dir": out} {
		if err := os.Symlink(to, filepath.Join(root, link)); err != nil {
			t.Skip(err)
		}
	}
	api := &memFiles{files: map[string][]byte{"a.png": []byte("x"), "novo.png": []byte("x"), "dir/b.png": []byte("x")}}
	// the server's a.png is the one of the last sync: a local change would go up
	st, err := SyncFiles(context.Background(), FileOptions{API: api, VaultID: "v", Root: root, Upload: true, Force: false, Base: map[string]string{"a.png": hexSum([]byte("x"))}})
	if err != nil || st.Failed != 3 || st.Uploaded != 0 || string(api.files["a.png"]) != "x" {
		t.Fatalf("%+v, %v, server %q", st, err, api.files["a.png"])
	}
	if got, _ := os.ReadDir(out); len(got) != 1 || read(t, out, "chave.png") != "segredo" {
		t.Fatalf("outside: %v", got)
	}
}
