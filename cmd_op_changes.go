package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/books"
)

// ---- changeset store --------------------------------------------------------

// localChangeset is a changeset this CLI made. Local writes keep their
// inverse here (SPEC-OPS §12 for books without a server); server writes
// keep only a pointer (server, account) so `lumi undo cs_…` needs no
// --book. Files expire after 30 days like server changesets.
type localChangeset struct {
	ID        string      `json:"id"`
	CreatedAt time.Time   `json:"created_at"`
	Book      string      `json:"book,omitempty"`
	Ops       []string    `json:"ops,omitempty"`
	Root      string      `json:"root,omitempty"`
	Steps     []localStep `json:"steps,omitempty"`
	Server    string      `json:"server,omitempty"`
	Account   string      `json:"account,omitempty"`
	Vault     string      `json:"vault,omitempty"`
}

type localStep struct {
	Note   string `json:"note"`
	Create bool   `json:"create,omitempty"`
	// MovedFrom: note.move moved the note from here to Note; undo moves
	// it back after reverting its edits.
	MovedFrom string         `json:"moved_from,omitempty"`
	Edits     []ops.WireEdit `json:"edits"`
	Inverse   []ops.WireEdit `json:"inverse"`
}

func (c *localChangeset) notes() []string {
	var out []string
	for _, s := range c.Steps {
		out = append(out, s.Note)
	}
	return out
}

const changesetTTL = 30 * 24 * time.Hour

var reChangesetID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func changesetDir() (string, error) {
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "lumi", "changesets"), nil
}

func saveChangeset(c *localChangeset) error {
	if !reChangesetID.MatchString(c.ID) {
		return fmt.Errorf("bad changeset id")
	}
	dir, err := changesetDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	pruneChangesets(dir)
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	p := filepath.Join(dir, c.ID+".json")
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func loadChangeset(id string) (*localChangeset, error) {
	if !reChangesetID.MatchString(id) {
		return nil, os.ErrNotExist
	}
	dir, err := changesetDir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil {
		return nil, err
	}
	var c localChangeset
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

func removeChangeset(id string) {
	if dir, err := changesetDir(); err == nil && reChangesetID.MatchString(id) {
		_ = os.Remove(filepath.Join(dir, id+".json"))
	}
}

func pruneChangesets(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > changesetTTL {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func listChangesets() []*localChangeset {
	dir, err := changesetDir()
	if err != nil {
		return nil
	}
	ents, _ := os.ReadDir(dir)
	var out []*localChangeset
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if c, err := loadChangeset(strings.TrimSuffix(e.Name(), ".json")); err == nil {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

// ---- lumi undo ----------------------------------------------------------------

const undoUsage = `lumi undo — revert a changeset (SPEC-OPS §12)

Usage:
  lumi undo <changeset_id> [--book B] [--account U] [--json]

  cs_…   a server changeset: POST /api/changesets/:id/revert. The server
         checks that the bytes each inverse removes are still the bytes the
         op inserted; any drift is exit 5 and nothing changes in that note.
  lcs_…  a local-book changeset made by this CLI, reverted with the same
         check. Local changesets are kept 30 days.
`

func runUndoCmd(args []string, stdout, stderr io.Writer) int {
	jsonOut := hasFlag(args, "--json")
	var id, bookRef, acct string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-h" || a == "--help":
			fmt.Fprint(stdout, undoUsage)
			return 0
		case a == "--json":
		case a == "--book" || a == "--account":
			if i+1 >= len(args) {
				return emit(stdout, stderr, jsonOut, nil, usageErr("%s precisa de um valor", a), nil)
			}
			if a == "--book" {
				bookRef = args[i+1]
			} else {
				acct = args[i+1]
			}
			i++
		case strings.HasPrefix(a, "--book="):
			bookRef = strings.TrimPrefix(a, "--book=")
		case strings.HasPrefix(a, "--account="):
			acct = strings.TrimPrefix(a, "--account=")
		case strings.HasPrefix(a, "-"):
			return emit(stdout, stderr, jsonOut, nil, usageErr("opção desconhecida %q", a), nil)
		case id == "":
			id = a
		default:
			return emit(stdout, stderr, jsonOut, nil, usageErr("argumento sobrando %q", a), nil)
		}
	}
	if id == "" || !reChangesetID.MatchString(id) {
		return emit(stdout, stderr, jsonOut, nil, usageErr("diga o id do changeset (lumi undo <id>)"), nil)
	}
	resp, cerr := undoChangeset(id, bookRef, acct, nil)
	var data any
	if resp != nil && len(resp.Results) > 0 {
		data = resp
	}
	return emit(stdout, stderr, jsonOut, data, cerr, func(w io.Writer) {
		if resp == nil {
			return
		}
		for _, r := range resp.Results {
			if r.OK {
				fmt.Fprintf(w, "desfeito: %s\n", firstNonEmpty(r.Note, id))
			}
		}
		if resp.ChangesetID != "" && resp.ChangesetID != id {
			fmt.Fprintf(w, "refazer: lumi undo %s\n", resp.ChangesetID)
		}
	})
}

// undoChangeset reverts a changeset: lcs_… locally, anything else on the
// server that made it (remembered when this CLI made it, else the bound
// book bookRef). Shared by lumi undo and lumi mcp's lumi_undo.
func undoChangeset(id, bookRef, acct string, auth *remoteAuth) (*opResponse, *cliErr) {
	if id == "" || !reChangesetID.MatchString(id) {
		return nil, usageErr("diga o id do changeset (lumi undo <id>)")
	}
	cs, _ := loadChangeset(id)
	var resp *opResponse
	var cerr *cliErr
	if strings.HasPrefix(id, "lcs_") {
		if cs == nil {
			return nil, newCliErr("not_found", "changeset local "+id+" não encontrado (expira em 30 dias)", nil)
		}
		resp, cerr = revertLocal(cs)
	} else {
		server, user := "", acct
		if cs != nil && cs.Server != "" {
			server = cs.Server
			if user == "" {
				user = cs.Account
			}
		} else {
			t, terr := resolveOpTarget(bookRef, "", false)
			if terr != nil {
				return nil, terr
			}
			if !t.remote() {
				return nil, usageErr("%s não é um livro de servidor; diga --book", t.bookName())
			}
			server = t.book.ServerURL
			if user == "" {
				user = t.book.Account
			}
		}
		s, serr := sessionWith(server, user, auth)
		if serr != nil {
			return nil, serr
		}
		resp, cerr = revertRemote(s, id)
		if cerr == nil && resp != nil && resp.firstFailure() == nil {
			removeChangeset(id)
		}
	}
	if cerr == nil && resp != nil {
		cerr = resp.firstFailure()
	}
	return resp, cerr
}

// utf16Slice is text[from:to) in UTF-16 units; ok=false when out of range
// or splitting a pair.
func utf16Slice(text string, from, to int) (string, bool) {
	a, ok1 := ops.ByteOffset(text, from)
	b, ok2 := ops.ByteOffset(text, to)
	if !ok1 || !ok2 || a > b {
		return "", false
	}
	return text[a:b], true
}

// revertLocal applies a local changeset's inverse, last step first, after
// checking that the bytes each inverse edit removes are still exactly
// what the op inserted (any drift: stale_address, nothing changes).
func revertLocal(cs *localChangeset) (*opResponse, *cliErr) {
	if cs.Root == "" {
		return nil, newCliErr("not_found", "changeset sem pasta", nil)
	}
	unlock, err := lockBook(cs.Root)
	if err != nil {
		return nil, newCliErr("conflict", "outro processo do lumi está escrevendo neste livro", nil)
	}
	defer unlock()
	type planned struct {
		abs, cur, next string
		remove         bool
		note           string
		moveBack       string // abs path to move the note back to
	}
	var plan []planned
	for i := len(cs.Steps) - 1; i >= 0; i-- {
		s := cs.Steps[i]
		if !safeRel(s.Note) {
			return nil, newCliErr("invalid_args", "caminho inválido no changeset", nil)
		}
		abs := filepath.Join(cs.Root, filepath.FromSlash(s.Note))
		data, rerr := os.ReadFile(abs)
		if rerr != nil {
			return nil, newCliErr("stale_address", "a nota "+s.Note+" não existe mais", map[string]any{"note": s.Note})
		}
		cur := string(data)
		if len(s.Inverse) != len(s.Edits) {
			return nil, newCliErr("internal", "changeset corrompido", nil)
		}
		for k, inv := range s.Inverse {
			got, ok := utf16Slice(cur, inv.From, inv.To)
			if !ok || got != s.Edits[k].Insert {
				return nil, newCliErr("stale_address", "a nota "+s.Note+" mudou depois da operação; nada foi desfeito", map[string]any{"note": s.Note})
			}
		}
		next, aerr := ops.ApplyWire(cur, s.Inverse)
		if aerr != nil {
			return nil, newCliErr("stale_address", "a nota "+s.Note+" mudou depois da operação", map[string]any{"note": s.Note})
		}
		pl := planned{abs: abs, cur: cur, next: next, remove: s.Create && next == "", note: s.Note}
		if s.MovedFrom != "" {
			if !safeRel(s.MovedFrom) {
				return nil, newCliErr("invalid_args", "caminho inválido no changeset", nil)
			}
			pl.moveBack = filepath.Join(cs.Root, filepath.FromSlash(s.MovedFrom))
			if _, err := os.Lstat(pl.moveBack); err == nil && !sameFile(abs, pl.moveBack) {
				return nil, newCliErr("conflict", "já existe uma nota em "+s.MovedFrom+"; nada foi desfeito", map[string]any{"note": s.MovedFrom})
			}
		}
		plan = append(plan, pl)
	}
	resp := &opResponse{Local: true}
	for _, p := range plan {
		if p.remove {
			if err := os.Remove(p.abs); err != nil {
				return resp, newCliErr("internal", err.Error(), nil)
			}
		} else if p.next != p.cur || p.moveBack == "" {
			if werr := writeNoteAtomic(p.abs, p.cur, p.next, false); werr != nil {
				return resp, werr
			}
		}
		if p.moveBack != "" {
			if err := os.MkdirAll(filepath.Dir(p.moveBack), 0o755); err != nil {
				return resp, newCliErr("internal", err.Error(), nil)
			}
			if err := os.Rename(p.abs, p.moveBack); err != nil {
				return resp, newCliErr("internal", err.Error(), nil)
			}
		}
		resp.Results = append(resp.Results, opResult{OK: true, Note: p.note})
	}
	removeChangeset(cs.ID)
	return resp, nil
}

// ---- lumi changes -------------------------------------------------------------

const changesUsage = `lumi changes — a book's change feed

Usage:
  lumi changes [<book>] [--after N] [--limit N] [--account U] [--json]

  Bound books: GET /api/vaults/:vault/changes?after=N (notes changed after
  sequence N, tombstones, head, more). Page with --after <head>.
  Local books: the changesets this CLI wrote (undo with lumi undo <id>).
`

func runChangesCmd(args []string, stdout, stderr io.Writer) int {
	jsonOut := hasFlag(args, "--json")
	var bookRef, acct string
	after, limit := int64(0), 0
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasVal := strings.Cut(a, "=")
		next := func() (string, bool) {
			if hasVal {
				return val, true
			}
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		switch name {
		case "-h", "--help":
			fmt.Fprint(stdout, changesUsage)
			return 0
		case "--json":
		case "--after", "--limit", "--book", "--account":
			v, ok := next()
			if !ok {
				return emit(stdout, stderr, jsonOut, nil, usageErr("%s precisa de um valor", name), nil)
			}
			switch name {
			case "--after", "--limit":
				n, err := strconv.ParseInt(v, 10, 64)
				if err != nil || n < 0 {
					return emit(stdout, stderr, jsonOut, nil, usageErr("%s precisa de um número", name), nil)
				}
				if name == "--after" {
					after = n
				} else {
					limit = int(n)
				}
			case "--book":
				bookRef = v
			case "--account":
				acct = v
			}
		default:
			if strings.HasPrefix(a, "-") || bookRef != "" {
				return emit(stdout, stderr, jsonOut, nil, usageErr("argumento inesperado %q", a), nil)
			}
			bookRef = a
		}
	}
	t, cerr := resolveOpTarget(bookRef, "", false)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	page, raw, cerr := bookChanges(t, acct, after, limit, nil)
	if cerr != nil {
		return emit(stdout, stderr, jsonOut, nil, cerr, nil)
	}
	if !t.remote() {
		rows, _ := page["changesets"].([]changesetRow)
		return emit(stdout, stderr, jsonOut, page, nil, func(w io.Writer) {
			if len(rows) == 0 {
				fmt.Fprintln(w, "nenhum changeset local")
			}
			for _, r := range rows {
				fmt.Fprintf(w, "%s  %s  %s  %s\n", r.CreatedAt.Local().Format("2006-01-02 15:04"), r.ID, strings.Join(r.Ops, ","), strings.Join(r.Notes, ", "))
			}
		})
	}
	return emit(stdout, stderr, jsonOut, page, nil, func(w io.Writer) {
		var p struct {
			Notes []struct {
				ID        string `json:"id"`
				Path      string `json:"path"`
				ChangeSeq int64  `json:"change_seq"`
				UpdatedAt string `json:"updated_at"`
			} `json:"notes"`
			Deleted []struct {
				ID  string `json:"id"`
				Seq int64  `json:"seq"`
			} `json:"deleted"`
			Head int64 `json:"head"`
			More bool  `json:"more"`
		}
		_ = json.Unmarshal(raw, &p)
		for _, n := range p.Notes {
			fmt.Fprintf(w, "%6d  %s  %s\n", n.ChangeSeq, n.Path, n.UpdatedAt)
		}
		for _, d := range p.Deleted {
			fmt.Fprintf(w, "%6d  (apagada) %s\n", d.Seq, d.ID)
		}
		more := ""
		if p.More {
			more = fmt.Sprintf(" · há mais: lumi changes %s --after %d", t.book.Name, p.Head)
		}
		fmt.Fprintf(w, "head %d%s\n", p.Head, more)
	})
}

// changesetRow is one local changeset in the local change feed.
type changesetRow struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Ops       []string  `json:"ops"`
	Notes     []string  `json:"notes"`
}

// bookChanges is a book's change feed: GET /changes?after=N for a bound
// book (raw is the server's body), the local changesets this CLI wrote
// for a local one ({local: true, changesets}). Shared by lumi changes and
// lumi mcp's lumi_changes.
func bookChanges(t *opTarget, acct string, after int64, limit int, auth *remoteAuth) (map[string]any, []byte, *cliErr) {
	if !t.remote() {
		rows := []changesetRow{}
		for _, c := range listChangesets() {
			if c.Root != "" && books.SameDir(c.Root, t.root) {
				rows = append(rows, changesetRow{c.ID, c.CreatedAt, c.Ops, c.notes()})
			}
		}
		return map[string]any{"local": true, "changesets": rows}, nil, nil
	}
	s, cerr := bookSession(t.book, acct, auth)
	if cerr != nil {
		return nil, nil, cerr
	}
	q := url.Values{}
	q.Set("after", strconv.FormatInt(after, 10))
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	status, h, data, cerr := s.do(http.MethodGet, "/api/vaults/"+t.book.VaultID+"/changes?"+q.Encode(), nil)
	if cerr != nil {
		return nil, nil, cerr
	}
	if status != http.StatusOK {
		ce, _ := s.failure(status, h, data)
		if status == http.StatusGone {
			ce.Code = "resync_required"
			if ce.Details == nil {
				ce.Details = map[string]any{}
			}
			var g struct {
				Head int64 `json:"head"`
			}
			if json.Unmarshal(data, &g) == nil {
				ce.Details["head"] = g.Head
			}
		}
		return nil, nil, ce
	}
	var page map[string]any
	if err := json.Unmarshal(data, &page); err != nil {
		return nil, nil, newCliErr("internal", "resposta ilegível: "+err.Error(), nil)
	}
	return page, data, nil
}
