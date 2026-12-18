package ui

// The Space leader tree in the TUI (docs/SPEC-KEYMAP.md §3.1): Space opens
// the palette and a fresh query that is exactly a sequence runs it, so
// `Space d a` is Space, then "da". The editor reaches the same commands
// through its <Space> host maps (workspace.go).
//
//	Space g h            Início
//	Space d a / d c / d h, n d   Agenda / Calendário / today's daily note
//	Space P p b l s r i g        the project at Projeto / Backlog / Planejar
//	                             sprint / Sprint / Roadmap / Issues / Relatórios
//	                             (a v1 book; a v2 book: p k l t c r g b v,
//	                             SPEC-NAVEGACAO-PROJETOS §2)
//	Space P o + p…g              the same beside (a vsplit)
//	Space n p / n s / n m / n e / n i   new project / sprint / milestone /
//	                             epic / issue (a one-line prompt)

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// projectLeaderViews maps `Space P x` to a project view.
var projectLeaderViews = map[string]string{
	"p": "home", "b": "backlog", "l": "plan", "s": "sprint", "r": "roadmap", "i": "issues", "g": "reports",
	// projects v2 (SPEC-NAVEGACAO-PROJETOS §2): k Quadro, t Árvore, c Ciclo,
	// v the overview; on a v2 book l is Lista, b Ciclo and g Relatórios
	"k": "board", "t": "tree", "c": "cycle", "v": "overview",
}

// leaderSequences are the `Space …` sequences the palette runs at once.
var leaderSequences = func() map[string]string {
	seq := map[string]string{
		"gh": "inicio",
		"da": "agenda", "dc": "calendar", "dh": "daily", "nd": "daily",
		"np": "new:project", "ns": "new:sprint", "nm": "new:milestone", "ne": "new:epic", "ni": "new:issue",
		// SPEC-TEMPLATES §6.2: Nova nota a partir de modelo, Inserir modelo,
		// Transformar tarefa em nota; Space t t toggles the task on the line
		"[": "nav:back", "]": "nav:forward",
		"nt": "template:new", "it": "template:insert", "tn": "task:promote", "tt": "task:toggle",
		// SPEC-QUADRO-VIVO §9.2–§9.3: cancel / reopen, the recurrence box
		"tc": "task:cancel", "tr": "task:recurrence",
		// SPEC-QUADRO-VIVO §10.5, §11.1: the conversations sheet, the properties grid
		"vc": "comment:sheet", "vp": "props:grid",
		// SPEC-NAVEGACAO-PROJETOS §8: the project note's source
		"vs": "project:note",
	}
	for k, v := range projectLeaderViews {
		seq["P"+k] = "proj:" + v
		seq["Po"+k] = "projv:" + v
	}
	return seq
}()

// editorHostMaps are the leader sequences as the vim engine's host maps.
func editorHostMaps() map[string]string {
	out := map[string]string{}
	for k, v := range leaderSequences {
		out["<Space>"+k] = v
	}
	// SPEC-PROJECTS §2.3: gt toggles the task on the line, gS opens its
	// status picker (g s stays sync.details)
	out["gt"], out["gS"] = "task:toggle", "task:status"
	// the global layer in the editor (SPEC-KEYMAP §3): g b books, g s sync
	// details, Space p the split preview beside the source
	out["gb"], out["gs"], out["<Space>p"] = "books", "sync", "view-preview"
	return out
}

// exAliasCommand maps an ex / `:` name to a command id ("" unknown).
func exAliasCommand(name string) string {
	switch strings.ToLower(name) {
	case "inicio", "início", "home":
		return "inicio"
	case "agenda":
		return "agenda"
	case "vagenda":
		return "vagenda"
	case "calendario", "calendário", "calendar":
		return "calendar"
	case "vcalendario", "vcalendário":
		return "vcalendar"
	case "hoje", "today":
		return "daily"
	case "projeto", "project":
		return "proj:home"
	case "backlog":
		return "proj:backlog"
	case "sprint":
		return "proj:sprint"
	case "roadmap":
		return "proj:roadmap"
	case "issues":
		return "proj:issues"
	case "relatorios", "relatórios", "reports":
		return "proj:reports"
	case "explore", "explorer":
		return "float"
	case "sair", "quit", "qa", "qall", "quitall":
		return "quit"
	case "zen":
		return "zen"
	}
	return ""
}

// runLeaderCommand runs the commands the leader tree adds; ok=false for
// any other id.
func (m Model) runLeaderCommand(id string) (tea.Model, tea.Cmd, bool) {
	if mm, cmd, ok := m.templateCommand(id); ok {
		return mm, cmd, true
	}
	switch {
	case id == "comment:sheet":
		mm, cmd := m.commentSheet(false)
		return mm, cmd, true
	case id == "project:note":
		mm, cmd := m.p2NoteSource()
		return mm, cmd, true
	case id == "props:grid":
		mm, cmd := m.propsGrid()
		return mm, cmd, true
	case id == "issue:link":
		mm, cmd := m.issueLinkAddCmd()
		return mm, cmd, true
	case id == "nav:back" || id == "nav:forward":
		mm, cmd := m.navMove(map[string]int{"nav:back": -1, "nav:forward": 1}[id])
		return mm, cmd, true
	case id == "agenda" || id == "calendar":
		mm, cmd := m.openCalendar(id, false)
		return mm, cmd, true
	case id == "vagenda" || id == "vcalendar":
		mm, cmd := m.openCalendar(strings.TrimPrefix(id, "v"), true)
		return mm, cmd, true
	case id == "daily":
		tm, cmd := m.startDaily()
		return tm, cmd, true
	case strings.HasPrefix(id, "proj:") || strings.HasPrefix(id, "projv:"):
		pre, view, _ := strings.Cut(id, ":")
		if m.projectsModel() == 2 {
			tm, cmd := m.openProject2(p2LeaderView(view), pre == "projv")
			return tm, cmd, true
		}
		if view == "board" || view == "tree" || view == "overview" {
			return m, nil, true // v2 only
		}
		if view == "cycle" {
			view = "sprint" // Space P c on a v1 book: its Sprint, as on the web
		}
		plan := view == "plan"
		if plan {
			view = "backlog"
		}
		tm, cmd := m.openProject(view, plan, pre == "projv")
		return tm, cmd, true
	case strings.HasPrefix(id, "new:"):
		kind := strings.TrimPrefix(id, "new:")
		if kind == "project" {
			if !m.hasBook() {
				return m, m.showToast(i18n.T(i18n.CoreOpenBookFirst), ToastInfo, 3*time.Second), true
			}
			m.showInput, m.inputMode, m.inputValue = true, id, ""
			return m, nil, true
		}
		tm, cmd := m.withProject(func(m Model, proj string) (tea.Model, tea.Cmd) {
			m.newProj = proj
			m.showInput, m.inputMode, m.inputValue = true, id, ""
			return m, nil
		})
		return tm, cmd, true
	}
	return m, nil, false
}

// newSubmit runs a `Space n …` prompt: project.create ("KEY nome"),
// sprint / milestone / epic / issue .create in the chosen project.
func (m Model) newSubmit(kind, value string) (tea.Model, tea.Cmd) {
	value = strings.Join(strings.Fields(value), " ")
	if kind == "project" {
		key, name, _ := strings.Cut(value, " ")
		key = strings.ToUpper(key)
		if key == "" {
			return m, nil
		}
		if name == "" {
			name = key
		}
		dir := strings.TrimSpace(safeFolder(name))
		var rec []fileChange
		m.opRec = &rec
		_, err := m.runProjectOp(".", "project.create", map[string]any{"path": dir, "key": key, "name": name})
		m.opRec = nil
		if err != nil {
			return m, m.showToast(i18n.T(i18n.CoreNewProjectErr, err.Error()), ToastError, 4*time.Second)
		}
		tm, cmd := m.openProject("home", false, false)
		if mm, ok := tm.(Model); ok {
			mm.statusMsg = i18n.T(i18n.CoreProjectCreated, key, dir)
			return mm, cmd
		}
		return tm, cmd
	}
	proj := m.newProj
	if proj == "" {
		return m, nil
	}
	pv := m.focusedProj()
	if pv == nil || pv.proj != proj {
		pv = newProjView(proj)
	}
	mm, cmd := m.projCreate(pv, kind, value)
	if p := mm.focusedProj(); p != nil {
		mm.loadProj(p)
	}
	return mm, cmd
}

// safeFolder is a project name fit for a folder.
func safeFolder(s string) string {
	r := strings.NewReplacer("/", " ", "\\", " ", ":", " ", "*", " ", "?", " ", "\"", " ", "<", " ", ">", " ", "|", " ")
	out := strings.Join(strings.Fields(r.Replace(s)), " ")
	if out == "" || strings.HasPrefix(out, ".") {
		out = i18n.T(i18n.CoreDefaultProject)
	}
	return out
}

// p2LeaderView maps a `Space P x` view to the v2 screen's.
func p2LeaderView(view string) string {
	switch view {
	case "home":
		return "pick"
	case "plan":
		return "list"
	case "backlog", "cycle":
		return "cycle" // D1: planning lives in Ciclo
	case "board", "tree", "roadmap", "reports", "overview":
		return view
	}
	return "list"
}
