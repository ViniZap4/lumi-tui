package ui

import (
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/kanban"
)

// A header typed by hand at the top of a note that has none. The text leaves
// the editor for the file's header only with a key lumi knows in it: a line
// like `Obs: texto` between two rules is prose.

// headKeys are the keys of a note's header that say what the block is. Tags,
// aliases and dates come from the shared resolver.
var headKeys = []string{"id", "title", "created_at", "updated_at", "lumi", "kanban-plugin"}

// knownHead: at least one key of head is lumi's or a property of the book.
func (m Model) knownHead(head string) bool {
	return slices.ContainsFunc(frontKeys(head), func(k string) bool {
		return slices.Contains(headKeys, k) || strings.HasPrefix(k, "lumi-") ||
			slices.Contains([]string{"known", "schema"}, ops.PropResolve(k, nil, ops.PropCtx{Schema: m.headProps}).Source)
	})
}

// typedHead splits body when it opens with a header typed since the last save.
// One that was there already is text somebody else put in the note.
func (m Model) typedHead(b *noteBuffer, body string) (head, rest string, ok bool) {
	head, rest, ok = filesystem.TypedHead(body)
	if !ok || !m.knownHead(head) {
		return "", body, false
	}
	if was, _, ok := filesystem.TypedHead(b.savedBody); ok && m.knownHead(was) {
		return "", body, false
	}
	return head, rest, true
}

// staysText: body opens with a block typed since the last save that looks like
// a header, with no key lumi knows.
func (m Model) staysText(b *noteBuffer, body string) bool {
	head, _, ok := filesystem.TypedHead(body)
	_, _, was := filesystem.TypedHead(b.savedBody)
	return ok && !was && !m.knownHead(head)
}

// takeHeader saves a header typed at the top of a note that had none. From then
// on the file has it as its header, so it leaves the text (each save would add
// it again) and undo starts again.
func (m *Model) takeHeader(b *noteBuffer, head, body string) tea.Cmd {
	if err := filesystem.WriteHead(b.path, head, body); err != nil {
		b.saveErr = err.Error()
		return m.showToast(i18n.T(i18n.CoreSaveErr, err.Error()), ToastError, 4*time.Second)
	}
	m.replaceText(b, body)
	was := b.savedBody
	b.saveErr, b.savedBody, b.savedGen = "", filesystem.AsRead(body), b.eng.Gen()
	b.head, b.meta = head, bufferMeta(head, body)
	// by its text, whatever id was typed: the marks do not know that one
	m.tellWrote(feed.Wrote{Path: m.relOf(b.path), Was: was, Now: b.savedBody})
	b.isBoard = kanban.IsBoard(head) || kanban.HasSettingsBlock(body)
	if n, err := filesystem.ReadNote(b.path); err == nil {
		b.note = n
		if m.ws.focus != nil && m.ws.focus.buf == b {
			m.fullNote = n
		}
	}
	m.localEdit()
	return m.showToast(i18n.T(i18n.CoreHeaderTaken), ToastInfo, 4*time.Second)
}

// typingHeader: the next save would decide about a header that is not ready,
// because the cursor is in it or the book's properties are being read. The
// autosave waits; any other save does not.
func (m Model) typingHeader(b *noteBuffer) bool {
	if b.isCanvas || !opensWithFence(b) {
		return false
	}
	head, _, ok := filesystem.TypedHead(b.eng.Text())
	if !ok {
		return false
	}
	if _, _, taken := m.typedHead(b, b.eng.Text()); !taken && !m.staysText(b, b.eng.Text()) {
		return false
	}
	p := m.ws.focus
	in := p != nil && p.buf == b && (p.view == viewSource || p.view == viewSplit) &&
		b.eng.Cursor().Line <= strings.Count(strings.TrimRight(head, "\r\n"), "\n")
	if !in && !m.headAsking {
		return false
	}
	has, _, err := filesystem.ReadRaw(b.path)
	if os.IsNotExist(err) {
		has = b.head // what the save writes
	}
	return has == "" && (err == nil || os.IsNotExist(err))
}

func opensWithFence(b *noteBuffer) bool {
	l := b.eng.Lines()
	return len(l) > 1 && strings.TrimRight(string(l[0][:min(len(l[0]), 9)]), " \t") == "---"
}

// headPropsMsg is the book's property schema, nil when it could not be read.
type headPropsMsg struct{ schema map[string]any }

// askHeadProps reads the book's properties, which may take the network, once a
// note opens with a rule: the save that follows needs them.
func (m *Model) askHeadProps(b *noteBuffer) tea.Cmd {
	ask := PropsInfo
	if m.headAsked || ask == nil || b.isCanvas || !opensWithFence(b) {
		return nil
	}
	m.headAsked, m.headAsking = true, true
	book, root := m.activeBookID, m.rootDir
	return func() tea.Msg {
		schema, _ := ask(book, root)
		return headPropsMsg{schema}
	}
}
