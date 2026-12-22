// Package linkmove moves or renames a note inside a book folder and
// rewrites the links that point at it (and the moved note's own relative
// links) with the lumi-ops/1 note.move planner (SPEC-OPS §7.8), in inline
// frontmatter mode. The explorer (`r`, `m`) previews the plan ("Atualizar
// N links em M notas") and applies it with or without the rewrites.
package linkmove

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/ops"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
)

// maxNote: larger files are listed (resolution) but never rewritten.
const maxNote = 4 << 20

// Plan is a planned move: the input it was planned on and the steps.
type Plan struct {
	Root, From, To string // From/To are book-relative, slash-separated
	in             ops.MultiIn
	out            *ops.MultiOutput
	// Links is the number of links rewritten, Notes the notes holding
	// them (the moved note included when its own links change).
	Links, Notes int
}

// LoadBook reads a book folder for the link planners: the text of every
// note (.md, .canvas) and the path of every other file (attachments).
// Dot folders and dot files are skipped.
func LoadBook(root string) (ops.MultiIn, error) {
	in := ops.MultiIn{Notes: map[string]ops.NoteIn{}}
	err := filesystem.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, rerr := filepath.Rel(root, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		low := strings.ToLower(rel)
		if !strings.HasSuffix(low, ".md") && !strings.HasSuffix(low, ".canvas") {
			in.Paths = append(in.Paths, rel)
			return nil
		}
		if info, ierr := d.Info(); ierr == nil && info.Size() > maxNote {
			in.Paths = append(in.Paths, rel)
			return nil
		}
		data, rerr := os.ReadFile(p)
		if rerr != nil {
			in.Paths = append(in.Paths, rel)
			return nil
		}
		in.Notes[rel] = ops.NoteIn{Text: string(data)}
		return nil
	})
	return in, err
}

// PlanMove plans moving the note at from to to (book-relative paths).
func PlanMove(root, from, to string) (*Plan, error) {
	in, err := LoadBook(root)
	if err != nil {
		return nil, err
	}
	args, _ := json.Marshal(map[string]string{"path": from, "to": to})
	out, oerr := run(in, args)
	if oerr != nil {
		switch oerr.Code {
		case ops.ErrConflict:
			return nil, fmt.Errorf(i18n.T(i18n.CliLinkmoveExists), to)
		case ops.ErrNotFound:
			return nil, fmt.Errorf(i18n.T(i18n.CliLinkmoveNoNote), from)
		}
		return nil, fmt.Errorf("%s", oerr.Message)
	}
	p := &Plan{Root: root, From: from, To: to, in: in, out: out}
	if r, ok := out.Result.(map[string]any); ok {
		if s, ok := r["to"].(string); ok {
			p.To = s
		}
		if f, ok := r["from"].(string); ok {
			p.From = f
		}
	}
	for _, s := range out.Steps {
		if n := len(s.Edits); n > 0 {
			p.Links += n
			p.Notes++
		}
	}
	return p, nil
}

func run(in ops.MultiIn, args json.RawMessage) (out *ops.MultiOutput, oerr *ops.OpError) {
	defer func() {
		if r := recover(); r != nil {
			out, oerr = nil, &ops.OpError{Code: "internal", Message: fmt.Sprint("planner panic: ", r)}
		}
	}()
	return ops.RunMulti("note.move", in, args, ops.Ctx{Frontmatter: ops.FrontmatterInline})
}

// Apply moves the note and, when rewrite is set, writes every link
// rewrite. Each file is checked against the text it was planned on and
// replaced atomically; a note changed meanwhile stops the apply with an
// error (the steps before it stay applied, the move first).
//
// A note reached through a link out of the book stops it before any write.
func (p *Plan) Apply(rewrite bool) error {
	for _, s := range p.out.Steps {
		if rewrite && len(s.Edits) > 0 && !filesystem.Inside(p.Root, p.abs(s.Note)) {
			return fmt.Errorf("%s: %w", s.Note, filesystem.ErrOutside)
		}
		if s.MoveTo != "" && !filesystem.Inside(p.Root, filepath.Dir(p.abs(s.MoveTo))) {
			return fmt.Errorf("%s: %w", s.MoveTo, filesystem.ErrOutside)
		}
	}
	for _, s := range p.out.Steps {
		cur := p.in.Notes[s.Note].Text
		next := cur
		if rewrite {
			var err error
			if next, err = ops.ApplyWire(cur, s.Edits); err != nil {
				return err
			}
		}
		abs := p.abs(s.Note)
		if next != cur {
			if err := writeAtomic(p.Root, abs, cur, next); err != nil {
				return err
			}
		}
		if s.MoveTo != "" {
			dst := p.abs(s.MoveTo)
			if _, err := os.Lstat(dst); err == nil {
				if a, e1 := os.Stat(abs); e1 != nil || !sameFile(a, dst) {
					return fmt.Errorf(i18n.T(i18n.CliLinkmoveExists), s.MoveTo)
				}
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := os.Rename(abs, dst); err != nil {
				return err
			}
		}
	}
	return nil
}

// AbsTo is the moved note's absolute path.
func (p *Plan) AbsTo() string { return p.abs(p.To) }

func (p *Plan) abs(rel string) string { return filepath.Join(p.Root, filepath.FromSlash(rel)) }

func sameFile(a os.FileInfo, b string) bool {
	sb, err := os.Stat(b)
	return err == nil && os.SameFile(a, sb)
}

// writeAtomic replaces abs with next when it still holds prev, through a
// temp file and a rename in the same folder (the mode is kept). A link that
// leaves root is refused.
func writeAtomic(root, abs, prev, next string) error {
	if !filesystem.Inside(root, abs) {
		return fmt.Errorf("%s: %w", filepath.Base(abs), filesystem.ErrOutside)
	}
	st, err := os.Stat(abs)
	if err != nil {
		return err
	}
	cur, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	if string(cur) != prev {
		return fmt.Errorf(i18n.T(i18n.CliLinkmoveChanged), filepath.Base(abs))
	}
	abs = filesystem.RealPath(abs) // a symlinked note keeps its link
	tmp, err := os.CreateTemp(filepath.Dir(abs), "."+filepath.Base(abs)+".lumi-move-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.WriteString(next)
	if werr == nil {
		werr = tmp.Sync()
	}
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, st.Mode().Perm())
	}
	if werr == nil {
		werr = os.Rename(name, abs)
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}
