package ui

import (
	"encoding/json"
	"time"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// Structured edits outside the board go through the canonical lumi-ops/1
// planners too (SPEC-OPS WP 2.2), so a task toggled in the TUI changes
// the same bytes (and gets the same `✅` stamp on sprint notes) as on the
// web, the Mac app, the server executor and `lumi task toggle`.

// opsToday is the date planners stamp with; tests pin it.
var opsToday = func() string { return time.Now().Format("2006-01-02") }

// planTaskToggle flips the task on body line l (0-based) with task.toggle
// and returns the new body. ok=false when line l is not a task line in
// the lumi-ops sense (e.g. a task inside a blockquote) or the plan fails.
func planTaskToggle(body string, l int, meta map[string]any) (next string, ok bool) {
	defer func() {
		if recover() != nil {
			next, ok = "", false
		}
	}()
	ctx := ops.Ctx{Kind: "markdown", Frontmatter: ops.FrontmatterExternal, Meta: meta, Today: opsToday()}
	out, oerr := ops.Run("note.outline", body, nil, ctx)
	if oerr != nil {
		return "", false
	}
	raw, _ := json.Marshal(out.Result)
	var view struct {
		Tasks []struct {
			Addr json.RawMessage `json:"addr"`
			Line int             `json:"line"`
		} `json:"tasks"`
	}
	if json.Unmarshal(raw, &view) != nil {
		return "", false
	}
	for _, t := range view.Tasks {
		if t.Line != l+1 {
			continue
		}
		args, _ := json.Marshal(map[string]json.RawMessage{"task": t.Addr})
		res, oerr := ops.Run("task.toggle", body, args, ctx)
		if oerr != nil {
			return "", false
		}
		next, err := ops.ApplyWire(body, res.Edits)
		if err != nil {
			return "", false
		}
		return next, true
	}
	return "", false
}
