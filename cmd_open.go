package main

import (
	"errors"
	"fmt"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/opener"
)

func openUsage() string { return i18n.T(i18n.CliUsageOpen) }

// Test hooks: never launch anything from tests.
var (
	openRunner opener.Runner = func(name string, args ...string) error {
		return exec.Command(name, args...).Run()
	}
	openGOOS = runtime.GOOS
)

// openFallThrough is runOpenCmd's answer when the TUI itself should open
// openTUIPath (a path argument off macOS): main starts the interface.
const openFallThrough = -1

// openTUIPath is the path main hands to the TUI after openFallThrough.
var openTUIPath string

// openedPathExts are the files `lumi open <path>` takes (SPEC-NAVEGACAO
// §7.1: the Mac app opens these as loose files).
var openedPathExts = map[string]bool{".md": true, ".markdown": true, ".mdown": true, ".txt": true}

// isOpenPathArg: the argument is a path, not a book reference
// (SPEC-NAVEGACAO §7.2): it starts with /, ./, ../ or ~/, or it exists on
// disk and ends in .md/.markdown/.txt.
func isOpenPathArg(a string) bool {
	if a == "~" || strings.HasPrefix(a, "/") || strings.HasPrefix(a, "./") || strings.HasPrefix(a, "../") || strings.HasPrefix(a, "~/") {
		return true
	}
	switch strings.ToLower(filepath.Ext(a)) {
	case ".md", ".markdown", ".txt":
		_, err := os.Stat(a)
		return err == nil
	}
	return false
}

// absOpenPath expands ~ and makes p absolute.
func absOpenPath(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	return filepath.Abs(p)
}

// runOpenPath is `lumi open <path>`: on macOS the document-open route
// (`open -a Lumi <abs path>`, never a URL, so a web page cannot trigger
// it); elsewhere the TUI opens the file or folder. Exit 2 for a missing
// path or a file type the app does not take.
func runOpenPath(arg string, printOnly bool, stdout, stderr io.Writer) int {
	abs, err := absOpenPath(arg)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 2
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	info, err := os.Stat(abs)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliOpenPathMissing), arg)
		return 2
	}
	if !info.IsDir() && !openedPathExts[strings.ToLower(filepath.Ext(abs))] {
		fmt.Fprintf(stderr, i18n.T(i18n.CliOpenPathType), arg)
		return 2
	}
	if openGOOS != "darwin" {
		if !info.IsDir() && strings.ToLower(filepath.Ext(abs)) != ".md" {
			fmt.Fprintf(stderr, i18n.T(i18n.CliOpenPathType), arg)
			return 2
		}
		if printOnly {
			fmt.Fprintln(stdout, abs)
			return 0
		}
		openTUIPath = abs
		return openFallThrough
	}
	if printOnly {
		fmt.Fprintf(stdout, "open -a Lumi %s\n", abs)
		return 0
	}
	if err := openRunner("open", "-a", "Lumi", abs); err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	fmt.Fprintf(stdout, i18n.T(i18n.CliOpenOpened), abs)
	return 0
}

func runOpenCmd(args []string, stdout, stderr io.Writer) int {
	var ref, pathArg string
	forceWeb, printOnly, forceBook := false, false, false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--web":
			forceWeb = true
		case "--print":
			printOnly = true
		case "--book":
			forceBook = true
		case "--path":
			if i+1 >= len(args) {
				fmt.Fprintf(stderr, i18n.T(i18n.CliErrUnexpectedArgUsage), a, openUsage())
				return 64
			}
			i++
			pathArg = args[i]
		case "-h", "--help":
			fmt.Fprint(stdout, openUsage())
			return 0
		default:
			if strings.HasPrefix(a, "-") || ref != "" {
				fmt.Fprintf(stderr, i18n.T(i18n.CliErrUnexpectedArgUsage), a, openUsage())
				return 64
			}
			ref = a
		}
	}
	if pathArg == "" && ref != "" && !forceBook && isOpenPathArg(ref) {
		pathArg = ref
	}
	if pathArg != "" {
		// a path inside a registered book opens in that book (path match
		// against books.yaml); anything else is a loose file or folder
		if abs, err := absOpenPath(pathArg); err == nil {
			if st, err := books.Open(); err == nil {
				if _, _, rerr := resolveOpenRef(st.Registry, abs); rerr == nil {
					ref, pathArg = abs, ""
				}
			}
		}
	}
	if pathArg != "" {
		return runOpenPath(pathArg, printOnly, stdout, stderr)
	}
	st, err := books.Open()
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrBooksYaml), err)
		return 1
	}
	b, notePath, err := resolveOpenRef(st.Registry, ref)
	if err != nil {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	appURL, webURL, err := openURLs(*b, notePath, config.Load())
	if err != nil && !errors.Is(err, opener.ErrNoWebOrigin) {
		fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		return 1
	}
	if (forceWeb || openGOOS != "darwin") && webURL == "" {
		fmt.Fprintln(stderr, webOriginHint(*b))
		return 1
	}
	if printOnly {
		if forceWeb || openGOOS != "darwin" || appURL == "" {
			fmt.Fprintln(stdout, webURL)
		} else {
			fmt.Fprintln(stdout, appURL)
		}
		return 0
	}
	used, err := opener.Open(openGOOS, openRunner, appURL, webURL, forceWeb)
	if err != nil {
		if errors.Is(err, opener.ErrNoWebOrigin) {
			fmt.Fprintln(stderr, webOriginHint(*b))
		} else {
			fmt.Fprintf(stderr, i18n.T(i18n.CliErrorV), err)
		}
		return 1
	}
	fmt.Fprintf(stdout, i18n.T(i18n.CliOpenOpened), used)
	return 0
}

func webOriginHint(b books.Book) string {
	if !b.IsBound() {
		return fmt.Sprintf(i18n.T(i18n.CliOpenLocalOnlyApp), b.Name)
	}
	return fmt.Sprintf(i18n.T(i18n.CliOpenNoWebOrigin), b.ServerURL, b.ServerURL)
}

// resolveOpenRef finds the book (and note path) for `lumi open <ref>`.
func resolveOpenRef(reg *books.Registry, ref string) (*books.Book, string, error) {
	if ref == "" {
		if wd, err := os.Getwd(); err == nil {
			for i := range reg.Books {
				p := reg.Books[i].AbsPath()
				if p != "" && (books.SameDir(p, wd) || strings.HasPrefix(wd, p+string(filepath.Separator))) {
					return &reg.Books[i], "", nil
				}
			}
		}
		if b := reg.ActiveBook(); b != nil {
			return b, "", nil
		}
		return nil, "", errors.New(i18n.T(i18n.CliOpenNoBook))
	}
	if b := reg.Find(ref); b != nil {
		return b, "", nil
	}
	// <book>/<note-path>: try every '/' split, longest book name first.
	for i := strings.LastIndex(ref, "/"); i > 0; i = strings.LastIndex(ref[:i], "/") {
		if b := reg.Find(ref[:i]); b != nil {
			return b, ref[i+1:], nil
		}
	}
	return nil, "", fmt.Errorf(i18n.T(i18n.CliOpenNoMatch), ref)
}

// openURLs builds the app and web URLs for a book/note.
func openURLs(b books.Book, notePath string, cfg *config.Config) (appURL, webURL string, err error) {
	t := opener.Target{}
	var noteID, rel string
	if notePath != "" {
		rel, noteID, err = resolveNote(b, notePath)
		if err != nil {
			return "", "", err
		}
	}
	if b.IsBound() {
		if b.VaultID == "" {
			return "", "", fmt.Errorf(i18n.T(i18n.CliOpenIncomplete), b.Name)
		}
		t.ServerURL, t.Account, t.VaultID, t.NoteID = b.ServerURL, b.Account, b.VaultID, noteID
	} else {
		t.LocalPath, t.NoteRel = b.AbsPath(), rel
	}
	appURL, err = opener.AppURL(t)
	if err != nil {
		return "", "", err
	}
	if !b.IsBound() {
		return appURL, "", opener.ErrNoWebOrigin
	}
	origin, err := opener.WebOrigin(b.ServerURL, cfg.WebOrigins)
	if err != nil {
		return appURL, "", err
	}
	webURL, err = opener.WebURL(origin, b.VaultID, noteID)
	return appURL, webURL, err
}

// resolveNote maps a note path inside the book to (relative path, note
// id). The id comes from the sync cache (bound books) or the note's
// frontmatter; paths outside the book are refused.
func resolveNote(b books.Book, notePath string) (string, string, error) {
	root := b.AbsPath()
	rel := filepath.ToSlash(filepath.Clean(notePath))
	if strings.HasPrefix(rel, "../") || rel == ".." || filepath.IsAbs(notePath) {
		return "", "", fmt.Errorf(i18n.T(i18n.CliOpenOutside), notePath)
	}
	if root != "" && !strings.HasSuffix(rel, ".md") && !strings.HasSuffix(rel, ".canvas") {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			rel += ".md"
		}
	}
	if b.IsBound() && b.VaultID != "" {
		dir, _ := feed.CacheDir()
		c := feed.LoadCache(dir, b.ID, b.VaultID, b.ServerURL)
		for id, n := range c.Notes {
			if filepath.ToSlash(n.Path) == rel {
				return rel, id, nil
			}
		}
	}
	if root == "" {
		return "", "", fmt.Errorf(i18n.T(i18n.CliOpenNoFolder), b.Name, notePath)
	}
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if r, err := filepath.Rel(root, abs); err != nil || strings.HasPrefix(r, "..") {
		return "", "", fmt.Errorf(i18n.T(i18n.CliOpenOutside), notePath)
	}
	n, err := filesystem.ReadNote(abs)
	if err != nil {
		return "", "", fmt.Errorf(i18n.T(i18n.CliOpenNoteNotFound), notePath, b.Name)
	}
	if b.IsBound() && n.ID == "" {
		return "", "", fmt.Errorf(i18n.T(i18n.CliOpenNoID), notePath)
	}
	return rel, n.ID, nil
}
