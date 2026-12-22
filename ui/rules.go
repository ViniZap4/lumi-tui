package ui

// Folder rules in the explorer (docs/SPEC-TEMPLATES.md §3, §6): `a` with
// a name in a folder that has a rule creates the note through the shared
// note.create planner (inline frontmatter, the whole file), so the rule's
// name pattern, template and kind apply exactly as on the server. Local
// books read <book>/.lumi/book.yaml; bound books the server settings,
// refreshed in the background when the create prompt opens and cached
// per book. A folder without a rule keeps the explorer's own create.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/booktpl"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// rulesNow is the clock rule names and templates render with (tests pin it).
var rulesNow = time.Now

// activeBook is the book the explorer is in (nil for a loose folder).
func (m Model) activeBook() *books.Book {
	if m.bookMgr == nil || m.activeBookID == "" {
		return nil
	}
	if v, ok := m.bookMgr.View(m.activeBookID); ok {
		b := v.Book
		return &b
	}
	return nil
}

// bookTemplates is the active book's templates folder and folder rules.
func (m Model) bookTemplates() booktpl.Settings {
	if b := m.activeBook(); b != nil && b.IsBound() {
		s, _ := booktpl.Cached(b.ID)
		return s
	}
	s, _ := booktpl.Local(m.rootDir)
	return s
}

// refreshRulesCmd fetches a bound book's settings in the background (the
// user is typing the name meanwhile); errors keep the cached copy.
func (m Model) refreshRulesCmd() tea.Cmd {
	b := m.activeBook()
	if b == nil || !b.IsBound() || b.VaultID == "" {
		return nil
	}
	book := *b
	return func() tea.Msg {
		acc, err := bookAccount(book)
		if err != nil {
			return nil
		}
		client, err := account.NewClient(book.ServerURL)
		if err != nil {
			return nil
		}
		client.SetToken(acc.Token)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = booktpl.Refresh(ctx, client, book.ID, book.VaultID)
		return nil
	}
}

// createByRule creates a note through a folder rule. ok is false when no
// rule shapes notes in that folder (the caller creates it as usual).
func (m Model) createByRule(folder, title string) (abs string, ok bool, err error) {
	s := m.bookTemplates()
	tf := s.Folder
	if tf == "" {
		tf = ops.DefaultTemplatesFolder
	}
	i := ops.MatchRule(s.Rules, folder, tf)
	if i < 0 {
		return "", false, nil
	}
	r := s.Rules[i]
	if r.Template == "" && r.Name == "" && r.Kind == "" {
		return "", false, nil
	}
	now := rulesNow()
	ctx := ops.Ctx{Frontmatter: ops.FrontmatterInline, Today: now.Format("2006-01-02"), Now: now.Format("2006-01-02T15:04:05"),
		Seed: fmt.Sprintf("tui-%d", now.UnixNano())}
	if b := m.activeBook(); b != nil {
		ctx.Book = b.Name
	}
	s.Ctx(&ctx)
	in := ops.MultiIn{Notes: map[string]ops.NoteIn{}}
	for _, rr := range s.Rules {
		if rr.Template == "" {
			continue
		}
		cands, cerr := ops.TemplateCandidates(rr.Template, ctx)
		if cerr != nil {
			continue
		}
		for _, rel := range cands {
			if !pathIsInsideVault(m.rootDir, m.absOf(rel)) {
				continue
			}
			if data, rerr := os.ReadFile(m.absOf(rel)); rerr == nil {
				in.Notes[rel] = ops.NoteIn{Text: string(data)}
				break
			}
		}
	}
	p := title
	if folder != "" {
		p = folder + "/" + title
	}
	raw := fmt.Sprintf(`{"path":%q}`, p)
	out, oerr := ops.RunMulti("note.create", in, []byte(raw), ctx)
	if oerr != nil {
		if oerr.Code == ops.ErrNotFound {
			return "", true, fmt.Errorf(i18n.T(i18n.CoreErrRuleTemplate), r.Folder, r.Template)
		}
		return "", true, fmt.Errorf("%s", oerr.Message)
	}
	if len(out.Steps) != 1 {
		return "", true, errors.New(i18n.T(i18n.CoreErrUnexpectedPlan))
	}
	st := out.Steps[0]
	text, aerr := ops.ApplyWire("", st.Edits)
	if aerr != nil {
		return "", true, aerr
	}
	abs = m.absOf(st.Note)
	if !filepath.IsLocal(filepath.FromSlash(st.Note)) || !pathIsInsideVault(m.rootDir, abs) {
		return "", true, fmt.Errorf(i18n.T(i18n.CoreErrOutsideBook), st.Note)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", true, err
	}
	f, err := os.OpenFile(abs, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return "", true, fmt.Errorf(i18n.T(i18n.CoreErrExists), st.Note)
		}
		return "", true, err
	}
	_, werr := f.WriteString(text)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(abs)
		return "", true, werr
	}
	return abs, true, nil
}
