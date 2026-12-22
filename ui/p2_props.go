package ui

// Typed properties in the issue panel (docs/SPEC-PROPRIEDADES.md §7;
// the grid of SPEC-QUADRO-VIVO §11.1: `label value` rows of the set
// properties, opened in place of the properties line). Every row has
// a type from the shared resolver (lumi-spec ops.PropResolve: built-in
// issue fields, the book's `properties:` schema, well-known keys,
// inference) and `e` / Enter opens the editor that type asks for
// (prop_editor.go): a date box read by ops.ParseDateInput with a preview,
// a multi-picker with chips for list / tags / multiselect / multi person
// and note, a single pick with tones for select, a fuzzy note picker
// that writes `.md` paths (never `[[ ]]`), inline text for text and
// number; a checkbox toggles. `a` adds a property, `d d` removes one.
// Built-in fields write through issue.set (lists as {add, remove}),
// every other key through note.meta.set: one minimal meta patch, one
// changeset, `u` undoes it.

import (
	"encoding/json"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/notaline"
	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/attachments"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// PropsInfo reads a book's property schema (`properties:` of the book
// settings) and its members' usernames; main sets it (nil in tests that
// do not need it). A nil result means "could not read" (the view keeps
// what it had); a known-empty one is an empty, non-nil value.
var PropsInfo func(bookID, root string) (schema map[string]any, members []string)

// panelFields are the built-in issue fields with their own labels and
// issue.list values, then propBuiltinExtra the other built-ins: the
// grid's first rows, in this order, when set (SPEC-PROPRIEDADES §7).
var (
	panelFields      = []string{"status", "type", "priority", "assignee", "projects", "cycle", "release", "due"}
	propBuiltinExtra = []string{"start", "target", "labels", "parent", "epic", "est"}
)

// propNoUnset are the built-ins `d d` refuses (SPEC-PROPRIEDADES §9).
var propNoUnset = map[string]bool{"title": true, "type": true, "status": true, "projects": true}

// propMaxNotes bounds the note picker's walk of a book folder.
const propMaxNotes = 20000

// bookNotePaths lists a book folder's markdown notes, book-relative with
// `.md` (hidden folders skipped).
func bookNotePaths(root string) []string {
	if root == "" {
		return nil
	}
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if len(out) >= propMaxNotes {
			return filepath.SkipAll
		}
		if strings.EqualFold(filepath.Ext(p), ".md") && !attachments.IsConflictCopy(d.Name()) {
			if rel, err := filepath.Rel(root, p); err == nil {
				out = append(out, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// frontKeys are a note's top-level frontmatter keys in file order.
func frontKeys(text string) []string {
	y, _, ok := splitFrontmatter(strings.ReplaceAll(text, "\r\n", "\n"))
	if !ok {
		return nil
	}
	var out []string
	for _, l := range strings.Split(y, "\n") {
		if l == "" || l[0] == ' ' || l[0] == '\t' || l[0] == '-' || l[0] == '#' {
			continue
		}
		k, _, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		if k = strings.Trim(strings.TrimSpace(k), `"'`); k != "" && !hasStr(out, k) {
			out = append(out, k)
		}
	}
	return out
}

func (v *p2View) propCtx() ops.PropCtx {
	return ops.PropCtx{Issue: true, Schema: v.propSchema, Notes: v.notes}
}

// propVal is the key's current value on the issue (nil when unset).
func (v *p2View) propVal(r p2Row, k string) any {
	if d := v.details[r.Path]; d != nil && d.meta != nil {
		return d.meta[k]
	}
	switch k {
	case "status":
		return nilIfEmpty(r.Status)
	case "type":
		return nilIfEmpty(r.Type)
	case "priority":
		return nilIfEmpty(r.Priority)
	case "assignee":
		return nilIfEmpty(r.Assignee)
	case "cycle":
		return nilIfEmpty(r.Cycle)
	case "release":
		return nilIfEmpty(r.Release)
	case "due":
		return nilIfEmpty(r.Due)
	case "projects":
		var l []any
		for _, p := range r.Projects {
			l = append(l, p)
		}
		return l
	}
	return nil
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// propDesc is the key's resolved type.
func (v *p2View) propDesc(r p2Row, k string) ops.PropDesc {
	return ops.PropResolve(k, v.propVal(r, k), v.propCtx())
}

// propKeys are the grid's rows (SPEC-QUADRO-VIVO §11.1): the set
// built-ins in their order, then the note's other set keys in file order;
// hidden keys and empty values never show (`a` reaches the rest).
func (v *p2View) propKeys(r p2Row) []string {
	var out []string
	add := func(k string) {
		// an issue's links have their own section (SPEC-PROJECTS §3.4)
		if k != ops.IssueLinksKey && !hasStr(out, k) && !notaline.Empty(v.propVal(r, k)) && v.propDesc(r, k).Type != ops.PropHidden {
			out = append(out, k)
		}
	}
	for _, k := range append(append([]string(nil), panelFields...), propBuiltinExtra...) {
		add(k)
	}
	if d := v.details[r.Path]; d != nil {
		for _, k := range d.keys {
			add(k)
		}
	}
	return out
}

// propStrings reads a value as a list of strings (a scalar is one).
func propStrings(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case []any:
		var out []string
		for _, e := range x {
			if s := propString(e); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return x
	}
	if s := propString(v); s != "" {
		return []string{s}
	}
	return nil
}

func propString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case bool:
		return strconv.FormatBool(x)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// propNoteLabel is how a note reference shows: the resolved note's name.
func (v *p2View) propNoteLabel(s string) string {
	if p, ok := ops.NoteRef(s, v.notes); ok {
		return linkLabel(p)
	}
	return linkLabel(strings.Trim(s, "[]"))
}

// propShow is a value as the row shows it ("" = empty).
func (v *p2View) propShow(desc ops.PropDesc, val any) string {
	switch desc.Type {
	case ops.PropCheckbox:
		if b, ok := val.(bool); ok {
			if b {
				return toned("success", "✓")
			}
			return toned("muted", "✗")
		}
	case ops.PropRaw:
		b, _ := json.Marshal(val)
		return toned("muted", string(b))
	case ops.PropDate, ops.PropDatetime:
		s := propString(val)
		if s != "" && len(s) >= 10 && s[:10] < opsToday() {
			return toned("warning", s)
		}
		return s
	}
	var parts []string
	for _, s := range propStrings(val) {
		switch desc.Type {
		case ops.PropTags:
			parts = append(parts, toned("accent", "#"+strings.TrimPrefix(s, "#")))
		case ops.PropNote:
			parts = append(parts, v.propNoteLabel(s))
		case ops.PropPerson:
			parts = append(parts, "@"+strings.TrimPrefix(s, "@"))
		case ops.PropSelect:
			parts = append(parts, toned(v.optionTone(desc, s), v.optionLabel(desc, s)))
		default:
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

// propLabel is a row's label: the built-in's name, else the key.
func propLabel(k string) string {
	if hasStr(panelFields, k) {
		return fieldLabel(k)
	}
	return k
}

// optionTone is a select value's tone (registry fields; schema options have none).
func (v *p2View) optionTone(desc ops.PropDesc, s string) string {
	switch {
	case hasStr(desc.Options, "registry:priority"):
		return map[string]string{"p0": "danger", "p1": "warning", "p2": "info", "p3": "muted"}[strings.ToLower(s)]
	case hasStr(desc.Options, "registry:issue_types"):
		for _, t := range v.types {
			if t.ID == s || strings.EqualFold(t.Name, s) {
				if t.Tone != "" && !strings.HasPrefix(t.Tone, "#") {
					return t.Tone
				}
			}
		}
	}
	return ""
}

// optionLabel is a select value's name (registry types show their name).
func (v *p2View) optionLabel(desc ops.PropDesc, s string) string {
	if hasStr(desc.Options, "registry:issue_types") {
		for _, t := range v.types {
			if t.ID == s {
				return t.Name
			}
		}
	}
	return s
}

// --- suggestions ---------------------------------------------------------------------------

// propUsed are the values the loaded issues use for keys (most used first).
func (v *p2View) propUsed(keys ...string) []string {
	n := map[string]int{}
	for _, d := range v.details {
		if d == nil {
			continue
		}
		for _, k := range keys {
			for _, s := range propStrings(d.meta[k]) {
				n[s]++
			}
		}
	}
	out := make([]string, 0, len(n))
	for s := range n {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if n[out[i]] != n[out[j]] {
			return n[out[i]] > n[out[j]]
		}
		return out[i] < out[j]
	})
	return out
}

// propSuggestions are the editor's suggestions for a key (SPEC-PROPRIEDADES §3).
func (v *p2View) propSuggestions(k string, desc ops.PropDesc) (items []propSugg, strict bool) {
	seen := map[string]bool{}
	add := func(value, label, tone string) {
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		items = append(items, propSugg{value: value, label: label, tone: tone})
	}
	var schemaOpts []string
	for _, o := range desc.Options {
		if !strings.HasPrefix(o, "registry:") {
			schemaOpts = append(schemaOpts, o)
		}
	}
	switch {
	case hasStr(desc.Options, "registry:issue_types"):
		for _, t := range v.types {
			add(t.ID, t.Name, v.optionTone(desc, t.ID))
		}
		return items, true
	case hasStr(desc.Options, "registry:priority"):
		for _, p := range []string{"p0", "p1", "p2", "p3"} {
			add(p, p, v.optionTone(desc, p))
		}
		return items, true
	}
	switch desc.Type {
	case ops.PropSelect, ops.PropMultiselect, ops.PropList:
		for _, o := range schemaOpts {
			add(o, o, "")
		}
		strict = len(schemaOpts) > 0 && desc.Type != ops.PropList
		if !strict {
			for _, s := range v.propUsed(k) {
				add(s, s, "")
			}
		}
	case ops.PropTags:
		for _, s := range v.propUsed("tags", "labels") {
			s = strings.TrimPrefix(s, "#")
			add(s, "#"+s, "accent")
		}
	case ops.PropPerson:
		for _, u := range v.members {
			add(u, "@"+u, "")
		}
		for _, s := range v.propUsed("assignee", k) {
			s = strings.TrimPrefix(s, "@")
			add(s, "@"+s, "")
		}
		for _, r := range v.rows {
			add(strings.TrimPrefix(r.Assignee, "@"), "@"+strings.TrimPrefix(r.Assignee, "@"), "")
		}
	case ops.PropNote:
		strict = true // a note value is a note of the book
		var paths []string
		switch k {
		case "projects":
			for _, p := range v.projects {
				paths = append(paths, p.Path)
			}
		case "parent", "epic":
			for _, r := range v.rows {
				paths = append(paths, r.Path)
			}
		}
		paths = append(paths, v.notes...)
		for _, p := range paths {
			if p == "" {
				continue
			}
			if !strings.HasSuffix(strings.ToLower(p), ".md") {
				p += ".md"
			}
			add(p, linkLabel(p)+"  "+p, "")
		}
	}
	return items, strict
}

// --- editing -------------------------------------------------------------------------------

// p2PropEdit is `e` / Enter on a property row.
func (m Model) p2PropEdit(v *p2View, key string) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	return m.p2PropEditRow(v, r, key)
}

// p2PropEditRow opens key's editor on issue r. The editor keeps r's path:
// its commit writes to that issue whatever the cursor does meanwhile.
func (m Model) p2PropEditRow(v *p2View, r p2Row, key string) (Model, tea.Cmd) {
	desc := v.propDesc(r, key)
	if desc.ReadOnly || desc.Type == ops.PropHidden {
		m.statusMsg = i18n.T(i18n.PropReadOnly, key)
		return m, nil
	}
	if ops.PropRoute(key, true) == ops.RouteMetaSet && v.details[r.Path] == nil {
		m.statusMsg = i18n.T(i18n.PropNoBook)
		return m, nil
	}
	if key == "status" {
		// the flow-aware "mover para" (SPEC-QUADRO-VIVO §4.3): issue.move
		return m.p2MovePicker(v, r, nil)
	}
	old := v.propVal(r, key)
	title := propLabel(key) + " · " + desc.Type
	path := r.Path
	commit := func(m Model, val any) (tea.Model, tea.Cmd) { return m.p2PropWriteNow(v, path, key, desc, val, old) }
	switch desc.Type {
	case ops.PropCheckbox:
		b, _ := old.(bool)
		return m.p2PropWrite(v, r, key, desc, !b, old)
	case ops.PropDate, ops.PropDatetime:
		m.propEd = &propEditor{title: title, kind: peDate, box: propString(old), withTime: desc.Type == ops.PropDatetime, commit: commit}
	case ops.PropText, ops.PropNumber:
		m.propEd = &propEditor{title: title, kind: peText, box: propString(old), number: desc.Type == ops.PropNumber, commit: commit}
	default:
		items, strict := v.propSuggestions(key, desc)
		multi := desc.Multi || desc.Type == ops.PropList || desc.Type == ops.PropTags || desc.Type == ops.PropMultiselect
		e := &propEditor{title: title, kind: pePick, multi: multi, strict: strict, items: items, commit: commit}
		cur := propStrings(old)
		if desc.Type == ops.PropNote {
			for i, s := range cur {
				if p, ok := ops.NoteRef(s, v.notes); ok {
					cur[i] = p
				}
			}
		}
		if desc.Type == ops.PropPerson || desc.Type == ops.PropTags {
			for i, s := range cur {
				cur[i] = strings.TrimLeft(s, "@#")
			}
		}
		if multi {
			e.chips = cur
		} else if len(cur) == 1 {
			for i, it := range e.filtered() {
				if it.value == cur[0] {
					e.cur = i
				}
			}
		}
		m.propEd = e
	}
	return m, nil
}

// p2PropWriteNow writes from an editor to the issue it opened on (path);
// when a reload took that issue out of the view, nothing is written.
func (m Model) p2PropWriteNow(v *p2View, path, key string, desc ops.PropDesc, val, old any) (tea.Model, tea.Cmd) {
	r, ok := v.rowByPath(path)
	if !ok {
		m.statusMsg = i18n.T(i18n.PropRowGone)
		return m, nil
	}
	return m.p2PropWrite(v, r, key, desc, val, old)
}

// rowByPath is the loaded issue at path (list or tree rows).
func (v *p2View) rowByPath(path string) (p2Row, bool) {
	for _, rows := range [][]p2Row{v.rows, v.tree} {
		for _, r := range rows {
			if r.Path == path {
				return r, true
			}
		}
	}
	return p2Row{}, false
}

// propWireValue is an editor's value in the shape SPEC-PROPRIEDADES §4
// writes: the username for a person field issue.set writes (`assignee`),
// `@user` for other person keys, tags without `#`, notes as `.md` paths;
// nil clears.
func propWireValue(key string, desc ops.PropDesc, val any) any {
	viaIssue := ops.PropRoute(key, true) == ops.RouteIssueSet
	conv := func(s string) string {
		switch desc.Type {
		case ops.PropTags:
			return strings.TrimPrefix(s, "#")
		case ops.PropPerson:
			s = strings.TrimPrefix(s, "@")
			if viaIssue {
				return s
			}
			return "@" + s
		}
		return s
	}
	switch x := val.(type) {
	case []string:
		if len(x) == 0 {
			return nil
		}
		out := make([]any, len(x))
		for i, s := range x {
			out[i] = conv(s)
		}
		return out
	case string:
		if x == "" {
			return nil
		}
		return conv(x)
	}
	return val
}

// propTypeNew types the inline text written to a key that has no value
// and no type yet (SPEC-PROPRIEDADES §9): ops.PropCoerce reads it as
// inference would (a bool, a number, else the trimmed text). An existing
// text value stays text.
func propTypeNew(desc ops.PropDesc, old, val any) any {
	s, ok := val.(string)
	if !ok || desc.Source != "default" || len(propStrings(old)) > 0 {
		return val
	}
	return ops.PropCoerce(s)
}

// p2PropWrite is one write of one key on one issue: issue.set for the
// built-in fields it takes (ops.PropRoute; lists as {add, remove}),
// note.meta.set otherwise.
func (m Model) p2PropWrite(v *p2View, r p2Row, key string, desc ops.PropDesc, val, old any) (Model, tea.Cmd) {
	val = propWireValue(key, desc, propTypeNew(desc, old, val))
	if ops.PropRoute(key, true) == ops.RouteIssueSet {
		value := val
		if key == "labels" || key == "projects" {
			was, now := propStrings(old), propStrings(val)
			if desc.Type == ops.PropNote {
				for i, s := range was {
					if p, ok := ops.NoteRef(s, v.notes); ok {
						was[i] = p
					}
				}
			}
			var add, remove []any
			for _, s := range now {
				if !hasStr(was, s) {
					add = append(add, s)
				}
			}
			for _, s := range was {
				if !hasStr(now, s) {
					remove = append(remove, s)
				}
			}
			if len(add) == 0 && len(remove) == 0 {
				return m, nil
			}
			delta := map[string]any{}
			if len(add) > 0 {
				delta["add"] = add
			}
			if len(remove) > 0 {
				delta["remove"] = remove
			}
			value = delta
		}
		return m.p2Each(v, "", []p2Row{r}, "issue.set", func(r p2Row) map[string]any {
			return map[string]any{"issue": r.ref(), "field": key, "value": value}
		})
	}
	args := map[string]any{"set": map[string]any{key: val}}
	if val == nil {
		if old == nil {
			return m, nil
		}
		args = map[string]any{"unset": []any{key}}
	}
	return m.p2NoteOp(v, r, "note.meta.set", args, "")
}

// p2PropRemove is `d d` on a property row.
func (m Model) p2PropRemove(v *p2View, key string) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	desc := v.propDesc(r, key)
	if propNoUnset[key] || desc.ReadOnly {
		return m, m.showToast(i18n.T(i18n.PropCantRemove, propLabel(key)), ToastInfo, 3*time.Second)
	}
	old := v.propVal(r, key)
	if old == nil {
		return m, nil
	}
	if ops.PropRoute(key, true) == ops.RouteMetaSet && v.details[r.Path] == nil {
		m.statusMsg = i18n.T(i18n.PropNoBook)
		return m, nil
	}
	mm, cmd := m.p2PropWrite(v, r, key, desc, nil, old)
	mm.statusMsg = i18n.T(i18n.PropRemoved, propLabel(key))
	return mm, cmd
}

// p2PropAdd is `a` on the grid: a key box with suggestions (the empty
// built-ins first, so hiding them loses nothing, then the schema's keys
// the note lacks, then keys other issues use), then that key's typed
// editor.
func (m Model) p2PropAdd(v *p2View) (Model, tea.Cmd) {
	r, ok := v.cur()
	if !ok {
		return m, nil
	}
	if v.details[r.Path] == nil {
		m.statusMsg = i18n.T(i18n.PropNoBook)
		return m, nil
	}
	have := v.propKeys(r)
	var items []propSugg
	seen := map[string]bool{}
	add := func(k string) {
		if seen[k] || hasStr(have, k) || k == ops.IssueLinksKey || ops.PropResolve(k, nil, v.propCtx()).Type == ops.PropHidden {
			return
		}
		seen[k] = true
		items = append(items, propSugg{value: k, label: k})
	}
	for _, k := range append(append([]string(nil), panelFields...), propBuiltinExtra...) {
		add(k)
	}
	var schemaKeys []string
	for k := range v.propSchema {
		schemaKeys = append(schemaKeys, k)
	}
	sort.Strings(schemaKeys)
	for _, k := range schemaKeys {
		add(k)
	}
	n := map[string]int{}
	for _, d := range v.details {
		if d != nil {
			for _, k := range d.keys {
				n[k]++
			}
		}
	}
	var used []string
	for k := range n {
		used = append(used, k)
	}
	sort.Slice(used, func(i, j int) bool {
		if n[used[i]] != n[used[j]] {
			return n[used[i]] > n[used[j]]
		}
		return used[i] < used[j]
	})
	for _, k := range used {
		add(k)
	}
	path := r.Path
	m.propEd = &propEditor{title: i18n.T(i18n.PropAddTitle), kind: peKey, items: items,
		commit: func(m Model, val any) (tea.Model, tea.Cmd) {
			k, _ := val.(string)
			if k == "" {
				return m, nil
			}
			// the panel must still show the issue the key box opened on
			r, ok := v.cur()
			if !ok || r.Path != path {
				m.statusMsg = i18n.T(i18n.PropRowGone)
				return m, nil
			}
			if !ops.MetaKeys[k] && !ops.UserPropKey(k) || ops.PropResolve(k, nil, v.propCtx()).Type == ops.PropHidden {
				m.statusMsg = i18n.T(i18n.PropBadKey, k)
				return m, nil
			}
			keys := v.propKeys(r)
			if !hasStr(keys, k) {
				// the row appears with the value; the cursor goes there after the write
				v.panel.row = len(v.panelRows())
			} else {
				for i, row := range v.panelRows() {
					if row.kind == "field" && row.field == k {
						v.panel.row = i
					}
				}
			}
			return m.p2PropEditRow(v, r, k)
		}}
	return m, nil
}

// propRowKey is the panel row's property key ("" when it is not one).
func propRowKey(row p2PRow) string {
	if row.kind == "field" {
		return row.field
	}
	return ""
}

// p2PropKey runs a property-row key (Enter / e / a / d d); ok=false lets
// the panel go on.
func (m Model) p2PropKey(v *p2View, key string) (Model, tea.Cmd, bool) {
	row, ok := v.panelCur()
	pendD := v.panel.dPend
	v.panel.dPend = false
	if !ok || propRowKey(row) == "" {
		return m, nil, false
	}
	switch key {
	case "e", "enter":
		mm, cmd := m.p2PropEdit(v, row.field)
		return mm, cmd, true
	case "a":
		mm, cmd := m.p2PropAdd(v)
		return mm, cmd, true
	case "d":
		if pendD {
			mm, cmd := m.p2PropRemove(v, row.field)
			return mm, cmd, true
		}
		v.panel.dPend = true
		return m, nil, true
	}
	return m, nil, false
}

// propDatePreview is the date box's preview line ("" while empty).
func propDatePreview(box string, withTime bool) (string, bool) {
	s := strings.TrimSpace(box)
	if s == "" {
		return i18n.T(i18n.PropDateClear), true
	}
	got, ok := ops.ParseDateInput(s, opsToday(), withTime)
	if !ok {
		return i18n.T(i18n.PropBadDate, s), false
	}
	t, err := time.Parse("2006-01-02", got[:10])
	if err != nil {
		return got, true
	}
	out := "→ " + i18n.WeekdayDayMonth(t)
	if len(got) > 10 {
		out += " " + got[11:]
	}
	return out + "  " + got, true
}

// propNumber reads a number box (`,` as `.`).
func propNumber(s string) (any, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, false
	}
	return f, true
}

// parseDateInput is the shared typed-date reader (tests may pin it).
var parseDateInput = ops.ParseDateInput
