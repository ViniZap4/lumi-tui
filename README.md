# lumi-tui

> **🚧 Work in progress** — lumi is under active development. Features may change, break, or be incomplete.

Terminal UI client for [lumi](https://github.com/ViniZap4/lumi) — a local-first, markdown-based note-taking system.

Built with [Go](https://golang.org) and [Bubbletea](https://github.com/charmbracelet/bubbletea).

## Features

- The floating explorer is the only navigation: a centred overlay with
  yazi Miller columns (parent | list | preview), or a full-height sheet on
  terminals under 100×30. Open it with `-`, `<leader>e`, `:explore`, the
  palette or the `≡ notes` button (mouse); `⏎` opens here, `⌃v`/`⌃s` in a
  split, `Esc`/`q` close. Inside: the same keymap as the web and Apple
  clients (`?` shows it): `j/k gg G ⌃d ⌃u` + counts, `h/l`, `H/L` history,
  `~` root, `/` filter + `n/N`, `a` new (`a/b/name`, `dir/`), `r`
  rename/move, `d` delete, `y/p` copy, `m` move, `.` hidden, `zp` preview,
  `R` refresh, `e/i` edit, `E` the other editor, `⌃h/⌃l` column focus
- Books in the same overlay: `gb` (or `h` at the book root) shows the
  Livros shelf, every book grouped under its account with its sync state;
  `j/k` cross groups, and with 3+ accounts `h` climbs to "Contas e
  servidores". `[ ]` and `g1–9` switch, `gh` goes back to this book. A server book with
  no folder on this device is cloned in place: `c` / `⏎` (or the preview's
  clickable action) proposes `<books_dir>/<slug>` (Settings, default
  `~/lumi`), shows live progress (`Esc` cancels and cleans up), registers it
  exactly like `lumi vault clone` and opens it; `L` binds it to a folder you
  already have. A signed-out account gets the sign-in card first
- Opening a book shows its last opened note (per book, kept in
  `~/.config/lumi/state/last-notes.json`, never in the book folder);
  otherwise a calm home (book, sync state, recent notes) with the explorer
  open
- Motion that feels alive (harmonica springs): the overlay grows from the
  centre, rows stagger in, new panes slide open, toasts slide, the mode pill
  morphs, the sync dot breathes while syncing and pulses on a remote change.
  Frames tick only while something moves; Settings → "Reduce motion" or
  `NO_MOTION=1` / `REDUCE_MOTION=1` turn it off
- Prose preview: glamour + chroma highlighting, task boxes, tables,
  `> [!note]` callouts as coloured boxes, footnotes, ```` ```mermaid ````
  blocks framed as "◇ mermaid · <kind>" (simple flowcharts and sequence
  diagrams drawn in box-drawing text, other kinds show their source)
- Command legend (which-key for `g`/`z`/counts) above a status line with the
  book's sync state and pending pushes
- Mouse: click selects, double-click opens, wheel scrolls (toggle in settings)
- Offline-safe sync: 3-way `/diff` pushes guarded by the note's `crdt_epoch`
  (a recreated note never absorbs an old offline edit; it is kept as
  "(conflito offline)")
- Two first-class editors: the built-in vim editor (modes with cursor
  shapes, motions, operators, counts, text objects, registers incl. the
  system clipboard / OSC 52, `.`, undo/redo, visual `v V ⌃v`, search, `:s`
  with ranges, macros, `jj`-style escape sequences, a safe
  `~/.config/lumi/vimrc` subset) and your `$VISUAL`/`$EDITOR`.
  Settings → "Editor padrão" picks what `i`/`e` open; `E` and `:edit!`
  open the other. Both save through the epoch-checked 3-way push.
- Views: prose reader with a read-only vim cursor (`h j k l w b e 0 $ gg G`,
  counts, `/ n N`, `v V ⌃v` selection, `y`/`yy` to the clipboard; `⏎/gf`
  follow the link under the cursor, `⌃w f/F` in a split, `gx` browser
  (on a mermaid diagram: the note in the app / web),
  `Tab` next link, `K` link card, `⏎`/`x` toggle a task; click a link to
  follow it), source, source+preview (`⌃l` reads the preview with the same
  cursor), kanban boards and JSON Canvas with Reading | Edit | Source
  (`i` edits a board, `Esc` back to Reading); `zv` cycles
- Panes: `⌃w v/s/q/o/=/hjkl/w/p/f/F/z`, `:vs`/`:sp`/`:zoom`, layout kept
  per book; `q` closes a pane (the last one goes to the home); `⌃w z` or
  the header's ⤢ zooms a pane tmux-style
- Floating explorer: footer legend (clickable, item count), kind glyphs
  (▤ note, ▥ board, ◈ canvas; `LUMI_ASCII=1` for ASCII), canvas outline
  and mini-board previews, inline `open · ⇥ right · ⇩ below` actions and a
  right-click menu
- Rendering: frames go out as DEC 2026 synchronized updates with compact
  SGR, so scrolling never flickers
- Accounts and servers inside the TUI (`ga`): servers → accounts → books,
  each server checked live (`GET /api/info`: online/offline, latency, name
  and version), accounts with session expiry, link state with Lumi.app
  (vinculada ao app / aguardando aprovação no app) and book count; sign
  in, `v` link with Lumi.app (device link, the app confirms), `s` sign out
  of this terminal only, `S` sign out on this Mac (terminal and app),
  `d`/`D` remove account/server, add server, web address, `c`/`L`
  clone/link a book folder — keys and clickable buttons. The sign-in card
  validates the URL as you type, masks the password (`⌃t` shows it) and
  reports wrong password / rate limit / unreachable / TLS inline
- One account registry with Lumi.app on the same machine
  (`~/.config/lumi/accounts.yaml` v3, no secrets; this TUI's tokens in
  `tokens.yaml`, 0600): accounts added, signed out or removed in either
  show up in the other within a second; `lumi accounts link` asks the app
  for a session, `lumi accounts signout [--mac]`, and the TUI answers the
  app's link requests on its own
- `lumi open [<book>[/<note>]] [--web]` opens the Lumi app (macOS,
  `lumi://`) or the web client
- `lumi read|outline|board|search|append|card …|task …` and `lumi op <name>`
  read and edit books from the shell or an agent (`lumi-cli/1`: `--json`,
  stable exit codes, `lumi undo`); boards and task toggles in the TUI use
  the same canonical `lumi-ops/1` planners as every other client
- Inline images in the reader (timg/chafa/viu), wiki-links, 12 themes

## Build & Run

```bash
go build -o lumi
./lumi /path/to/notes
```

## Usando o lumi pela linha de comando / por agentes

O `lumi` lê e edita livros direto do terminal, com as mesmas operações
que o app, a web e o servidor usam (`lumi-ops/1`, `docs/SPEC-OPS.md`). Foi
feito para você e para agentes (Claude no terminal, scripts): toda
operação aceita `--json` e devolve um único documento JSON no stdout, com
códigos de saída estáveis.

**Descobrir o que existe**

```bash
lumi op --list                 # todas as operações, com argumentos (do registro)
lumi op --list --json          # o mesmo em JSON, com os schemas
lumi help op card.move         # uma operação: argumentos, formatos, exemplos
```

**Ler**

```bash
lumi read Trabalho/inbox                 # texto da nota (livro/nota; ".md" opcional)
lumi read --book Trabalho inbox --lines 1-20
lumi outline Trabalho/inbox              # títulos, tarefas (com endereço), links
lumi board Trabalho/sprints/2026-S49     # colunas e cartões, cada um com seu endereço
lumi search "reunião" --book Trabalho
```

**Editar**

```bash
lumi append Trabalho/inbox "comprar pão"           # bloco no fim da nota
lumi append Trabalho/inbox --heading Hoje -        # texto do stdin, no fim da seção
lumi task toggle Trabalho/inbox --task '{"h":"9be1c2d0","n":0}' --checked
lumi card add Trabalho/quadro --lane "A fazer" "Escrever o relatório"
lumi card move Trabalho/quadro --card '{"lane":"A fazer","h":"3f9a12c0","i":2}' --to-lane Feito
lumi note create ideias/nova --book Trabalho --text "# Nova ideia"
lumi op note.edit Trabalho/inbox --args '{"edits":[{"old_text":"pão","new_text":"pão integral"}]}'
```

- Endereços (`--card`, `--task`) vêm de `lumi board` / `lumi outline`
  (ou do `--json`). Se a nota mudou desde a leitura, a operação falha com
  saída 5 e `error.details.fresh` traz uma leitura nova: releia e tente
  uma vez.
- Cada argumento do registro funciona como flag (`--to-lane`, `--heading`)
  ou dentro de `--args '{…}'`; `--args -` lê o JSON do stdin.
- `--dry-run` planeja e mostra as edições sem aplicar nada.
- Toda escrita devolve um `changeset_id`: `lumi undo <id>` desfaz (só se
  os bytes inseridos ainda estiverem lá). `lumi changes Trabalho
  [--after N]` mostra o feed de mudanças do livro (em livros locais, os
  changesets locais).

**Livros com servidor e livros locais**

- Livros ligados a um servidor usam `POST /api/vaults/:vault/ops` com uma
  chave de idempotência nova por chamada; repetir depois de uma queda de
  rede é seguro. O token vem do `tokens.yaml` (de `lumi login`), nunca da
  linha de comando. Sem rede: saída 7, nada fica na fila.
- Livros locais (e pastas soltas, `--book ./pasta`) são planejados aqui,
  com os mesmos planejadores, e gravados com trava + troca atômica do
  arquivo. Os changesets locais (`lcs_…`) ficam 30 dias no cache.

**Saída `--json` e códigos de saída** (`lumi-cli/1`)

```json
{"ok": true, "data": {"changeset_id": "cs_…", "results": [{"ok": true, "note": "…", "result": {…}}]}}
{"ok": false, "error": {"code": "stale_address", "message_pt": "…", "details": {"fresh": {…}}}}
```

| Saída | Significado |
|---|---|
| 0 | ok |
| 1 | erro interno |
| 2 | uso ou argumentos inválidos (validados antes de qualquer rede) |
| 3 | sem sessão / sessão expirada (`lumi login`) |
| 4 | livro ou nota não encontrados |
| 5 | conflito ou endereço desatualizado (`stale_address`, `ambiguous`, …) |
| 6 | a nota recomeçou outra história (`lineage_changed`) |
| 7 | servidor inacessível |
| 8 | sem permissão (inclui espelhos somente leitura) |
| 9 | precisa de confirmação: rode de novo com `--confirm <token>` |
| 10 | limite de taxa (`details.retry_after`) |

Um sucesso parcial (207) sai com o código da primeira operação que
falhou, e o `--json` mostra todos os resultados. `message_pt` é para
pessoas; agentes leem `code` e `details`.

## Usando com o Claude Code (MCP)

`lumi mcp` é um servidor MCP (stdio) para o Claude Code — ou qualquer
cliente MCP — ler e editar os seus livros com as mesmas operações da linha
de comando. O Claude Code usa a sua própria assinatura; o lumi nunca vê
credencial de modelo.

```bash
claude mcp add lumi -- lumi mcp                         # todos os livros
claude mcp add lumi -- lumi mcp --book Trabalho         # só um livro (repita --book para mais)
claude mcp add lumi-leitura -- lumi mcp --read-only     # só leitura: nenhuma ferramenta de escrita
```

- **Ferramentas:** uma por operação do registro `lumi-ops/1`, com o nome
  MCP do registro (`lumi_read_note`, `lumi_board_move_card`,
  `lumi_toggle_task`, …), o schema dos argumentos e as dicas
  `readOnlyHint` / `destructiveHint` / `idempotentHint` — por isso o
  Claude Code pede a sua aprovação antes de apagar cartões, colunas ou
  tarefas. Mais `lumi_books` (livros), `lumi_changes` (feed de mudanças)
  e `lumi_undo` (desfaz um changeset). Toda ferramenta aceita `book`; as
  de uma nota, `note`; as de escrita, `dry_run`.
- **Resultado:** o mesmo envelope do `--json` (`{ok, data}` ou
  `{ok:false, error:{code, message_pt, details}}`) como conteúdo
  estruturado, mais um resumo em texto; `lumi_read_note` mostra o texto
  com números de linha (para citar `[[livro/nota#L4-L9]]`). Erros voltam
  como erro de ferramenta, então o modelo relê a nota num
  `stale_address`.
- **Recursos:** `lumi://books` e `lumi://book/<livro>/note/<caminho>`.
  **Prompts:** `summarize`, `ask` (respostas citam `[[livro/nota#Lx-Ly]]`),
  `document`, `brainstorm`, `plan_sprint`, `write` — no Claude Code,
  `/mcp__lumi__ask`.
- **Escopo:** só livros registrados (`lumi books list`); pastas soltas e
  arquivos fora dos livros ficam de fora. Com `--book`, só aqueles livros.
- **Execução:** idêntica à da CLI — livros locais são planejados aqui e
  gravados com trava + troca atômica; livros com servidor usam
  `POST /api/vaults/:vault/ops` com uma chave de idempotência por chamada.
  Sem rede, a escrita falha (nada fica na fila).
- **Quem aparece como autor:** sem token de agente, o `lumi mcp` usa a sua
  sessão do terminal (`lumi login`) e avisa no stderr; o servidor registra
  as escritas como `op:tui`. Com um token de agente `lpk_`, elas ficam como
  `ai:mcp`, com o limite e as confirmações de agente do servidor. O token
  vem de uma variável de ambiente (`--token-env NOME`, com
  `--token-server URL` se houver mais de um servidor) ou do arquivo
  `~/.config/lumi/agent-tokens.yaml` (permissão 0600), nunca da linha de
  comando:

  ```yaml
  tokens:
    - server: https://lumi-api.exemplo
      token: lpk_…
  ```

  Cada chamada leva o cabeçalho `Lumi-Agent-Run` (um id por sessão MCP).
  Quando o servidor pede confirmação (`needs_confirmation`, para escritas
  destrutivas ou contaminadas de agentes), o agente não consegue
  confirmar sozinho: a ferramenta devolve o id do token e quem confirma é
  você, no app do lumi ou na CLI.
- **Skill do Claude Code:** copie `docs/claude-code/skills/lumi/` para
  `~/.claude/skills/lumi/` (ou `.claude/skills/` do projeto). Ela ensina
  a ler antes de escrever, usar endereços, reler num `stale_address`,
  fazer edições mínimas e citar as notas.

## Documentation

Full docs at [lumi-note.vercel.app/#/docs](https://lumi-note.vercel.app/#/docs).

## Part of lumi

This is a component of the [lumi monorepo](https://github.com/ViniZap4/lumi).