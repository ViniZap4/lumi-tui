package main

// Início's agenda calls (HOME.md): the UI asks through ui.Services and
// this file answers with the same ops the CLI uses — agenda.read across
// every book (bounded concurrency), task/card.toggle and daily.open —
// so local books go through the planners and bound ones through the
// executor, exactly like `lumi agenda` / `lumi daily`.

import (
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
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
	}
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
		return errors.New("só tarefas e cartões se marcam")
	}
	st, err := books.Open()
	if err != nil {
		return err
	}
	var book *books.Book
	for i := range st.Registry.Books {
		if st.Registry.Books[i].ID == it.BookID {
			b := st.Registry.Books[i]
			book = &b
		}
	}
	t := &opTarget{book: book, root: it.Root, rel: it.Note, noteID: it.NoteID}
	if book == nil && it.Root == "" {
		return errors.New("livro não encontrado")
	}
	addr := it.Addr
	if raw, ok := addr.(json.RawMessage); ok {
		var v any
		_ = json.Unmarshal(raw, &v)
		addr = v
	}
	key := "task"
	if it.Kind == "card" {
		key = "card"
	}
	_, _, cerr := runOp(op, map[string]any{key: addr, "checked": checked}, t)
	if cerr != nil {
		return cerr
	}
	return nil
}

// homeDaily runs daily.open on the book at root; the note's file.
func homeDaily(root string) (string, error) {
	st, err := books.Open()
	if err != nil {
		return "", err
	}
	t := &opTarget{root: root}
	if b := st.Registry.ByPath(root); b != nil {
		bb := *b
		t.book = &bb
	}
	res, _, cerr := runOp("daily.open", map[string]any{"date": datesNow().Format("2006-01-02")}, t)
	if cerr != nil {
		return "", cerr
	}
	var out struct {
		Path string `json:"path"`
	}
	_ = reJSON(res, &out)
	if out.Path == "" {
		return "", errors.New("nota do dia indisponível")
	}
	return filepath.Join(root, filepath.FromSlash(out.Path)), nil
}
