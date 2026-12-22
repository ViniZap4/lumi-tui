package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ViniZap4/lumi-spec/go/themes"
)

// home gives the test its own empty home; put writes theme files in it.
func home(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	return Dir()
}

var tick int

// put writes a file with a modification time of its own, so that two
// writes in one clock tick still count as a change.
func put(t testing.TB, name, text string) {
	t.Helper()
	p := filepath.Join(Dir(), name)
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	tick++
	at := time.Now().Add(time.Duration(tick) * time.Second)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func file(name, primary string) string {
	return "lumi-theme: 1\nname: " + name + "\ncolors:\n  background: \"#101014\"\n  text: \"#eeeeee\"\n  primary: \"" + primary + "\"\n"
}

// Vectors: which theme a setting draws and the state of each file, through
// the real folder.
func TestChooseVectors(t *testing.T) {
	var f struct {
		Cases []struct {
			Name, Slot, ID string
			Files          []themes.Source
			Expect         struct {
				Choice  themes.Choice
				Entries []themes.Entry
			}
		}
	}
	if err := json.Unmarshal(specFile(t, "vectors/themes/choose.cases.json"), &f); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			home(t)
			for _, s := range c.Files {
				if strings.ContainsAny(s.Name, "/\x00") {
					t.Fatalf("not a file name: %q", s.Name)
				}
				put(t, s.Name, s.Text)
			}
			th, from := choose(c.Slot == "dark", c.ID)
			w := c.Expect.Choice
			if th.ID != w.ID || from != w.From {
				t.Errorf("%s (%s), want %s (%s)", th.ID, from, w.ID, w.From)
			}
			if _, ok := Find(c.ID); c.ID != "" && ok != (w.Missing == "") {
				t.Errorf("missing: %v", !ok)
			}
			got := Files()
			if len(got) != len(c.Expect.Entries) {
				t.Fatalf("%d files, want %d", len(got), len(c.Expect.Entries))
			}
			list := List()
			for i, w := range c.Expect.Entries {
				g := got[i]
				replaces := ""
				if b := builtinByID(g.ID); b != nil && b.ID == g.ID {
					replaces = b.ID
				}
				if g.File != w.File || g.ID != w.ID || (g.Shadowed != "") != w.Shadowed || replaces != w.Replaces ||
					!sameDiags(g.Errors, w.Errors) || !sameDiags(g.Warnings, w.Warnings) {
					t.Errorf("%+v, want %+v", g, w)
				}
				listed := slices.ContainsFunc(list, func(in Info) bool { return in.File == g.File })
				if listed != (w.ID != "" && !w.Shadowed) {
					t.Errorf("%s listed: %v", g.File, listed)
				}
			}
		})
	}
}

// Files come from strangers: none of these may stop the start, hang it or
// reach the screen as anything but clean text.
func TestHostileFilesDoNotStopTheStart(t *testing.T) {
	dir := home(t)
	put(t, "ok.yaml", file("Ok", "#ff7a6b"))
	put(t, "broken.yaml", "lumi-theme: 1\nname: x\ncolors: &a [*a]\n")
	put(t, "huge.yaml", file("Huge", "#ffffff")+strings.Repeat("#", 9000))
	put(t, "binary.yaml", "name: x\x00\xff\n")
	put(t, "css.yaml", "lumi-theme: 1\nname: x\ncolors:\n  background: \"red;} body{\"\n  text: \"url(http://x)\"\n  primary: \"\\x1b[31m\"\n")
	put(t, "esc.yaml", "name: a\x1b]0;pwned\x07b\nprimary: #ffffff\n")
	put(t, ".hidden.yaml", file("Hidden", "#ffffff"))
	put(t, "notes.txt", file("Txt", "#ffffff"))
	if err := os.MkdirAll(filepath.Join(dir, "sub.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink("/dev/zero", filepath.Join(dir, "zero.yaml"))
	_ = os.Symlink(filepath.Join(dir, "loop.yaml"), filepath.Join(dir, "loop.yaml"))
	done := make(chan Theme, 1)
	go func() { done <- Resolve("dark", "broken", "ok") }()
	select {
	case th := <-done:
		if th.ID != DefaultDark {
			t.Errorf("a broken file draws %s", th.ID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reading the folder hangs")
	}
	want := map[string]string{"binary.yaml": "not_text", "broken.yaml": "syntax", "css.yaml": "bad_color", "esc.yaml": "bad_name",
		"huge.yaml": "too_large", "loop.yaml": "unreadable", "ok.yaml": "", "zero.yaml": "unreadable"}
	for _, f := range Files() {
		code, known := want[f.File]
		if !known || code == "" && len(f.Errors) > 0 || code != "" && (len(f.Errors) == 0 || f.Errors[0].Code != code) {
			t.Errorf("%s: %v, want %q", f.File, f.Errors, code)
		}
		delete(want, f.File)
	}
	if len(want) > 0 {
		t.Errorf("not listed: %v", want)
	}
	for _, in := range List() {
		if strings.ContainsAny(in.Name, "\x1b\x07") {
			t.Errorf("escape codes in a name: %q", in.Name)
		}
	}
	if Printable("a\x1b[2J\u202eb") != "a\ufffd[2J\ufffdb" {
		t.Error("Printable")
	}
}

func TestFolderLimitsAndNoFolder(t *testing.T) {
	dir := home(t)
	if Resolve("dark", "x", "y"); len(Files()) != 0 {
		t.Fatal("files without a folder")
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("reading must not create the folder")
	}
	for i := range maxFiles + 5 {
		put(t, fmt.Sprintf("t%03d.yaml", i), file(fmt.Sprintf("T%d", i), "#ff7a6b"))
	}
	if !Refresh() || len(Files()) != maxFiles {
		t.Fatalf("%d files", len(Files()))
	}
	if _, ok := Find("t199"); !ok {
		t.Error("the 200th file is read")
	}
	if _, ok := Find("t200"); ok {
		t.Error("the 201st is not")
	}
}

// Live reload: an edit shows, a broken save keeps the last good version
// and its errors, a repair and a removal take effect, and nothing is read
// while nothing changes.
func TestLiveReloadKeepsLastGoodVersion(t *testing.T) {
	dir := home(t)
	put(t, "p.yaml", file("P", "#ff7a6b"))
	put(t, "q.yaml", file("Q", "#7a6bff"))
	a := Resolve("dark", "p", "lumi-dia")
	if a.ID != "p" || a.Primary != "#ff7a6b" {
		t.Fatalf("%+v", a)
	}
	q := files().entries[1]
	if Refresh() {
		t.Fatal("nothing changed")
	}
	put(t, "p.yaml", file("P", "#6bff7a"))
	if !Refresh() {
		t.Fatal("the edit was not seen")
	}
	b := Resolve("dark", "p", "lumi-dia")
	if b.Primary != "#6bff7a" || a.Key() == b.Key() {
		t.Fatalf("%s, keys %q %q", b.Primary, a.Key(), b.Key())
	}
	if files().entries[1] != q {
		t.Error("the file that did not change was read again")
	}
	for _, bad := range []string{"", file("P", "salmon")} {
		put(t, "p.yaml", bad)
		if !Refresh() {
			t.Fatal("the broken save was not seen")
		}
		c := Resolve("dark", "p", "lumi-dia")
		if c.Primary != "#6bff7a" || c.Key() != b.Key() {
			t.Errorf("after %q: %s", bad, c.Primary)
		}
		if f := Files()[0]; f.ID != "p" || len(f.Errors) == 0 {
			t.Errorf("the errors are not shown: %+v", f)
		}
	}
	put(t, "p.yaml", file("P", "#123456"))
	if Refresh(); len(Files()[0].Errors) != 0 || Resolve("dark", "p", "").ID != "p" {
		t.Error("the repair did not take effect")
	}
	if err := os.Remove(filepath.Join(dir, "p.yaml")); err != nil {
		t.Fatal(err)
	}
	if !Refresh() || Resolve("dark", "p", "").ID != DefaultDark {
		t.Error("a removed theme falls back")
	}
	put(t, "p.yaml", file("P", "#ff7a6b"))
	if !Refresh() || Resolve("dark", "p", "").ID != "p" {
		t.Error("the theme comes back with the file")
	}
}

// Dotfile managers link the files: editing the target is a change.
func TestLinkedFileReloads(t *testing.T) {
	dir := home(t)
	put(t, "keep.txt", "")
	target := filepath.Join(t.TempDir(), "pitanga.yaml")
	if err := os.WriteFile(target, []byte(file("L", "#ff7a6b")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "l.yaml")); err != nil {
		t.Skip(err)
	}
	if Resolve("dark", "l", "").ID != "l" {
		t.Fatal("a link is followed")
	}
	if err := os.WriteFile(target, []byte(file("L", "#00ff00")+"# longer\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !Refresh() || Resolve("dark", "l", "").Primary != "#00ff00" {
		t.Error("the target's edit was not seen")
	}
}

// A missing theme falls back to the default of the same setting, never to
// a dark one in light mode.
func TestMissingThemeFallsBackInItsOwnMode(t *testing.T) {
	home(t)
	if d, l := Resolve("dark", "gone", "gone"), Resolve("light", "gone", "gone"); d.ID != DefaultDark || !d.IsDark || l.ID != DefaultLight || l.IsDark {
		t.Errorf("dark %s, light %s", d.ID, l.ID)
	}
	if s := MissingText("gone"); s != "gone não está neste aparelho." {
		t.Error(s)
	}
}

// The list is the person's files by name, then the catalogue in its order,
// the same on every call.
func TestListOrderIsStable(t *testing.T) {
	home(t)
	put(t, "1.yaml", file("Zebra", "#ff7a6b"))
	put(t, "2.yaml", file("água", "#ff7a6b"))
	put(t, "3.yaml", "lumi-theme: 1\nid: dracula\nname: Meu\nextends: dracula\ncolors:\n  primary: \"#ff7a6b\"\n")
	put(t, "4.yaml", "name: Antigo\nis_dark: true\n")
	first := List()
	var ids []string
	for _, in := range first {
		ids = append(ids, in.ID)
	}
	want := []string{"2", "Antigo", "dracula", "1"}
	for _, b := range builtins {
		if b.ID != "dracula" {
			want = append(want, b.ID)
		}
	}
	if !slices.Equal(ids, want) {
		t.Errorf("order:\n got  %v\n want %v", ids, want)
	}
	if first[2].Replaces != "Dracula" || first[2].Family != FamilyYours {
		t.Errorf("%+v", first[2])
	}
	for range 20 {
		again := List()
		for i := range first {
			if first[i].ID != again[i].ID {
				t.Fatal("the order changes between calls")
			}
		}
	}
	if th := Resolve("dark", "dracula", ""); th.Primary != "#ff7a6b" || th.BuiltinID() != "" {
		t.Error("the person's file wins over the built-in")
	}
}

// Export gives a file that reads back as the same theme.
func TestExportRoundTrips(t *testing.T) {
	home(t)
	put(t, "mine.yaml", file("Mine", "#ff7a6b"))
	put(t, "old.yaml", "name: Meu Tema\nis_dark: true\nbackground: #101014\ntext: #eeeeee\nprimary: 12\n")
	for _, id := range []string{"mine", "Meu Tema", "dracula", "catppuccin-latte", "tokyo-moon"} {
		text, ok := Export(id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		e := newEntry("x.yaml", "", []byte(text), nil)
		got := e.load()
		if got == nil || e.file.Legacy {
			t.Fatalf("%s: %v\n%s", id, e.errs, text)
		}
		want, _ := choose(true, id)
		if id != "Meu Tema" && (got.ID != id || fmt.Sprint(got.slots()) != fmt.Sprint(want.slots()) || got.LogoColors != want.LogoColors) {
			t.Errorf("%s changed:\n%s", id, text)
		}
		if id == "Meu Tema" && (got.ID != "meu-tema" || e.file.Name != "Meu Tema" || got.Primary != "#5c5cff") {
			t.Errorf("%s:\n%s", id, text)
		}
	}
	if _, ok := Export("nope"); ok {
		t.Error("exports a theme that is not there")
	}
}

// An export has to load: text the new format would refuse comes out
// corrected, while the terminal goes on drawing it as written.
func TestExportCorrectsUnreadableText(t *testing.T) {
	home(t)
	files := map[string]struct{ text, bg, dark string }{
		"White":  {"#ffffff", "#fefefe", "false"},
		"Same":   {"#777777", "#777777", "true"},
		"Nearly": {"#111111", "#000000", "true"},
	}
	for name, c := range files {
		put(t, name+".yaml", "name: "+name+"\nis_dark: "+c.dark+"\nbackground: \""+c.bg+"\"\ntext: \""+c.text+"\"\nprimary: \"#3050d0\"\n")
	}
	for name, c := range files {
		out, ok := Export(name)
		e := newEntry("x.yaml", "", []byte(out), nil)
		got := e.load()
		if !ok || got == nil {
			t.Fatalf("%s does not load: %v\n%s", name, e.errs, out)
		}
		if x := themes.Contrast(string(got.Text), c.bg); x < 4.5 {
			t.Errorf("%s: %s on %s is %.2f", name, got.Text, c.bg, x)
		}
		if th, from := choose(true, name); from != "file" || string(th.Text) != c.text {
			t.Errorf("%s is drawn with %s", name, th.Text)
		}
	}
}

// A folder on a mount that stopped answering stalls the reload only: the
// interface keeps drawing and listing themes.
func TestStalledFolderDoesNotFreezeTheInterface(t *testing.T) {
	home(t)
	put(t, "p.yaml", file("P", "#ff7a6b"))
	Resolve("dark", "p", "")
	entered, release := make(chan struct{}), make(chan struct{})
	list = func(dir string) ([]listed, string) {
		close(entered)
		<-release
		return listFolder(dir)
	}
	refreshed := make(chan bool)
	go func() { refreshed <- Refresh() }()
	<-entered
	drawn := make(chan string)
	go func() {
		List()
		Files()
		drawn <- Resolve("dark", "p", "").ID
	}()
	select {
	case id := <-drawn:
		if id != "p" {
			t.Error(id)
		}
	case <-time.After(10 * time.Second):
		t.Error("the interface waits for the folder")
	}
	close(release)
	if <-refreshed {
		t.Error("nothing changed")
	}
	list = listFolder
}
