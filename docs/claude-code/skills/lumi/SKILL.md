---
name: lumi
description: Read and edit the user's lumi notes (books/livros, kanban boards, canvases, projects and sprints) through the lumi MCP server. Use when the user mentions lumi, their notes, livros, a board, a sprint, or asks to summarize, search, document or plan from their notes.
---

# Working with lumi through MCP

lumi keeps markdown notes in **books** (livros). The `lumi` MCP server
(`claude mcp add lumi -- lumi mcp`) exposes one tool per `lumi-ops/1`
operation plus `lumi_books`, `lumi_changes` and `lumi_undo`. Local books are
edited in place on disk with the same planners the apps use; books bound to a
server go through its `/ops` executor, so live collaborators see your edits
as a peer.

Use the tools, never the files on disk: a direct file write bypasses the
CRDT, the undo log and the server's permission checks.

## Find your way

1. `lumi_books` — which books exist and which one is the default target.
2. `lumi_search` (`mode`: `text`, `title`, `tag`, `link`) to find notes.
3. `lumi_outline` for a note's headings, tasks (with addresses) and links;
   `lumi_read_board` for a board's lanes and cards (with addresses);
   `lumi_read_canvas` for a canvas; `lumi_project_list` /
   `lumi_project_status` / `lumi_sprint_status` for projects.
4. `lumi_read_note` returns the text with 1-based line numbers; pass
   `lines: {from, to}` to read part of a long note.

Every tool takes `book` (name or id; optional when there is a default) and,
for single-note tools, `note` (path inside the book, `.md` optional).

## Read before you write

- **Addresses come from reads.** A card is `{"lane","h","i"}` or `{"id"}`, a
  task or list item is `{"h","n"}` or `{"id"}`. Copy them from
  `lumi_read_board` / `lumi_outline`; never compute or guess a hash.
- **`stale_address` / `ambiguous`:** the note changed since your read.
  `error.details.fresh` usually holds a fresh outline or board: take the new
  address from it (or read again) and retry **once**. Do not loop.
- **`not_found`:** check the path with `lumi_search` (mode `title`).
- **`invalid_args`:** fix the arguments; the input schema is the contract.

## Make minimal edits

- `lumi_edit_note` replaces exact `old_text` spans with `new_text` (include
  enough context to be unique). Never rewrite a whole note to change a line.
- `lumi_insert` appends a paragraph at the end of a note or of a heading's
  section; `lumi_task_add`, `lumi_toggle_task`, `lumi_board_add_card`,
  `lumi_board_move_card`, `lumi_card_set_meta` … are one small edit each.
- `lumi_set_frontmatter` changes properties; `id` and `created_at` are
  immutable.
- Use `dry_run: true` to preview a large or risky change.
- Keep lumi's markdown: `> [!note]` callouts, `- [ ]` tasks, `==mark==`,
  `[[wikilinks]]`, and the note's language (usually pt-BR).

## Undo and confirmation

- Every write returns a `changeset_id`. Tell the user; `lumi_undo` reverts
  it (it fails with `stale_address`, changing nothing, if that text was
  edited since). `lumi_changes` lists recent changes.
- Destructive tools (`lumi_board_delete_card`, `lumi_lane_delete`,
  `lumi_task_delete`, `lumi_canvas_node_remove`, `lumi_canvas_edge_remove`,
  `lumi_undo`) are marked destructive, so Claude Code asks the user first.
- With an agent token, a destructive write (and any write after the run
  read a shared book) needs a person's approval. The tool call then waits:
  lumi tells the user to approve in the lumi app or with
  `lumi ai approve <id>` in their own terminal, and the call returns when
  they decide. You cannot approve: never run `lumi ai approve` or
  `lumi ai deny` yourself (they refuse without a real terminal anyway).
- `confirmation_denied`: the user said no. Do not retry; ask what they want.
  `confirmation_expired`: nobody decided within 2 minutes; ask before trying
  again.
- `ai_policy_off` / `ai_policy_read_only`: a book admin limited AI on that
  book. `ai_consent_required` / `ai_consent_denied`: the user has not allowed
  (or refused) AI on that book. `agent_forbidden`: outside what an agent
  token may do (another book, members, settings). Tell the user; never work
  around any of these by editing files or calling the API yourself.
- `forbidden` means the book is out of this server's scope (`--book`), is a
  read-only mirror, or the account lacks the permission. Do not work around
  it by editing files.

## Cite what you read

When you answer from notes, cite each source as `[[book/note#Lx-Ly]]` with
the line numbers from `lumi_read_note`, e.g. `[[Trabalho/reuniões/2026-12-01#L4-L9]]`.
If the notes do not answer the question, say so.

## Prompts

The server also ships prompts (`/mcp__lumi__summarize`, `ask`, `document`,
`brainstorm`, `plan_sprint`, `write`) that apply these rules to common tasks,
and resources: `lumi://books` and `lumi://book/<book>/note/<path>`.
