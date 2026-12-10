package main

// `lumi book folder-style <livro>/<pasta> [--tone t] [--icon i] [--inherit=false]
// | --clear` (alias `lumi folder style`) (docs/SPEC-CORES-TIPOS.md §7): sets or clears a folder's
// style in the book settings (explorer.folders). A local book edits its
// .lumi/book.yaml (only the explorer.folders node); a bound book writes
// through the server (PATCH /api/vaults/:vault/settings, vault.manage)
// and refreshes the explorer's cache. Validation is the shared
// ValidateFolderStyles: the whole list is refused with the first error.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/vinizap/lumi/tui-client/folderstyle"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// runBookCmd is `lumi book …`: `folder-style` (SPEC-CORES-TIPOS §7.5),
// anything else is `lumi books …`.
func runBookCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "folder-style" {
		return runFolderStyleCmd(args[1:], stdout, stderr)
	}
	return runBooksCmd(args, stdout, stderr)
}

// runFolderCmd is the alias `lumi folder style …`.
func runFolderCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, i18n.T(i18n.CliUsageFolder))
		return 0
	}
	if args[0] != "style" && args[0] != "estilo" {
		fmt.Fprint(stderr, i18n.T(i18n.CliUsageFolder))
		return exitFor("usage")
	}
	return runFolderStyleCmd(args[1:], stdout, stderr)
}

func runFolderStyleCmd(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help" || args[0] == "help") {
		fmt.Fprint(stdout, i18n.T(i18n.CliUsageFolder))
		return 0
	}
	f, cerr := parseCmdFlags(args, []string{"book", "tone", "icon", "inherit"}, []string{"clear", "no-inherit"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ch, cerr := folderChange(f)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	ref := ""
	if len(f.pos) > 0 {
		ref = f.pos[0]
	}
	t, cerr := resolveOpTarget(f.get("book"), ref, false)
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	rel := strings.Trim(filepath.ToSlash(t.raw), "/")
	if rel == "" || rel == "." {
		return emit(stdout, stderr, f.json, nil, usageErrK(i18n.CliFolderNoPath), nil)
	}
	if t.root != "" {
		if st, err := os.Stat(filepath.Join(t.root, filepath.FromSlash(rel))); err != nil || !st.IsDir() {
			// a bound book's folder may not be pulled here yet: only a
			// local book must hold it
			if !t.remote() {
				return emit(stdout, stderr, f.json, nil, newCliErrK("not_found", i18n.CliFolderNoFolder, nil, quote(rel), t.bookName()), nil)
			}
		}
	}
	var list []folderstyle.Folder
	if t.remote() {
		list, cerr = remoteFolderStyle(t, rel, ch)
	} else {
		list, cerr = localFolderStyle(t.root, rel, ch)
	}
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	entry, styled := folderstyle.Find(list, rel)
	data := map[string]any{"book": t.bookName(), "folder": rel, "style": nil, "folders": folderstyle.Maps(list)}
	if styled {
		data["style"] = folderstyle.Maps([]folderstyle.Folder{entry})[0]
	}
	return emit(stdout, stderr, f.json, data, nil, func(w io.Writer) {
		if !styled {
			fmt.Fprintf(w, i18n.T(i18n.CliFolderCleared), rel)
			return
		}
		var parts []string
		if entry.Tone != "" {
			parts = append(parts, "tone "+entry.Tone)
		}
		if entry.Icon != "" {
			parts = append(parts, "icon "+entry.Icon)
		}
		if entry.Inherit != nil && !*entry.Inherit {
			parts = append(parts, "inherit false")
		}
		fmt.Fprintf(w, i18n.T(i18n.CliFolderStyled), rel, strings.Join(parts, " · "))
	})
}

// folderChange reads the flags into a change (at least one is required).
func folderChange(f *cmdFlags) (folderstyle.Change, *cliErr) {
	var ch folderstyle.Change
	if f.bools["clear"] {
		ch.Clear = true
		return ch, nil
	}
	if v, ok := f.vals["tone"]; ok {
		ch.Tone = &v[len(v)-1]
	}
	if v, ok := f.vals["icon"]; ok {
		ch.Icon = &v[len(v)-1]
	}
	if v, ok := f.vals["inherit"]; ok {
		var b bool
		switch strings.ToLower(v[len(v)-1]) {
		case "true", "sim", "yes", "1":
			b = true
		case "false", "não", "nao", "no", "0":
		default:
			return ch, usageErrK(i18n.CliFolderBadBool, v[len(v)-1])
		}
		ch.Inherit = &b
	}
	if f.bools["no-inherit"] {
		b := false
		ch.Inherit = &b
	}
	if ch.Tone == nil && ch.Icon == nil && ch.Inherit == nil {
		return ch, usageErrK(i18n.CliFolderNoChange)
	}
	return ch, nil
}

func invalidStyle(err error) *cliErr {
	msg := err.Error()
	if errors.Is(err, folderstyle.ErrInvalid) {
		msg = strings.TrimPrefix(msg, folderstyle.ErrInvalid.Error()+"\n")
	}
	return newCliErrK("invalid_args", i18n.FsInvalid, nil, msg)
}

func localFolderStyle(root, rel string, ch folderstyle.Change) ([]folderstyle.Folder, *cliErr) {
	list, err := folderstyle.Apply(folderstyle.ReadLocal(root), rel, ch)
	if err != nil {
		return nil, invalidStyle(err)
	}
	if err := folderstyle.WriteLocal(root, list); err != nil {
		return nil, newCliErrK("internal", i18n.FsInvalid, nil, err.Error())
	}
	return list, nil
}

// remoteFolderStyle reads the server's list, applies the change and
// writes the whole list back (vault.manage).
func remoteFolderStyle(t *opTarget, rel string, ch folderstyle.Change) ([]folderstyle.Folder, *cliErr) {
	s, cerr := bookSession(t.book, "", nil)
	if cerr != nil {
		return nil, cerr
	}
	path := "/api/vaults/" + url.PathEscape(t.book.VaultID) + "/settings"
	type wire struct {
		Explorer struct {
			Folders []map[string]any `json:"folders"`
		} `json:"explorer"`
	}
	status, h, data, cerr := s.do(http.MethodGet, path, nil)
	if cerr != nil {
		return nil, cerr
	}
	if status != http.StatusOK {
		ce, _ := s.failure(status, h, data)
		return nil, ce
	}
	var cur wire
	if err := json.Unmarshal(data, &cur); err != nil {
		return nil, newCliErr("internal", err.Error(), nil)
	}
	list, err := folderstyle.Apply(foldersOf(cur.Explorer.Folders), rel, ch)
	if err != nil {
		return nil, invalidStyle(err)
	}
	status, h, data, cerr = s.do(http.MethodPatch, path, map[string]any{"explorer": map[string]any{"folders": folderstyle.Maps(list)}})
	if cerr != nil {
		return nil, cerr
	}
	if status == http.StatusForbidden {
		return nil, newCliErrK("forbidden", i18n.FsNeedManage, nil)
	}
	if status != http.StatusOK {
		ce, _ := s.failure(status, h, data)
		return nil, ce
	}
	var got wire
	if err := json.Unmarshal(data, &got); err != nil {
		return nil, newCliErr("internal", err.Error(), nil)
	}
	out := foldersOf(got.Explorer.Folders)
	_ = folderstyle.SaveCache(t.book.ID, out)
	return out, nil
}

func foldersOf(raw []map[string]any) []folderstyle.Folder {
	var out []folderstyle.Folder
	for _, e := range raw {
		f := folderstyle.Folder{}
		f.Path, _ = e["path"].(string)
		f.Tone, _ = e["tone"].(string)
		f.Icon, _ = e["icon"].(string)
		if v, ok := e["inherit"].(bool); ok && !v {
			f.Inherit = &v
		}
		out = append(out, f)
	}
	return out
}
