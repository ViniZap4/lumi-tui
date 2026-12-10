package ui

import (
	"fmt"
	"strings"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/settings"
)

// itemRegistryID binds each screen row (ConfigItem.Key) to its registry
// row (settings/registry.yaml): the registry owns the id, section, label
// and help; the row keeps the TUI's own control and apply code.
var itemRegistryID = map[string]string{
	"on_launch":            "general.on-launch",
	"on_book_open":         "general.on-book-open",
	"language":             "general.language",
	"open_in":              "general.open-in",
	"books_dir":            "general.books-dir",
	"web_origins":          "general.web-origins",
	"mouse":                "general.mouse",
	"theme_mode":           "appearance.theme-mode",
	"dark_theme":           "appearance.theme-dark",
	"light_theme":          "appearance.theme-light",
	"background":           "appearance.background",
	"reduce_motion":        "appearance.reduce-motion",
	"zen":                  "appearance.zen",
	"kind_tones":           "appearance.kind-tones",
	"link_kind_icons":      "appearance.link-kind-icons",
	"default_editor":       "editor.vim",
	"escape":               "editor.escape-sequences",
	"escape_timeout_ms":    "editor.escape-timeout",
	"show_line_numbers":    "editor.line-numbers",
	"vimrc_edit":           "editor.vimrc",
	"vimrc":                "editor.vimrc-enabled",
	"editor":               "editor.external-command",
	"autosave":             "editor.autosave",
	"autosave_ms":          "editor.autosave-ms",
	"clipboard_sync":       "editor.clipboard-sync",
	"cursor_style":         "editor.cursor-style",
	"pane_nav":             "keyboard.pane-nav",
	"show_legend":          "keyboard.legend",
	"link_format":          "books.link-format",
	"show_hidden":          "books.explorer.show-hidden",
	"show_project_folders": "books.explorer.show-project-folders",
	"show_preview":         "books.explorer.show-preview",
	"preview_lines":        "books.explorer.preview-lines",
	"default_search_type":  "books.explorer.search-type",
	"templates_folder":     "books.templates.folder",
	"folder_rules":         "books.rules",
	"task_statuses":        "books.task-statuses",
	"accounts":             "accounts.add",
	"ai_tokens":            "ai.token.create",
}

// legacySectionID maps the section names the rows were built with to
// registry section ids (rows with a registry id take the registry's).
var legacySectionID = map[string]string{
	"geral": "general", "aparencia": "appearance", "editor": "editor", "leitura": "books",
	"teclado": "keyboard", "livros": "books", "sync": "sync", "ia": "ai", "sobre": "about",
}

// itemSectionOverride places the rows the registry does not hold.
var itemSectionOverride = map[string]string{"help": "keyboard"}

// decorateItems gives every row its registry id, section, label and help
// in the UI language, adds a row for every registry setting of this
// platform the screen has no control for, and orders the rows by section
// and registry order.
func (m Model) decorateItems(items []ConfigItem) []ConfigItem {
	reg := settings.Default()
	lang := settingsLang()
	have := map[string]bool{}
	for i := range items {
		it := &items[i]
		it.Section = legacySectionID[it.Section]
		if s, ok := itemSectionOverride[it.Key]; ok {
			it.Section = s
		}
		if id := itemRegistryID[it.Key]; id != "" {
			if row := reg.ByID[id]; row != nil {
				it.ID, it.Section = id, row.Section
				it.Label, it.Help = row.Label[lang], row.Help[lang]
				have[id] = true
			}
		}
		if it.Help == "" {
			it.Help = it.Desc
		}
	}
	for _, row := range reg.Rows {
		if have[row.ID] || row.Hidden || !row.OnPlatform(settingsPlatform) {
			continue
		}
		it := ConfigItem{ID: row.ID, Key: row.ID, Section: row.Section, Label: row.Label[lang], Help: row.Help[lang],
			Kind: ConfigInfo, Keywords: row.ID}
		switch row.Type {
		case "action":
			it.Kind, it.Key = ConfigAction, "accounts" // the only actions here open the accounts screen
		default:
			it.Value = registryDefaultText(row)
			it.Desc = i18n.T(i18n.SetOnlyOnApps)
			if row.HasScope("book") && !row.HasScope("device") {
				it.Desc = i18n.T(i18n.SetDevOnlyBook)
			}
		}
		items = append(items, it)
	}
	secIdx := map[string]int{}
	for i, s := range reg.Sections {
		secIdx[s] = i
	}
	rowIdx := map[string]int{}
	for i, row := range reg.Rows {
		rowIdx[row.ID] = i
	}
	rank := func(it ConfigItem) int {
		if i, ok := rowIdx[it.ID]; ok && it.ID != "" {
			return i
		}
		return 1 << 20
	}
	out := append([]ConfigItem(nil), items...)
	for i := 1; i < len(out); i++ { // stable insertion sort (a few dozen rows)
		for j := i; j > 0; j-- {
			a, b := out[j], out[j-1]
			if secIdx[a.Section] < secIdx[b.Section] || (a.Section == b.Section && rank(a) < rank(b)) {
				out[j], out[j-1] = b, a
				continue
			}
			break
		}
	}
	return out
}

// registryDefaultText is a registry default as the screen shows a value.
func registryDefaultText(row *settings.Row) string {
	switch v := row.Default.(type) {
	case nil:
		return ""
	case bool:
		return onOffLabels()[boolStr(v)]
	case float64:
		return fmt.Sprint(v)
	case string:
		return v
	case []any:
		var parts []string
		for _, e := range v {
			parts = append(parts, fmt.Sprint(e))
		}
		return strings.Join(parts, ", ")
	}
	return fmt.Sprint(row.Default)
}
