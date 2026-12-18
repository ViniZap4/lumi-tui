package ui

// External links on issues in the issue panel (docs/SPEC-PROJECTS.md
// §3.4, registry 1.12.0, LUMI-345). The `links` frontmatter list shows
// as its own section under the properties: one row per item with the
// kind glyph (link.commit, link.pr, link.repo, else link.external), the
// title or the derived label, and the ↗ marker, in the link colour. An
// item that fails the rules (IssueLinkOf) is inert text in ink3: never
// opened. Nothing is ever fetched: the TUI shows no site icon.
//
// Keys on a link row (§3.4): a adds (one box, `<url> [title]`: a valid
// URL has no space, so the rest of the line is the title), Enter opens
// the canonical URL in the system browser, y copies it, e edits its
// title, d d removes it. The grid adds a `+ link` row; the palette has
// "Issue: vincular link externo" for an issue without links.

import (
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

// issueLinkItem is one stored item: its view when valid, else the raw
// text shown inert.
type issueLinkItem struct {
	raw   string
	link  ops.IssueLink
	valid bool
}

// issueLinkItems reads the focused issue's `links` (a lone string is a
// list of one; a map or other values read as nothing).
func (v *p2View) issueLinkItems(r p2Row) []issueLinkItem {
	d := v.details[r.Path]
	if d == nil {
		return nil
	}
	var raw []string
	switch x := d.meta[ops.IssueLinksKey].(type) {
	case string:
		raw = []string{x}
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				raw = append(raw, s)
			}
		}
	}
	out := make([]issueLinkItem, 0, len(raw))
	for _, s := range raw {
		l, ok := ops.IssueLinkOf(s)
		out = append(out, issueLinkItem{raw: s, link: l, valid: ok})
	}
	return out
}

// linkIconID is the icon id of a link kind (§3.4 table).
func linkIconID(kind string) string {
	switch kind {
	case ops.LinkCommit:
		return "link.commit"
	case ops.LinkPR:
		return "link.pr"
	case ops.LinkRepo:
		return "link.repo"
	}
	return "link.external"
}

// linkRowText is one link row: glyph, label, ↗ (link colour); an
// invalid item in ink3.
func linkRowText(it issueLinkItem) string {
	if !it.valid {
		return lipgloss.NewStyle().Foreground(theme.Current.TextDim).Render(oneLine(it.raw))
	}
	st := lipgloss.NewStyle().Foreground(theme.Current.Accent)
	label := it.link.Label
	if it.link.Title != "" {
		label = it.link.Title
	}
	return st.Render(iconGlyph(linkIconID(it.link.Kind)) + " " + oneLine(label) + " ↗")
}

// linkRowItem is the item under a link row.
func (v *p2View) linkRowItem(r p2Row, row p2PRow) (issueLinkItem, bool) {
	items := v.issueLinkItems(r)
	if row.kind != "link" || row.line < 0 || row.line >= len(items) {
		return issueLinkItem{}, false
	}
	return items[row.line], true
}

// p2LinkKey runs a key on a link row (or the grid's `+ link`);
// ok=false lets the panel go on.
func (m Model) p2LinkKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	row, ok := v.panelCur()
	if !ok || (row.kind != "link" && row.kind != "linkadd") {
		return m, nil, false
	}
	pendD := v.panel.dPend
	v.panel.dPend = false
	if row.kind == "linkadd" {
		if key == "a" || key == "enter" {
			return m.p2LinkAdd(v), nil, true
		}
		return m, nil, false
	}
	r, _ := v.cur()
	it, ok := v.linkRowItem(r, row)
	if !ok {
		return m, nil, false
	}
	switch key {
	case "a":
		return m.p2LinkAdd(v), nil, true
	case "enter":
		if !it.valid {
			m.statusMsg = i18n.T(i18n.LinkInert)
			return m, nil, true
		}
		openURLFn(it.link.URL)
		return m, nil, true
	case "y":
		u := it.raw
		if it.valid {
			u = it.link.URL
		}
		if err := projClipboard(u); err != nil {
			return m, m.showToast(i18n.T(i18n.ProjCopyErr, err.Error()), ToastError, 3*time.Second), true
		}
		m.statusMsg = i18n.T(i18n.LinkCopied, u)
		return m, nil, true
	case "e":
		if !it.valid {
			m.statusMsg = i18n.T(i18n.LinkInert)
			return m, nil, true
		}
		m.showInput, m.inputMode, m.inputValue = true, "p2link:title:"+strconv.Itoa(row.line), it.link.Title
		return m, nil, true
	case "d":
		if !pendD {
			v.panel.dPend = true
			return m, nil, true
		}
		u := it.raw
		if it.valid {
			u = it.link.URL
		}
		mm, cmd := m.p2NoteOp(v, r, "issue.link.remove", map[string]any{"url": u}, i18n.T(i18n.LinkRemovedToast))
		return mm, cmd, true
	}
	return m, nil, false
}

// p2LinkAdd opens the add box on the focused issue.
func (m Model) p2LinkAdd(v *p2View) Model {
	if _, ok := v.cur(); !ok {
		m.statusMsg = i18n.T(i18n.LinkNoIssue)
		return m
	}
	m.showInput, m.inputMode, m.inputValue = true, "p2link:add", ""
	return m
}

// issueLinkAddCmd is the palette's "Issue: vincular link externo".
func (m Model) issueLinkAddCmd() (Model, tea.Cmd) {
	v := m.focusedP2()
	if v == nil {
		m.statusMsg = i18n.T(i18n.LinkNoIssue)
		return m, nil
	}
	v.panel.open, v.panel.focus = true, true
	return m.p2LinkAdd(v), nil
}

// p2LinkSubmit runs the add / title boxes. The URL is checked here with
// the shared CanonicalLinkURL, so a refused link never leaves the box.
func (m Model) p2LinkSubmit(v *p2View, mode, value string) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	if idx, ok := strings.CutPrefix(mode, "p2link:title:"); ok {
		i, _ := strconv.Atoi(idx)
		it, ok := v.linkRowItem(r, p2PRow{kind: "link", line: i})
		if !ok || !it.valid {
			return m, nil
		}
		return m.p2NoteOp(v, r, "issue.link.add", map[string]any{"url": it.link.URL, "title": value}, i18n.T(i18n.LinkRetitled))
	}
	url, title, _ := strings.Cut(value, " ")
	if url == "" {
		return m, nil
	}
	if _, reason := ops.CanonicalLinkURL(url); reason != "" {
		k, ok := i18n.LinkReasonKeys[reason]
		if !ok {
			k = i18n.LinkErrMalformed
		}
		return m, m.showToast(i18n.T(k), ToastError, 3*time.Second)
	}
	args := map[string]any{"url": url}
	if t := strings.TrimSpace(title); t != "" {
		args["title"] = t
	}
	return m.p2NoteOp(v, r, "issue.link.add", args, i18n.T(i18n.LinkAdded))
}
