package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// External links on issues in the panel (docs/SPEC-PROJECTS.md §3.4),
// written by the real issue.link.* planners over the flow book.

func linkRow(t *testing.T, v *p2View, kind string, idx int) {
	t.Helper()
	for i, r := range v.panelRows() {
		if r.kind == kind && (kind != "link" || r.line == idx) {
			v.panel.row = i
			return
		}
	}
	t.Fatalf("no %s row %d in %v", kind, idx, v.panelRows())
}

func TestIssueLinksAddOpenCopyRetitleRemove(t *testing.T) {
	m, v, dir := propsBook(t)
	linkRow(t, v, "linkadd", 0)
	// a refused URL never leaves the box: nothing written
	m = propKey(t, m, "a", "http://forge.example/acme/app/pull/12", "enter")
	if strings.Contains(web6(t, dir), "links:") {
		t.Fatalf("an http link was written:\n%s", web6(t, dir))
	}
	m = propKey(t, m, "a", "https://user:pw@forge.example/acme/app", "enter")
	m = propKey(t, m, "a", "https://forge.example/acme/app?token=abc", "enter")
	if strings.Contains(web6(t, dir), "links:") {
		t.Fatalf("a credential link was written:\n%s", web6(t, dir))
	}
	m = propKey(t, m, "a", "https://Forge.Example/acme/app/pull/12", "enter")
	if !strings.Contains(web6(t, dir), "https://forge.example/acme/app/pull/12") {
		t.Fatalf("add:\n%s", web6(t, dir))
	}
	m = propKey(t, m, "a", "https://ci.example/runs/981 Build log", "enter")
	if !strings.Contains(web6(t, dir), "[Build log](https://ci.example/runs/981)") {
		t.Fatalf("add with title:\n%s", web6(t, dir))
	}
	out := stripAnsi(m.View())
	for _, want := range []string{"Links", "acme/app#12 ↗", "Build log ↗"} {
		if !strings.Contains(out, want) {
			t.Errorf("panel lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "links    ") {
		t.Error("links also shows as a property row")
	}
	// Enter opens the canonical URL; y copies it
	openedURLs = nil
	linkRow(t, v, "link", 0)
	m = propKey(t, m, "enter")
	if len(openedURLs) != 1 || openedURLs[0] != "https://forge.example/acme/app/pull/12" {
		t.Fatalf("opened %v", openedURLs)
	}
	var clip string
	old := projClipboard
	projClipboard = func(s string) error { clip = s; return nil }
	t.Cleanup(func() { projClipboard = old })
	m = propKey(t, m, "y")
	if clip != "https://forge.example/acme/app/pull/12" {
		t.Fatalf("copied %q", clip)
	}
	// e retitles
	m = propKey(t, m, "e", "PR doze", "enter")
	if !strings.Contains(web6(t, dir), "[PR doze](https://forge.example/acme/app/pull/12)") {
		t.Fatalf("retitle:\n%s", web6(t, dir))
	}
	// d d removes; the last one unsets the key
	linkRow(t, v, "link", 1)
	m = propKey(t, m, "d", "d")
	if strings.Contains(web6(t, dir), "ci.example") {
		t.Fatalf("remove:\n%s", web6(t, dir))
	}
	linkRow(t, v, "link", 0)
	_ = propKey(t, m, "d", "d")
	if strings.Contains(web6(t, dir), "links") {
		t.Fatalf("remove last:\n%s", web6(t, dir))
	}
}

// A hand-written item that breaks the rules is inert text: never opened.
func TestIssueLinksHandWrittenInert(t *testing.T) {
	m, v, dir := propsBook(t)
	p := filepath.Join(dir, "Issues", "WEB-6 Fatura.md")
	b, _ := os.ReadFile(p)
	mustWrite(t, p, strings.Replace(string(b), "lumi: issue\n", "lumi: issue\nlinks:\n  - \"javascript:alert(1)\"\n  - \"https://forge.example/acme/app/commit/0123456789abcdef\"\n", 1))
	v.notesStale = true
	m = p2Settle(t, m, m.loadP2(v))
	flowFocus(t, v, "WEB-6")
	r, _ := v.cur()
	items := v.issueLinkItems(r)
	if len(items) != 2 || items[0].valid || !items[1].valid || items[1].link.Label != "acme/app@0123456" {
		t.Fatalf("items %+v", items)
	}
	openedURLs = nil
	v.panel.open, v.panel.focus = true, true
	linkRow(t, v, "link", 0)
	m = propKey(t, m, "enter")
	if len(openedURLs) != 0 {
		t.Fatalf("an inert item opened: %v", openedURLs)
	}
	if out := stripAnsi(m.View()); !strings.Contains(out, "javascript:alert(1)") || !strings.Contains(out, "acme/app@0123456 ↗") {
		t.Fatalf("panel:\n%s", out)
	}
}
