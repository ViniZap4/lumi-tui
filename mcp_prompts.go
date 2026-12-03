package main

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The harness skills of PHASE3 WP 3.1 as MCP prompts (Claude Code shows
// them as /mcp__lumi__<name>). They only steer the model; every read and
// write still goes through the tools, so scope, read-only mode and the
// server's confirmation rules apply unchanged.

type mcpPrompt struct {
	name, title, desc string
	args              []*mcp.PromptArgument
	writes            bool // hidden under --read-only
	text              func(a map[string]string) string
}

// promptRules is shared by every prompt.
const promptRules = `
Rules:
- Use the lumi tools, never the files on disk. Read before you write; take card/task addresses only from lumi_read_board / lumi_outline.
- Cite every note you rely on as [[book/note#Lx-Ly]] with the line numbers lumi_read_note showed.
- Write in the language of the notes (pt-BR unless they say otherwise); keep lumi's markdown conventions (callouts, - [ ] tasks). Links you write to notes are explicit markdown links relative to the note, [Título](<pasta/Nota.md#Seção>) (lumi's default link_format); write [[wikilinks]] only when the book already uses them consistently. Transclusions are ![[full/path/Nota#Seção]].
- Minimal edits only (lumi_edit_note old_text → new_text, lumi_insert); never rewrite a whole note. Report each changeset_id so the user can undo.
- On stale_address or ambiguous: re-read and retry once. A destructive or tainted write waits for the user to approve it in lumi; on confirmation_denied or confirmation_expired, stop and ask the user. Never run lumi ai approve yourself.`

func bookClause(a map[string]string) string {
	if b := strings.TrimSpace(a["book"]); b != "" {
		return " in the book " + quote(b)
	}
	return " (book: the default one from lumi_books)"
}

var mcpPrompts = []mcpPrompt{
	{
		name: "summarize", title: "Resumir nota", desc: "Summarize a note with line citations.",
		args: []*mcp.PromptArgument{
			{Name: "note", Description: "Note path inside the book", Required: true},
			{Name: "book", Description: "Book name or id (optional)"},
		},
		text: func(a map[string]string) string {
			return "Summarize the lumi note " + quote(a["note"]) + bookClause(a) + ".\n" +
				"Read it with lumi_read_note (lumi_outline for long notes, then read the sections you need). " +
				"Give a short summary (3–8 bullets: decisions, open tasks, dates, people), each bullet citing [[book/note#Lx-Ly]]. Do not edit anything." + promptRules
		},
	},
	{
		name: "ask", title: "Perguntar aos livros", desc: "Answer a question from the notes, citing [[book/note#Lx-Ly]].",
		args: []*mcp.PromptArgument{
			{Name: "question", Description: "The question", Required: true},
			{Name: "book", Description: "Book name or id (optional)"},
		},
		text: func(a map[string]string) string {
			return "Answer this question from the user's lumi notes" + bookClause(a) + ": " + quote(a["question"]) + "\n" +
				"Search with lumi_search (try a few keywords, then mode title/tag), read the best hits with lumi_read_note (use `lines` for long notes), " +
				"and answer only from what the notes say. Every claim cites [[book/note#Lx-Ly]]. If the notes do not answer it, say so plainly. Do not edit anything." + promptRules
		},
	},
	{
		name: "document", title: "Documentar", desc: "Write or update documentation in a note from what the book already says.",
		writes: true,
		args: []*mcp.PromptArgument{
			{Name: "topic", Description: "What to document", Required: true},
			{Name: "note", Description: "Target note (optional; a new note is proposed when absent)"},
			{Name: "book", Description: "Book name or id (optional)"},
		},
		text: func(a map[string]string) string {
			target := "Propose a path for a new note, then create it with lumi_create_note."
			if n := strings.TrimSpace(a["note"]); n != "" {
				target = "Update the note " + quote(n) + ": read it first and change only what is needed."
			}
			return "Document " + quote(a["topic"]) + bookClause(a) + ".\n" +
				"First gather what the book already says (lumi_search, lumi_read_note) and link the sources with explicit markdown links. " + target +
				" Structure with headings, short paragraphs and - [ ] tasks for open points." + promptRules
		},
	},
	{
		name: "brainstorm", title: "Brainstorm", desc: "Brainstorm ideas from the book; optionally lay them out on a canvas.",
		writes: true,
		args: []*mcp.PromptArgument{
			{Name: "topic", Description: "Topic", Required: true},
			{Name: "book", Description: "Book name or id (optional)"},
		},
		text: func(a map[string]string) string {
			return "Brainstorm about " + quote(a["topic"]) + bookClause(a) + ".\n" +
				"Look for related notes first (lumi_search) so ideas build on what exists. Present 8–15 grouped ideas in the chat. " +
				"Only if the user asks, save them: lumi_canvas_create for a canvas (then lumi_canvas_add / lumi_canvas_group), or lumi_insert into a note." + promptRules
		},
	},
	{
		name: "plan_sprint", title: "Planejar sprint", desc: "Plan the next sprint of a lumi project from its backlog.",
		writes: true,
		args: []*mcp.PromptArgument{
			{Name: "project", Description: "Project folder (from lumi_project_list)", Required: true},
			{Name: "book", Description: "Book name or id (optional)"},
		},
		text: func(a map[string]string) string {
			return "Plan the next sprint of the project " + quote(a["project"]) + bookClause(a) + ".\n" +
				"Read lumi_project_status and the backlog board (lumi_read_board), check capacity and overdue cards, and propose a sprint (goal, cards with estimates). " +
				"After the user agrees: lumi_sprint_create if there is no open sprint, then lumi_sprint_plan with the card addresses from the board read." + promptRules
		},
	},
	{
		name: "write", title: "Escrever", desc: "Write or extend a note following instructions.",
		writes: true,
		args: []*mcp.PromptArgument{
			{Name: "note", Description: "Note path inside the book", Required: true},
			{Name: "instructions", Description: "What to write", Required: true},
			{Name: "book", Description: "Book name or id (optional)"},
		},
		text: func(a map[string]string) string {
			return "In the lumi note " + quote(a["note"]) + bookClause(a) + ", do this: " + quote(a["instructions"]) + "\n" +
				"Read the note first and match its tone, language and structure. Append with lumi_insert (heading for a section) or change text with lumi_edit_note; keep the frontmatter." + promptRules
		},
	},
}

func (m *lumiMCP) addPrompts() {
	for _, p := range mcpPrompts {
		if m.cfg.readOnly && p.writes {
			continue
		}
		p := p
		m.server.AddPrompt(&mcp.Prompt{Name: p.name, Title: p.title, Description: p.desc, Arguments: p.args},
			func(ctx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				a := req.Params.Arguments
				if a == nil {
					a = map[string]string{}
				}
				for _, arg := range p.args {
					if arg.Required && strings.TrimSpace(a[arg.Name]) == "" {
						return nil, newCliErr("invalid_args", "falta o argumento "+arg.Name, nil)
					}
				}
				return &mcp.GetPromptResult{
					Description: p.desc,
					Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: p.text(a)}}},
				}, nil
			})
	}
}
