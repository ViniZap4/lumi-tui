package main

// Início's agenda calls (HOME.md): the UI asks through ui.Services and
// this file answers with the same ops the CLI uses — agenda.read across
// every book (bounded concurrency), task/card.toggle and daily.open —
// so local books go through the planners and bound ones through the
// executor, exactly like `lumi agenda` / `lumi daily`.

import (
	"encoding/json"
	"errors"
	"github.com/vinizap/lumi/tui-client/i18n"
	"io"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ViniZap4/lumi-spec/go/ops"

	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/ui"
)

// homeAgendaParallel bounds the books read at once.
const homeAgendaParallel = 4

func installHomeServices(mgr *feed.Manager) {
	ui.Services = ui.HomeServices{
		Agenda: homeAgenda,
		Toggle: func(it ui.StartItem, checked bool) error {
			err := homeToggle(it, checked)
			if err == nil && mgr != nil && it.BookID != "" {
				go mgr.LocalEdit(it.BookID)
			}
			return err
		},
		Daily: homeDaily,
		ItemOp: func(it ui.StartItem, op string, args map[string]any) error {
			err := homeItemOp(it, op, args)
			if err == nil && mgr != nil && it.BookID != "" {
				go mgr.LocalEdit(it.BookID)
			}
			return err
		},
		DailyAt: homeDailyAt,
		BookOp: func(bookID, root, note, op string, args map[string]any) (any, error) {
			res, err := homeBookOp(bookID, root, note, op, args)
			if err == nil && mgr != nil {
				id := bookID
				if id == "" {
					if st, e := books.Open(); e == nil {
						if b := st.Registry.ByPath(root); b != nil {
							id = b.ID
						}
					}
				}
				if id != "" {
					go mgr.LocalEdit(id)
				}
			}
			return res, err
		},
		ProjectOp: func(bookID, root, op string, args map[string]any) (any, string, error) {
			res, cs, err := homeProjectOp(bookID, root, op, args)
			if err == nil && cs != "" && mgr != nil {
				go mgr.LocalEdit(homeBookID(bookID, root))
			}
			return res, cs, err
		},
		ProjectsInfo: homeProjectsInfo,
		FlowPolicy:   homeFlowPolicy,
		CommentsHeading: func(bookID, root string) string {
			return homeSettings(bookID, root).CommentsHeading
		},
		ProjectFolders: projectFolderNames,
		CommentAuthor:  localCommentAuthor,
		Undo:           homeUndo,
		AddTask: func(root, date, text string) error {
			err := homeAddTask(root, date, text)
			if err == nil && mgr != nil {
				if st, e := books.Open(); e == nil {
					if b := st.Registry.ByPath(root); b != nil {
						go mgr.LocalEdit(b.ID)
					}
				}
			}
			return err
		},
	}
	ui.PropsInfo = homePropsInfo
}

// homeAgenda reads [from, to] (plus overdue) on every book usable here.
func homeAgenda(from, to string) ([]ui.StartItem, error) {
	tgts, cerr := agendaTargets(nil)
	if cerr != nil {
		if cerr.Code == "not_found" {
			return nil, nil
		}
		return nil, cerr
	}
	q := map[string]any{"from": from, "to": to}
	var (
		mu       sync.Mutex
		all      []ui.StartItem
		firstErr error
		ok       int
		wg       sync.WaitGroup
	)
	sem := make(chan struct{}, homeAgendaParallel)
	for _, t := range tgts {
		wg.Add(1)
		go func(t *opTarget) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			items, cerr := collectAgenda([]*opTarget{t}, q, io.Discard)
			mu.Lock()
			defer mu.Unlock()
			if cerr != nil {
				if firstErr == nil {
					firstErr = errors.New(t.bookName() + ": " + cerr.MessagePT)
				}
				return
			}
			ok++
			for _, it := range items {
				all = append(all, startItem(t, it))
			}
		}(t)
	}
	wg.Wait()
	if ok == 0 && firstErr != nil {
		return nil, firstErr
	}
	return all, nil
}

func startItem(t *opTarget, it agendaItem) ui.StartItem {
	s := ui.StartItem{
		BookID: it.BookID, Book: it.Book, Root: t.root, Note: it.Note, NoteID: it.NoteID,
		Kind: it.Kind, Title: it.Title, Date: it.Date, Time: it.Time, Lane: it.Lane,
		Done: it.Done, Overdue: it.Overdue, Addr: it.Addr,
		Due: it.Due, Scheduled: it.Scheduled, Start: it.Start, End: it.End, Remind: it.Remind,
		Tags: it.Tags, Assignees: it.Assignees, LinkedNote: it.LinkedNote,
	}
	if it.Status != nil {
		s.Marker = it.Status.Symbol + it.Status.Modifier
		s.InProgress = it.Status.Type == ops.StatusInProgress
	}
	return s
}

// homeToggle checks / unchecks a task or card (task.toggle / card.toggle).
func homeToggle(it ui.StartItem, checked bool) error {
	op := map[string]string{"task": "task.toggle", "card": "card.toggle"}[it.Kind]
	if op == "" {
		return errors.New(i18n.T(i18n.CliHomeOnlyTasksCards))
	}
	key := "task"
	if it.Kind == "card" {
		key = "card"
	}
	return homeItemOp(it, op, map[string]any{key: plainAddr(it.Addr), "checked": checked})
}

// plainAddr turns an agenda address that went through JSON back into
// plain values (the op validator wants maps, not raw bytes).
func plainAddr(addr any) any {
	if raw, ok := addr.(json.RawMessage); ok {
		var v any
		_ = json.Unmarshal(raw, &v)
		return v
	}
	return addr
}

// homeItemOp runs one op on the note of an agenda item (task / card
// toggles, date.set, task / card.setStatus): the executor for bound
// books, the planners for local ones.
func homeItemOp(it ui.StartItem, op string, args map[string]any) error {
	t, err := itemTarget(it.BookID, it.Root, it.Note, it.NoteID)
	if err != nil {
		return err
	}
	for k, v := range args {
		args[k] = plainAddr(v)
	}
	if tg, ok := args["target"].(map[string]any); ok {
		for k, v := range tg {
			tg[k] = plainAddr(v)
		}
	}
	if _, _, cerr := runOp(op, args, t); cerr != nil {
		return cerr
	}
	return nil
}

// homeBookOp runs one op on a book for the UI (task.promote,
// card.promote, template.*): the executor for bound books, the planners
// for local ones; the op's result.
func homeBookOp(bookID, root, note, op string, args map[string]any) (any, error) {
	t, err := itemTarget(bookID, root, note, "")
	if err != nil {
		return nil, err
	}
	for k, v := range args {
		args[k] = plainAddr(v)
	}
	res, _, cerr := runOp(op, args, t)
	if cerr != nil {
		return nil, cerr
	}
	var plain any // plain maps for the UI, whatever path the result took
	if reJSON(res, &plain) == nil {
		return plain, nil
	}
	return res, nil
}

// itemTarget is the op target for a note of a registered book (by id) or
// of a folder.
func itemTarget(bookID, root, rel, noteID string) (*opTarget, error) {
	st, err := books.Open()
	if err != nil {
		return nil, err
	}
	var book *books.Book
	for i := range st.Registry.Books {
		if st.Registry.Books[i].ID == bookID {
			b := st.Registry.Books[i]
			book = &b
		}
	}
	if book == nil && root != "" {
		if b := st.Registry.ByPath(root); b != nil {
			bb := *b
			book = &bb
		}
	}
	if book == nil && root == "" {
		return nil, errors.New(i18n.T(i18n.CliHomeBookNotFound))
	}
	return &opTarget{book: book, root: root, rel: rel, noteID: noteID}, nil
}

// homeDailyAt runs daily.open for date on the book at root; the note's
// book path.
func homeDailyAt(root, date string) (string, error) {
	t, err := itemTarget("", root, "", "")
	if err != nil {
		return "", err
	}
	res, _, cerr := runOp("daily.open", map[string]any{"date": date}, t)
	if cerr != nil {
		return "", cerr
	}
	var out struct {
		Path string `json:"path"`
	}
	_ = reJSON(res, &out)
	if out.Path == "" {
		return "", errors.New(i18n.T(i18n.CliHomeDailyUnavailable))
	}
	return out.Path, nil
}

// homeAddTask is the calendar's quick add: a task line in date's daily
// note (created on demand), one task.add.
func homeAddTask(root, date, text string) error {
	rel, err := homeDailyAt(root, date)
	if err != nil {
		return err
	}
	t, err := itemTarget("", root, rel, "")
	if err != nil {
		return err
	}
	if _, _, cerr := runOp("task.add", map[string]any{"text": text}, t); cerr != nil {
		return cerr
	}
	return nil
}

// homeDaily runs daily.open on the book at root; the note's file.
func homeDaily(root string) (string, error) {
	rel, err := homeDailyAt(root, datesNow().Format("2006-01-02"))
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

// homeBookID is the registered book's id for an id or a folder ("" none).
func homeBookID(bookID, root string) string {
	if bookID != "" {
		return bookID
	}
	if st, err := books.Open(); err == nil {
		if b := st.Registry.ByPath(root); b != nil {
			return b.ID
		}
	}
	return ""
}

// homeProjectOp runs one op of the projects v2 screen: the executor for a
// bound book, the planners for a local one; the result and the changeset
// the write made.
// A note-scope op (comment.*, task.setStatus on an issue) names its note
// in args["@note"] (book-relative), which never reaches the op.
func homeProjectOp(bookID, root, op string, args map[string]any) (any, string, error) {
	rel := ""
	if n, ok := args[ui.NoteArg].(string); ok {
		rel = n
		cp := make(map[string]any, len(args))
		for k, v := range args {
			if k != ui.NoteArg {
				cp[k] = v
			}
		}
		args = cp
	}
	t, err := itemTarget(bookID, root, rel, "")
	if err != nil {
		return nil, "", err
	}
	res, resp, cerr := runOp(op, args, t)
	if cerr != nil {
		if strings.HasPrefix(op, "issue.link.") {
			cerr = linkReasonErr(cerr) // §3.4: the refusal reads as its reason
		}
		return nil, "", cerr
	}
	cs := ""
	if resp != nil {
		cs = resp.ChangesetID
	}
	var plain any
	if reJSON(res, &plain) == nil {
		return plain, cs, nil
	}
	return res, cs, nil
}

// homeProjectsInfo is the book's projects.model and registries.
func homeProjectsInfo(bookID, root string) (int, []ops.IssueStatus, []ops.IssueType) {
	t, err := itemTarget(bookID, root, "", "")
	if err != nil {
		return 1, nil, nil
	}
	model := bookProjectsModel(t)
	if model != 2 {
		return model, nil, nil
	}
	if !t.remote() {
		s := localProjectsSettings(t.root)
		return model, s.Statuses, s.Types
	}
	if s := remoteProjectsSettings(t); s != nil {
		return model, s.Statuses, s.Types
	}
	return model, nil, nil
}

// homeFlowPolicy is the book's issues.flow_policy ("" = free).
func homeFlowPolicy(bookID, root string) string { return homeSettings(bookID, root).FlowPolicy }

// homeSettings are a book's projects settings: the local book.yaml, or
// the server's book settings (zero when unreadable).
func homeSettings(bookID, root string) projectsSettings {
	t, err := itemTarget(bookID, root, "", "")
	if err != nil {
		return projectsSettings{}
	}
	if !t.remote() {
		return localProjectsSettings(t.root)
	}
	if s := remoteProjectsSettings(t); s != nil {
		return *s
	}
	return projectsSettings{}
}

// homeUndo reverts a changeset of the screen and answers the id that
// redoes it.
func homeUndo(bookID, root, id string) (string, error) {
	ref := bookID
	if ref == "" {
		ref = root
	}
	resp, cerr := undoChangeset(id, ref, "", nil)
	if cerr != nil {
		return "", cerr
	}
	if resp != nil {
		return resp.ChangesetID, nil
	}
	return "", nil
}
