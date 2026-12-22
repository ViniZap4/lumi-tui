package ui

import (
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/settings"
)

// The one-screen settings model (docs/SPEC-SETTINGS.md §7, SPEC-KEYMAP
// §4.7): registry sections on the left, rows on the right, search per
// §7.1, deep links per §7.8, undo/redo, inline-confirmed resets.

// settingsState is the screen's own state.
type settingsState struct {
	filter    string
	filtering bool // typing the filter
	editing   bool // typing a value (ConfigInput)
	edit      string
	editErr   string
	flash     string // "salvo · Tema escuro: nord"
	flashErr  bool

	secFocus bool           // the section list has the focus (else the rows)
	stepper  bool           // the inline number stepper is open
	count    string         // pending count ("3" of 3j)
	prefix   string         // pending chord prefix ("g")
	space    bool           // Space leader pending
	confirm  *settingsAsk   // inline reset confirm
	undo     []settingsUnit // session-long, cleared on close
	redo     []settingsUnit
	hl       string // registry id a deep link highlights
}

// settingsChange is one value change (ConfigItem.Key, old, new). A theme
// row can also go to or come from having no choice (oldUnset, newUnset).
type settingsChange struct {
	key, old, new      string
	oldUnset, newUnset bool
}

// settingsUnit is one undo step (a reset of a section is one unit).
type settingsUnit []settingsChange

// settingsAsk is the inline confirm of a reset.
type settingsAsk struct {
	section string // "" for one row
	rows    []int  // item indexes to reset
	label   string
}

// settingsLang is the registry language tag of the UI language.
func settingsLang() string {
	if i18n.IsPT() {
		return "pt-BR"
	}
	return "en"
}

// settingsPlatform is the registry platform of this client.
const settingsPlatform = "tui"

// enterConfig opens settings on the first section.
func (m *Model) enterConfig() { m.enterConfigLink("") }

// enterConfigAt opens settings on an ex argument (`:settings editor.vim`).
func (m *Model) enterConfigAt(arg string) {
	input := ":settings"
	if a := strings.TrimSpace(arg); a != "" {
		input += " " + a
	}
	m.enterConfigLink(input)
}

// enterConfigLink resolves a deep link (§7.8) and opens the screen on it.
// An invalid link opens nothing.
func (m *Model) enterConfigLink(input string) {
	link := settings.Link{Target: "root"}
	if input != "" {
		link = settings.ResolveLink(settings.Default(), input, settingsPlatform)
	}
	if link.Target == "invalid" {
		return
	}
	cfg := config.Load()
	m.configCfg = cfg
	m.set = settingsState{secFocus: true}
	m.overlayBeforeConfig = m.floatExp
	if m.floatExp {
		m.closeOverlay()
	}
	if m.start != nil {
		m.start.beforeConfig = m.viewMode == ViewStart
	}
	m.viewMode = ViewConfig
	m.configItems = m.buildConfigItems(cfg)
	m.configCursor = 0
	switch link.Target {
	case "section":
		m.configCursor = m.firstInSection(link.Section)
		m.set.secFocus = false
	case "row":
		for i, it := range m.configItems {
			if it.ID == link.ID {
				m.configCursor = i
			}
		}
		m.set.secFocus = false
		m.set.hl = link.ID
	}
	if link.Notice != "" {
		m.set.flash, m.set.flashErr = i18n.T(i18n.SetUnknownSetting), true
	}
	if link.Target == "section" || link.Notice != "" {
		if link.Section != "" {
			m.configCursor = m.firstInSection(link.Section)
			m.set.secFocus = false
		}
	}
}

// settingsSecIDs are the sections with rows, in registry order.
func (m Model) settingsSecIDs() []string {
	have := map[string]bool{}
	for _, it := range m.configItems {
		have[it.Section] = true
	}
	var out []string
	for _, s := range settings.Default().Sections {
		if have[s] {
			out = append(out, s)
		}
	}
	return out
}

func sectionLabel(id string) string {
	if l, ok := settings.SectionLabels[id]; ok {
		return l[settingsLang()]
	}
	return id
}

// settingsSection is the section of the focused row.
func (m Model) settingsSection() string {
	if m.configCursor >= 0 && m.configCursor < len(m.configItems) {
		return m.configItems[m.configCursor].Section
	}
	if ids := m.settingsSecIDs(); len(ids) > 0 {
		return ids[0]
	}
	return ""
}

func (m Model) firstInSection(id string) int {
	for i, it := range m.configItems {
		if it.Section == id {
			return i
		}
	}
	return 0
}

func (m Model) itemIndex(key string) int {
	for i, it := range m.configItems {
		if it.Key == key {
			return i
		}
	}
	return -1
}

// settingsModified counts the rows of a section that differ from the default.
func (m Model) settingsModified(sec string) int {
	n := 0
	for _, it := range m.configItems {
		if it.Section == sec && m.resettable(it) {
			n++
		}
	}
	return n
}

// settingsVisible is the rows the right pane lists: the focused section's,
// or every match of the search (display order: section, tier, registry).
func (m Model) settingsVisible() []int {
	if q := strings.TrimSpace(m.set.filter); q != "" {
		return m.settingsMatches(q)
	}
	sec := m.settingsSection()
	var out []int
	for i, it := range m.configItems {
		if it.Section == sec {
			out = append(out, i)
		}
	}
	return out
}

// settingsMatches is SPEC-SETTINGS §7.1 over the registry rows, plus a
// plain word match for the rows the registry does not hold.
func (m Model) settingsMatches(q string) []int {
	byID := map[string]int{}
	for i, it := range m.configItems {
		if it.ID != "" {
			byID[it.ID] = i
		}
	}
	var out []int
	for _, id := range settings.Search(settings.Default(), q, settingsLang(), settingsPlatform) {
		if i, ok := byID[id]; ok {
			out = append(out, i)
		}
	}
	words := strings.Fields(settings.Fold(q))
	var extra []int
	for i, it := range m.configItems {
		if it.ID != "" {
			continue
		}
		hay := settings.Fold(it.Label + " " + it.Key + " " + it.Keywords + " " + it.Desc + " " + it.display())
		ok := true
		for _, w := range words {
			if !strings.Contains(hay, w) {
				ok = false
				break
			}
		}
		if ok {
			extra = append(extra, i)
		}
	}
	if len(extra) > 0 {
		secIdx := map[string]int{}
		for i, s := range settings.Default().Sections {
			secIdx[s] = i
		}
		out = append(out, extra...)
		sortStable(out, func(a, b int) bool {
			return secIdx[m.configItems[a].Section] < secIdx[m.configItems[b].Section]
		})
	}
	return out
}

func sortStable(xs []int, less func(a, b int) bool) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && less(xs[j], xs[j-1]); j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}

// settingsMoveBy moves the focus d places in the list that has it: the
// sections, or the visible rows (clamped, not wrapped).
func (m *Model) settingsMoveBy(d int) {
	if m.set.secFocus && m.set.filter == "" {
		secs := m.settingsSecIDs()
		if len(secs) == 0 {
			return
		}
		pos := 0
		for i, s := range secs {
			if s == m.settingsSection() {
				pos = i
			}
		}
		m.configCursor = m.firstInSection(secs[clamp(pos+d, 0, len(secs)-1)])
		return
	}
	vis := m.settingsVisible()
	if len(vis) == 0 {
		return
	}
	pos := indexOf(vis, m.configCursor)
	if pos < 0 {
		m.configCursor = vis[0]
		return
	}
	m.configCursor = vis[clamp(pos+d, 0, len(vis)-1)]
}

// settingsEnd jumps to the first or last entry of the focused list.
func (m *Model) settingsEnd(top bool) {
	d := 1 << 20
	if top {
		d = -d
	}
	m.settingsMoveBy(d)
}

// settingsStepMatch is n/N: the next/previous search match (wrapping).
func (m *Model) settingsStepMatch(d int) {
	if strings.TrimSpace(m.set.filter) == "" {
		return
	}
	vis := m.settingsVisible()
	if len(vis) == 0 {
		return
	}
	pos := indexOf(vis, m.configCursor)
	if pos < 0 {
		m.configCursor = vis[0]
		return
	}
	m.configCursor = vis[((pos+d)%len(vis)+len(vis))%len(vis)]
}

func (m *Model) configMoveDown() { m.settingsMoveBy(1) }
func (m *Model) configMoveUp()   { m.settingsMoveBy(-1) }

// settingsHalf is a half page of rows (a row takes two lines).
func (m Model) settingsHalf() int { return max(1, (m.contentHeight()-8)/4) }

func (m Model) updateConfig(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	switch {
	case m.set.editing:
		return m.updateSettingsEdit(msg)
	case m.set.filtering:
		return m.updateSettingsFilter(msg)
	case m.set.confirm != nil:
		return m.updateSettingsConfirm(key)
	case m.set.space:
		m.set.space = false
		switch key {
		case " ":
			m.openPalette("")
		case ";":
			m.openPalette(";")
		case "[", "]":
			return m.navMove(map[string]int{"[": -1, "]": 1}[key])
		}
		return m, nil
	case m.set.stepper:
		return m.updateSettingsStepper(key)
	}
	// any key but a value change clears the "salvo" line
	m.set.flash, m.set.flashErr, m.set.hl = "", false, ""

	// counts (3j) and the g prefix
	if len(key) == 1 && ((key[0] >= '1' && key[0] <= '9') || (key[0] == '0' && m.set.count != "")) && m.set.prefix == "" {
		m.set.count += key
		return m, nil
	}
	n := 1
	if c, err := strconv.Atoi(m.set.count); err == nil && c > 0 {
		n = c
	}
	if m.set.prefix == "g" {
		m.set.prefix, m.set.count = "", ""
		if key == "g" {
			m.settingsEnd(true)
		}
		return m, nil
	}
	m.set.count = ""

	switch key {
	case "g":
		m.set.prefix = "g"
		m.set.count = strconv.Itoa(n)
		if n == 1 {
			m.set.count = ""
		}
	case "G", "end":
		m.settingsEnd(false)
	case "home":
		m.settingsEnd(true)
	case "j", "down":
		m.settingsMoveBy(n)
	case "k", "up":
		m.settingsMoveBy(-n)
	case "ctrl+d":
		m.settingsMoveBy(m.settingsHalf())
	case "ctrl+u":
		m.settingsMoveBy(-m.settingsHalf())
	case "h", "left":
		if m.set.filter == "" {
			m.set.secFocus = true
		}
	case "l", "right", "enter":
		return m.settingsChange()
	case "/":
		m.set.filtering = true
		m.set.secFocus = false
	case "n":
		m.settingsStepMatch(1)
	case "N":
		m.settingsStepMatch(-1)
	case "u":
		return m.settingsUndo()
	case "ctrl+r":
		return m.settingsRedo()
	case "R":
		return m.settingsAskReset()
	case "tab", "shift+tab":
		m.set.flash = i18n.T(i18n.SetScopeNote)
	case " ":
		m.set.space = true
	case "?":
		m.showHelp, m.helpScroll = true, 0
	case "esc":
		if m.set.filter != "" {
			m.set.filter = ""
			return m, nil
		}
		return m.closeConfig()
	case ",":
		return m.closeConfig()
	}
	return m, nil
}

// settingsChange is l / Right / Enter: enter the section, or change the
// focused row (toggle, cycle, open the stepper, edit, run).
func (m Model) settingsChange() (tea.Model, tea.Cmd) {
	if m.set.secFocus && m.set.filter == "" {
		m.set.secFocus = false
		return m, nil
	}
	i := m.configCursor
	if i < 0 || i >= len(m.configItems) || (m.set.filter != "" && indexOf(m.settingsVisible(), i) < 0) {
		return m, nil
	}
	it := m.configItems[i]
	switch it.Kind {
	case ConfigCycle, ConfigToggle:
		return m.settingsCommit(i, cycleOption(it.Options, it.Value, 1), i18n.T(i18n.SetSaved))
	case ConfigNumber:
		m.set.stepper = true
		return m, nil
	case ConfigInput:
		m.set.editing, m.set.edit = true, it.Value
		return m, nil
	case ConfigAction:
		return m.settingsAction(it.Key)
	}
	return m, nil
}

// updateSettingsStepper is the open number stepper: h l - + step, H L step
// by ten, Enter or Esc close.
func (m Model) updateSettingsStepper(key string) (tea.Model, tea.Cmd) {
	m.set.flash, m.set.flashErr = "", false
	n := 0
	switch key {
	case "h", "left", "-":
		n = -1
	case "l", "right", "+", "=":
		n = 1
	case "H":
		n = -10
	case "L":
		n = 10
	case "esc", "enter":
		m.set.stepper = false
		return m, nil
	}
	if n == 0 {
		return m, nil
	}
	i := m.configCursor
	it := m.configItems[i]
	cur, _ := strconv.Atoi(it.Value)
	v := strconv.Itoa(clamp(cur+n*max(1, it.Step), it.Min, it.Max))
	return m.settingsCommit(i, v, i18n.T(i18n.SetSaved))
}

// settingsCommit stores v on row i, saves, records the undo step and
// confirms.
func (m Model) settingsCommit(i int, v, verb string) (tea.Model, tea.Cmd) {
	old := m.configItems[i].Value
	if old == v {
		return m, nil
	}
	unset := m.themeUnset(m.configItems[i].Key)
	cmd, err := m.settingsSetValue(i, v, false)
	it := m.configItems[m.configCursor]
	if err != nil {
		m.rebuildConfigItems(it.Key) // what is really set
		m.set.flash, m.set.flashErr = i18n.T(i18n.SetSaveFailed)+err.Error(), true
		return m, cmd
	}
	ch := settingsChange{key: m.configItems[i].Key, old: old, new: v, oldUnset: unset}
	if n := len(m.set.undo); m.set.stepper && n > 0 && len(m.set.undo[n-1]) == 1 && m.set.undo[n-1][0].key == ch.key {
		// one stepper session is one undo step
		prev := append(settingsUnit{}, m.set.undo[n-1]...)
		prev[0].new = v
		m.set.undo = append(append([]settingsUnit{}, m.set.undo[:n-1]...), prev)
	} else {
		m.set.undo = append(append([]settingsUnit{}, m.set.undo...), settingsUnit{ch})
	}
	m.set.redo = nil
	if ch.key == "language" {
		verb = i18n.T(i18n.SetSaved) // the screen speaks the new language, so does the flash
	}
	m.set.flash = verb + " · " + it.Label + ": " + it.display()
	return m, cmd
}

// themeUnset reports a theme row the person never chose.
func (m *Model) themeUnset(key string) bool {
	return (key == "dark_theme" || key == "light_theme") && m.configCfg != nil && !m.configCfg.ThemeChosen(key == "dark_theme")
}

// resettable: a row off its default, or a theme chosen that happens to be
// the default (a reset forgets the choice).
func (m *Model) resettable(it ConfigItem) bool {
	return it.modified() || (it.Key == "dark_theme" || it.Key == "light_theme") && !m.themeUnset(it.Key)
}

// settingsSetValue applies a value to row i (no undo bookkeeping); reset
// takes a theme row back to having no choice.
func (m *Model) settingsSetValue(i int, v string, reset bool) (tea.Cmd, error) {
	key := m.configItems[i].Key
	m.configItems[i].Value = v
	if reset && (key == "dark_theme" || key == "light_theme") {
		return nil, m.resetTheme(key)
	}
	cmd, err := m.applyConfigChange(key, v)
	if key == "theme_mode" || key == "vimrc" || key == "language" {
		// the theme lists / vimrc summary / labels follow the change
		m.rebuildConfigItems(key)
	}
	return cmd, err
}

// rebuildConfigItems rebuilds the rows, keeping the focus on key.
func (m *Model) rebuildConfigItems(key string) {
	m.configItems = m.buildConfigItems(m.configCfg)
	if j := m.itemIndex(key); j >= 0 {
		m.configCursor = j
	}
	m.configCursor = clamp(m.configCursor, 0, len(m.configItems)-1)
}

// settingsUndo is `u`: the last change of this session.
func (m Model) settingsUndo() (tea.Model, tea.Cmd) {
	if len(m.set.undo) == 0 {
		m.set.flash = i18n.T(i18n.SetNothingToUndo)
		return m, nil
	}
	n := len(m.set.undo)
	unit := m.set.undo[n-1]
	m.set.undo = append([]settingsUnit{}, m.set.undo[:n-1]...)
	m.set.redo = append(append([]settingsUnit{}, m.set.redo...), unit)
	return m.settingsReplay(unit, true, i18n.T(i18n.SetUndone))
}

// settingsRedo is Ctrl-r.
func (m Model) settingsRedo() (tea.Model, tea.Cmd) {
	if len(m.set.redo) == 0 {
		m.set.flash = i18n.T(i18n.SetNothingToRedo)
		return m, nil
	}
	n := len(m.set.redo)
	unit := m.set.redo[n-1]
	m.set.redo = append([]settingsUnit{}, m.set.redo[:n-1]...)
	m.set.undo = append(append([]settingsUnit{}, m.set.undo...), unit)
	return m.settingsReplay(unit, false, i18n.T(i18n.SetRedone))
}

// settingsReplay applies a unit backwards (undo) or forwards (redo).
func (m Model) settingsReplay(unit settingsUnit, back bool, verb string) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	last := -1
	for k := range unit {
		c := unit[k]
		if back {
			c = unit[len(unit)-1-k]
		}
		i := m.itemIndex(c.key)
		if i < 0 {
			continue
		}
		v, unset := c.new, c.newUnset
		if back {
			v, unset = c.old, c.oldUnset
		}
		cmd, err := m.settingsSetValue(i, v, unset)
		if err != nil {
			m.set.flash, m.set.flashErr = i18n.T(i18n.SetSaveFailed)+err.Error(), true
		}
		cmds = append(cmds, cmd)
		last = m.itemIndex(c.key)
	}
	if last >= 0 {
		m.configCursor = last
		if m.set.filter == "" {
			m.set.secFocus = false
		}
		it := m.configItems[last]
		if !m.set.flashErr {
			m.set.flash = verb + " · " + it.Label + ": " + it.display()
		}
	}
	return m, tea.Batch(cmds...)
}

// settingsAskReset is `R`: ask before resetting the focused row, or the
// section when the section list has the focus.
func (m Model) settingsAskReset() (tea.Model, tea.Cmd) {
	if m.set.secFocus && m.set.filter == "" {
		sec := m.settingsSection()
		var rows []int
		for i, it := range m.configItems {
			if it.Section == sec && it.modified() {
				rows = append(rows, i)
			}
		}
		if len(rows) == 0 {
			m.set.flash = i18n.T(i18n.SetNothingToReset)
			return m, nil
		}
		m.set.confirm = &settingsAsk{section: sec, rows: rows, label: sectionLabel(sec)}
		return m, nil
	}
	i := m.configCursor
	if i < 0 || i >= len(m.configItems) {
		return m, nil
	}
	it := m.configItems[i]
	switch it.Kind {
	case ConfigAction, ConfigInfo, ConfigHeader:
		m.set.flash = i18n.T(i18n.SetNoDefault)
		return m, nil
	}
	if !m.resettable(it) {
		m.set.flash = i18n.T(i18n.SetAlreadyDefault)
		return m, nil
	}
	m.set.confirm = &settingsAsk{rows: []int{i}, label: it.Label}
	return m, nil
}

// updateSettingsConfirm: y or Enter resets, n or Esc cancels.
func (m Model) updateSettingsConfirm(key string) (tea.Model, tea.Cmd) {
	ask := m.set.confirm
	switch key {
	case "y", "enter":
		m.set.confirm = nil
		var unit settingsUnit
		var cmds []tea.Cmd
		for _, i := range ask.rows {
			it := m.configItems[i]
			if !m.resettable(it) {
				continue
			}
			unset := m.themeUnset(it.Key)
			cmd, err := m.settingsSetValue(i, it.Default, true)
			cmds = append(cmds, cmd)
			if err != nil {
				m.set.flash, m.set.flashErr = i18n.T(i18n.SetSaveFailed)+err.Error(), true
				continue
			}
			unit = append(unit, settingsChange{key: it.Key, old: it.Value, new: it.Default, oldUnset: unset, newUnset: true})
		}
		if len(unit) > 0 {
			m.set.undo = append(append([]settingsUnit{}, m.set.undo...), unit)
			m.set.redo = nil
		}
		if !m.set.flashErr {
			m.set.flash = i18n.T(i18n.SetDefaultRestored) + " · " + ask.label
		}
		return m, tea.Batch(cmds...)
	case "n", "esc":
		m.set.confirm = nil
	}
	return m, nil
}

// settingsApply stores v in the focused row (a typed value).
func (m Model) settingsApply(v, verb string) (tea.Model, tea.Cmd) {
	return m.settingsCommit(m.configCursor, v, verb)
}

// settingsPaletteEntries is one "Ajustes: <label>" entry per registry
// setting that is not an action, with its current value; Enter toggles a
// switch in place and opens the screen on any other row (§7.9). The other
// language's label and the id stay searchable.
func (m Model) settingsPaletteEntries() []paletteEntry {
	cfg := config.Load()
	reg := settings.Default()
	other := "en"
	if !i18n.IsPT() {
		other = "pt-BR"
	}
	var out []paletteEntry
	for _, it := range m.buildConfigItems(cfg) {
		if it.ID == "" || it.Kind == ConfigAction {
			continue
		}
		e := paletteEntry{kind: palSetting, label: i18n.T(i18n.SetPalPrefix, it.Label), detail: it.display(), id: "set:" + it.Key}
		if row := reg.ByID[it.ID]; row != nil {
			e.alt = row.Label[other] + " " + it.ID
		}
		out = append(out, e)
	}
	return out
}

// runSettingEntry runs a palette setting: a switch flips in place, every
// other kind opens the screen on its row.
func (m Model) runSettingEntry(key string) (tea.Model, tea.Cmd) {
	cfg := config.Load()
	m.configCfg = cfg
	items := m.buildConfigItems(cfg)
	for _, it := range items {
		if it.Key != key {
			continue
		}
		if it.Kind == ConfigToggle {
			v := cycleOption(it.Options, it.Value, 1)
			cmd, err := m.applyConfigChange(key, v)
			it.Value = v
			msg := i18n.T(i18n.SetSaved) + " · " + it.Label + ": " + it.display()
			level := ToastSuccess
			if err != nil {
				msg, level = i18n.T(i18n.SetSaveFailed)+err.Error(), ToastError
			}
			return m, tea.Batch(cmd, m.showToast(msg, level, 2*time.Second))
		}
		m.enterConfigLink(":settings " + it.ID)
		return m, nil
	}
	return m, nil
}
