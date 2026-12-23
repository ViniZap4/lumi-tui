package i18n

// CLI usage texts (lumi --help and each subcommand's help).

const (
	CliUsageAccounts Key = "cli.usage.accountsUsage"
	CliUsageAi       Key = "cli.usage.aiUsage"
	CliUsageBooks    Key = "cli.usage.booksUsage"
	CliUsageChanges  Key = "cli.usage.changesUsage"
	CliUsageClone    Key = "cli.usage.cloneUsage"
	CliUsageCopy     Key = "cli.usage.copyUsage"
	CliUsageDates    Key = "cli.usage.datesUsage"
	CliUsageLogin    Key = "cli.usage.loginUsage"
	CliUsageManage   Key = "cli.usage.manageUsage"
	CliUsageOp       Key = "cli.usage.opUsage"
	CliUsageOpen     Key = "cli.usage.openUsage"
	CliUsageProjects Key = "cli.usage.projectsUsage"
	CliUsageSync     Key = "cli.usage.syncUsage"
	CliUsageTransfer Key = "cli.usage.transferUsage"
	CliUsageUndo     Key = "cli.usage.undoUsage"
	CliUsageMain     Key = "cli.usage.usage"
	CliUsageVault    Key = "cli.usage.vaultUsage"
)

func init() {
	def(map[Key][2]string{
		CliUsageAccounts: {`lumi accounts — servidores conectados (compartilhados com o Lumi.app)

Uso:
  lumi accounts [--verify]
  lumi accounts link [<url-do-servidor>] [--account <usuário>]
  lumi accounts signout <url-do-servidor> [--account <usuário>] [--mac]
  lumi accounts remove <url-do-servidor> [--account <usuário>]

  Lista todas as contas desta máquina (servidor + usuário; um servidor pode
  ter várias). A lista em ~/.config/lumi/accounts.yaml é compartilhada com o
  Lumi.app; cada cliente tem a própria sessão. A validade do token é vista
  no uso; --verify consulta /api/users/me de cada servidor.

  link      entra neste terminal por um Lumi.app aberto (link de aparelho,
            aprovado no app); sem servidor, todas as contas que
            precisam
  signout   sai da conta só neste terminal; com --mac, sai dela neste
            Mac (terminal e Lumi.app; em Linux e Windows, neste
            computador)
  remove    sai da conta neste Mac (ou computador) e a tira da lista
`, `lumi accounts — signed-in servers (shared with Lumi.app)

Usage:
  lumi accounts [--verify]
  lumi accounts link [<server-url>] [--account <username>]
  lumi accounts signout <server-url> [--account <username>] [--mac]
  lumi accounts remove <server-url> [--account <username>]

  Lists every account on this machine (server + username; a server may
  have several). The list in ~/.config/lumi/accounts.yaml is shared with
  Lumi.app; each client keeps its own session. Token validity is checked
  lazily on use; --verify probes each server's /api/users/me.

  link      sign this terminal in through a running Lumi.app (device link,
            approved in the app); without a server, every account that
            needs it
  signout   sign out of the account in this terminal only; with --mac,
            sign out of it on this Mac (terminal and Lumi.app; on Linux
            and Windows, on this computer)
  remove    sign out of the account on this Mac (or computer) and remove
            it from the list
`},
		CliUsageAi: {`lumi ai — tokens de IA, aprovações, política do livro e consentimento

Uso:
  lumi ai token create --name N [--runtime mcp] [--provider P]
                       (--book B… | --all-books) [--scope read|write|destructive]
                       [--ttl 90d] [--save | --no-save] [--consent always|once|never|skip]
  lumi ai token list
  lumi ai token revoke <id | prefixo>
  lumi ai pending                       confirmações esperando uma pessoa
  lumi ai approve <id>                  aprova (só num terminal de verdade; digite sim)
  lumi ai deny <id>                     recusa (idem)
  lumi ai policy <livro> [off|read|on|default]   ver ou mudar a política (admin do livro)
  lumi ai consent list
  lumi ai consent set [--book B | --all-books] [--provider P] always|once|never
  lumi ai consent erase <id> | --all [--yes]
  lumi ai consent export [--out arquivo.json]

Opções comuns: --server URL (qual servidor), --account U, --json.
Tudo aqui usa a sua sessão do terminal (lumi login), nunca um token lpk_.

Fluxo com o Claude Code:
  lumi ai token create --name "Claude Code" --book Pessoal --scope write --save
  claude mcp add lumi -- lumi mcp
  # quando a IA quiser apagar algo: aprove no app lumi ou com lumi ai approve <id>
`, `lumi ai — AI tokens, approvals, book policy and consent

Usage:
  lumi ai token create --name N [--runtime mcp] [--provider P]
                       (--book B… | --all-books) [--scope read|write|destructive]
                       [--ttl 90d] [--save | --no-save] [--consent always|once|never|skip]
  lumi ai token list
  lumi ai token revoke <id | prefix>
  lumi ai pending                       confirmations waiting for a person
  lumi ai approve <id>                  approve (only on a real terminal; type sim)
  lumi ai deny <id>                     decline (same)
  lumi ai policy <book> [off|read|on|default]   see or change the policy (book admin)
  lumi ai consent list
  lumi ai consent set [--book B | --all-books] [--provider P] always|once|never
  lumi ai consent erase <id> | --all [--yes]
  lumi ai consent export [--out file.json]

Common options: --server URL (which server), --account U, --json.
Everything here uses your terminal session (lumi login), never an lpk_ token.

With Claude Code:
  lumi ai token create --name "Claude Code" --book Personal --scope write --save
  claude mcp add lumi -- lumi mcp
  # when the AI wants to delete something: approve in the lumi app or with lumi ai approve <id>
`},
		CliUsageBooks: {`lumi books — gerencia os livros: pastas locais e livros de servidor

Um livro é um espaço separado de notas. Ele vive só neste aparelho
(local) ou está ligado a exatamente um (servidor, conta, livro). O registro
é ~/.config/lumi/books.yaml, compartilhado com o lumi-apple. No primeiro uso
ele é importado uma vez de vaults.yaml, que fica intacto para clientes antigos.

Uso:
  lumi books [list]                 lista os livros na ordem do seletor (g1..g9)
  lumi books refresh                busca os livros de cada conta; os novos
                                    viram livros, as cópias federadas viram
                                    alternativas de um só livro
  lumi books link <pasta> [--name <nome>]
                                    registra uma pasta como livro local
  lumi books link <pasta|livro> --server <url> [--account <usuário>] [--vault <slug|id>]
                                    liga um livro (ou pasta) a um livro do servidor;
                                    também repara uma "ligação incompleta"
  lumi books link <pasta> --server <url> (--create [--name <nome>] | --into <slug|id>)
                    [--account <usuário>] [--dry-run] [--resume] [--json] [--yes]
                    [--job-in-book] [--no-write-ids]
                                    envia a pasta para o servidor (cria um livro
                                    ou mescla em um existente): mostra o que sai
                                    do aparelho, pergunta cada conflito, grava um
                                    job retomável (--resume) e imprime o relatório.
                                    --yes aceita o aviso e usa keep_both.
  lumi books unlink <livro>         ligado+pasta -> livro local (o servidor
                                    não muda); senão, sai da lista.
                                    Nenhum arquivo é apagado.
  lumi books rename <livro> <nome>  local: renomeia aqui; ligado: renomeia o
                                    livro para todos os membros (vault.manage)
  lumi books use <livro>            torna <livro> o livro ativo (atalho: switch)

<livro> é o id do livro, a posição (a partir de 1), a pasta ou o nome.
'lumi vaults' é atalho de 'lumi books list' e só lê este aparelho.
Com --access, pergunta aos servidores o acesso de cada livro ligado (nível,
"via grupo …", somente leitura, sem acesso).
`, `lumi books — manage books (livros): local folders and server vaults

A book is a separate space of notes. It lives only on this device
(local) or is bound to exactly one (server, account, vault). The registry
is ~/.config/lumi/books.yaml, shared with lumi-apple. On first use it is
imported once from vaults.yaml, which is left untouched for older clients.

Usage:
  lumi books [list]                 list books in picker order (g1..g9)
  lumi books refresh                fetch every account's vaults; new ones
                                    become books, federated copies become
                                    alternates of a single book
  lumi books link <path> [--name <name>]
                                    register a folder as a local book
  lumi books link <path|book> --server <url> [--account <user>] [--vault <slug|id>]
                                    bind a book (or folder) to a server vault;
                                    also repairs an "incomplete binding"
  lumi books link <path> --server <url> (--create [--name <name>] | --into <slug|id>)
                    [--account <user>] [--dry-run] [--resume] [--json] [--yes]
                    [--job-in-book] [--no-write-ids]
                                    upload the folder to the server (create a
                                    book or merge into an existing one): shows
                                    what leaves the device, asks about each
                                    conflict, keeps a resumable job (--resume)
                                    and prints the report. --yes accepts the
                                    notice and uses keep_both.
  lumi books unlink <book>          bound+folder -> local book (server
                                    untouched); otherwise remove from list.
                                    Files are never deleted.
  lumi books rename <book> <name>   local: renames here; bound: renames the
                                    vault for every member (vault.manage)
  lumi books use <book>             make <book> the active book (alias: switch)

<book> is a book id, its 1-based position, its folder path or its name.
'lumi vaults' is an alias of 'lumi books list' and reads this device only.
With --access, it asks the servers for each bound book's access (level,
"via group …", read-only, no access).
`},
		CliUsageChanges: {`lumi changes — o feed de mudanças de um livro

Uso:
  lumi changes [<livro>] [--after N] [--limit N] [--account U] [--json]

  Livros ligados: GET /api/vaults/:vault/changes?after=N (notas mudadas depois
  da sequência N, remoções, head, more). Pagine com --after <head>.
  Livros locais: os changesets que este CLI gravou (desfaça com lumi undo <id>).
`, `lumi changes — a book's change feed

Usage:
  lumi changes [<book>] [--after N] [--limit N] [--account U] [--json]

  Bound books: GET /api/vaults/:vault/changes?after=N (notes changed after
  sequence N, tombstones, head, more). Page with --after <head>.
  Local books: the changesets this CLI wrote (undo with lumi undo <id>).
`},
		CliUsageClone: {`lumi vault clone — traz um livro do servidor para uma pasta local

Uso:
  lumi vault clone <url-do-servidor>/<slug> [<pasta>] [--name <nome>] [--force]
  lumi vault clone --server <url> --slug <slug> [<pasta>] [--name <nome>] [--force]

Comportamento:
  * Lê ~/.config/lumi/accounts.yaml para achar uma conta conectada no
    servidor. Rode 'lumi login <url-do-servidor>' antes.
  * Lista todas as notas do livro (em páginas) e baixa cada uma por
    GET /api/vaults/:vault/notes/:id/content. Os arquivos vão para <pasta>/<note.path>.
  * Baixa também os anexos do livro (imagens, mídia, PDF: GET
    /api/vaults/:vault/files), pulando os arquivos cujo sha256 já
    confere.
  * Pula arquivos que já existem no disco, a menos que passe --force (então
    rodar de novo um clone parcial é seguro).
  * Registra a pasta em ~/.config/lumi/vaults.yaml para ela
    aparecer no seletor e em 'lumi vaults'.

Opções:
  --server <url>    URL do servidor (quando não vem no primeiro argumento).
  --slug <slug>     Slug do livro (quando não vem no primeiro argumento).
  --name <nome>     Nome mostrado no registro local.
                    Padrão: o nome do livro no servidor.
  --force           Sobrescreve arquivos que já existem em <pasta>.
`, `lumi vault clone — pull a server-hosted vault to a local directory

Usage:
  lumi vault clone <server-url>/<slug> [<path>] [--name <name>] [--force]
  lumi vault clone --server <url> --slug <slug> [<path>] [--name <name>] [--force]

Behaviour:
  * Reads ~/.config/lumi/accounts.yaml to find a signed-in account for
    the target server. Run 'lumi login <server-url>' first.
  * Lists every note in the vault (paginated) and downloads each via
    GET /api/vaults/:vault/notes/:id/content. Files land at <path>/<note.path>.
  * Downloads the book's attachments too (images, media, PDF: GET
    /api/vaults/:vault/files), skipping files whose sha256 already
    matches.
  * Skips existing on-disk files unless --force is passed (so re-running
    a partial clone is safe).
  * Registers the resulting directory in ~/.config/lumi/vaults.yaml so
    it shows up in the picker and 'lumi vaults'.

Flags:
  --server <url>    Server URL (when not embedded in the first arg).
  --slug <slug>     Vault slug (when not embedded in the first arg).
  --name <name>     Display name for the local registry row.
                    Defaults to the server's vault name.
  --force           Overwrite existing files in <path>.
`},
		CliUsageCopy: {`lumi vault copy — compartilha uma cópia independente de um livro com outra pessoa

Uso:
  lumi vault copy <url-do-servidor>/<slug> <usuário-destinatário>

Comportamento:
  * O servidor copia o estado atual do livro para um livro novo
    de <usuário-destinatário>. Novo id, novo slug, histórico novo.
  * A cópia não compartilha NADA depois de criada: sem membros, sem
    ligação ao vivo — as edições divergem para sempre. A origem fica
    registrada na cópia (copied_from) e no log de auditoria.
  * Exige a capacidade 'vault.export' no livro de origem.
  * O destinatário precisa já ter conta no servidor.
`, `lumi vault copy — share an independent copy of a vault with another user

Usage:
  lumi vault copy <server-url>/<slug> <recipient-username>

Behaviour:
  * The server forks the vault's current state into a brand-new vault
    owned by <recipient-username>. New id, new slug, fresh history.
  * The copy shares NOTHING after creation: no membership, no live
    link — edits diverge permanently. Provenance is recorded on the
    fork (copied_from) and in the audit log.
  * Requires the 'vault.export' capability on the source vault.
  * The recipient must already have an account on the server.
`},
		CliUsageDates: {`Datas, agenda e lembretes:
  lumi agenda [--days N] [--from D] [--book B] [--done] [--undated] [--json] [--watch]
  lumi remind list [--days N] [--book B] [--json]
  lumi daily [data] [--book B] [--template T] [--json]
  lumi date set <livro>/<nota> <campo> <valor|nenhum> [--line N | --match TEXTO | --node ID | --note] [--json]
      campos: due, scheduled, start, end, date, time, remind, recurrence
      datas: hoje, amanhã, ontem, +3d, 25/12, 2026-12-25
  lumi calendar token create --book B [--book B2] [--name N] [--json]
  lumi calendar token list [--server URL] [--json]
  lumi calendar token revoke <id> [--server URL]
`, `Dates, agenda and reminders:
  lumi agenda [--days N] [--from D] [--book B] [--done] [--undated] [--json] [--watch]
  lumi remind list [--days N] [--book B] [--json]
  lumi daily [date] [--book B] [--template T] [--json]
  lumi date set <book>/<note> <field> <value|nenhum> [--line N | --match TEXT | --node ID | --note] [--json]
      fields: due, scheduled, start, end, date, time, remind, recurrence
      dates: today, tomorrow, yesterday, +3d, 25/12 (day/month), 2026-12-25
  lumi calendar token create --book B [--book B2] [--name N] [--json]
  lumi calendar token list [--server URL] [--json]
  lumi calendar token revoke <id> [--server URL]
`},
		CliUsageLogin: {`lumi login — entra num lumi-server v2

Uso:
  lumi login <url-do-servidor>
  lumi login --sso <url-do-servidor>

  Com --sso, entra pelo navegador (login único da empresa, qualquer fator
  de MFA): mostra um código e um endereço; abra o endereço em qualquer
  navegador, confira o código e aprove. O TUI nunca abre o navegador
  sozinho.

  Sem --sso, pede usuário e senha, chama POST /api/auth/login no servidor,
  adiciona a conta a ~/.config/lumi/accounts.yaml (compartilhado com o
  Lumi.app neste Mac, sem segredos) e guarda a sessão do TUI em
  ~/.config/lumi/tokens.yaml (0600).

  Se o Lumi.app estiver aberto e ainda não tiver sessão para esta conta,
  ele ganha uma própria por um link de aparelho (SPEC-LIVROS §8) — a senha
  é digitada uma vez só.

  Rodar 'lumi login' de novo com o mesmo usuário no mesmo servidor troca
  o token dessa conta. Entrar com outro usuário no mesmo servidor
  adiciona uma segunda conta (accounts.yaml v2, por servidor + usuário);
  passe --account <usuário> aos comandos de servidor para escolher uma.
`, `lumi login — sign in to a lumi-server v2 instance

Usage:
  lumi login <server-url>
  lumi login --sso <server-url>

  With --sso, signs in through the browser (your company's single
  sign-on, any MFA factor): it shows a code and an address; open the
  address in any browser, check the code and approve. The TUI never
  opens the browser by itself.

  Without --sso, prompts for username and password, calls POST /api/auth/login on the
  given server, adds the account to ~/.config/lumi/accounts.yaml (shared
  with Lumi.app on this Mac, no secrets) and stores the TUI's session
  token in ~/.config/lumi/tokens.yaml (0600).

  If Lumi.app is running and has no session for this account yet, it gets
  one of its own through a device link (SPEC-LIVROS §8) — the password is
  typed once.

  Re-running 'lumi login' as the same user on the same server replaces
  that entry's token. Signing in as a different user on the same server
  adds a second account (accounts.yaml v2, keyed by server + username);
  pass --account <username> to server commands to pick one.
`},
		CliUsageManage: {`lumi vault manage — gerenciador interativo de livros

Uso:
  lumi vault manage

Abre um TUI Bubbletea com todos os livros de ~/.config/lumi/vaults.yaml.
Deixa você abrir um livro (exec no lugar), desligar (com confirmação) ou
sincronizar um livro ligado a servidor — sem sair do terminal.

Teclas:
  j/k / ↑↓       Move o cursor
  g / G          Vai ao topo / fim
  Enter / o      Abre o livro marcado (roda de novo 'lumi <pasta>')
  d              Desliga o livro marcado (só o registro; arquivos intactos)
  s              Sincroniza (só ligados a servidor — roda 'lumi vault sync' aqui)
  r              Recarrega do disco
  q / Esc        Sai

Para adicionar livros, continue usando 'lumi vault link' ou 'lumi vault clone'.
`, `lumi vault manage — interactive vault manager

Usage:
  lumi vault manage

Opens a Bubbletea TUI listing every vault from ~/.config/lumi/vaults.yaml.
Lets you open a vault (in-place exec), unlink (with confirmation), or
sync a server-bound vault — all without leaving the terminal.

Keys:
  j/k / ↑↓       Move cursor
  g / G          Jump to top / bottom
  Enter / o      Open the selected vault (re-execs 'lumi <path>')
  d              Unlink the selected vault (registry only; files untouched)
  s              Sync (server-bound only — runs 'lumi vault sync' inline)
  r              Refresh from disk
  q / Esc        Quit

Adding new vaults still goes through 'lumi vault link' or 'lumi vault clone'.
`},
		CliUsageOp: {`lumi op — roda qualquer operação lumi-ops/1 (SPEC-OPS §13)

Uso:
  lumi op <nome> [<livro>/<nota>] [--book B] [--note N] --args '<json>' [opções]
  lumi op --list [--json]          todas as ops com os argumentos (do registro)
  lumi help op <nome>              uma op: argumentos, formatos, exemplos
  lumi <verbo> …                   verbos do registro, por exemplo
                                   lumi read B/nota · lumi board B/quadro
                                   lumi card move B/quadro --card '{…}' --to-lane Feito
                                   lumi append B/inbox "texto" · lumi search "x" --book B
                                   lumi links convert B[/nota] [--to wiki] · lumi note move B/nota destino/
  lumi changes <livro> [--after N] o feed de mudanças do livro (livros locais: changesets locais)
  lumi undo <changeset_id>         desfaz um changeset (cs_… no servidor, lcs_… local)

Opções:
  --book B        nome, id, número do seletor ou pasta do livro (padrão: o livro
                  da pasta atual, senão o livro ativo)
  --note N        caminho da nota no livro (".md" opcional), ou <livro>/<nota>
  --args JSON     os argumentos da op; cada um também funciona como opção
                  (--to-lane Feito, --card '{"lane":"A","h":"…","i":0}');
                  "-" lê o JSON do stdin, e o valor "-" numa opção lê o stdin
  --dry-run       planeja e valida; devolve as edições, não aplica nada
  --edits         inclui as edições e o inverso no resultado
  --link-format F markdown | wiki: como ficam os links que a op escreve (padrão:
                  link_format do config.yaml, senão markdown)
  --confirm T     token de confirmação para uma escrita destrutiva de agente (saída 9)
  --account U     a conta quando o servidor tem várias
  --json          um documento JSON no stdout: {ok, data | error}

Códigos de saída: 0 ok · 1 interno · 2 uso/argumentos inválidos · 3 auth · 4 não encontrado
  5 conflito/endereço velho · 6 linhagem mudou · 7 offline · 8 proibido
  9 precisa de confirmação · 10 limite de taxa. Um sucesso parcial (207) sai com
  o código da primeira op que falhou.

Livros ligados vão ao servidor (POST /api/vaults/:vault/ops, uma chave de
idempotência por chamada, seguro repetir); livros locais são planejados aqui com
os mesmos planejadores e gravados de forma atômica. Os tokens vêm do tokens.yaml, nunca do argv.
`, `lumi op — run any lumi-ops/1 operation (SPEC-OPS §13)

Usage:
  lumi op <name> [<book>/<note>] [--book B] [--note N] --args '<json>' [flags]
  lumi op --list [--json]          every op with its arguments (from the registry)
  lumi help op <name>              one op: arguments, shapes, examples
  lumi <verb> …                    sugar verbs from the registry, e.g.
                                   lumi read B/nota · lumi board B/quadro
                                   lumi card move B/quadro --card '{…}' --to-lane Feito
                                   lumi append B/inbox "texto" · lumi search "x" --book B
                                   lumi links convert B[/nota] [--to wiki] · lumi note move B/nota destino/
  lumi changes <book> [--after N]  the book's change feed (local books: local changesets)
  lumi undo <changeset_id>         revert a changeset (cs_… on the server, lcs_… local)

Flags:
  --book B        book name, id, picker number or folder (default: the book
                  of the current folder, else the active book)
  --note N        note path inside the book (".md" optional), or <book>/<note>
  --args JSON     the op's arguments; each one also works as a flag
                  (--to-lane Feito, --card '{"lane":"A","h":"…","i":0}');
                  "-" reads JSON from stdin, and a flag value "-" reads stdin
  --dry-run       plan and validate; return the edits, apply nothing
  --edits         include edits and inverse in the result
  --link-format F markdown | wiki: how links the op writes look (default:
                  config.yaml link_format, else markdown)
  --confirm T     confirm token for a destructive agent write (exit 9)
  --account U     account when a server has several
  --json          one JSON document on stdout: {ok, data | error}

Exit codes: 0 ok · 1 internal · 2 usage/invalid args · 3 auth · 4 not found
  5 conflict/stale address · 6 lineage changed · 7 offline · 8 forbidden
  9 needs confirmation · 10 rate limited. A partial success (207) exits with
  the first failed op's code.

Bound books go to the server (POST /api/vaults/:vault/ops, one idempotency
key per call, safe to retry); local books are planned here with the same
planners and written atomically. Tokens come from tokens.yaml, never argv.
`},
		CliUsageOpen: {`lumi open — abre um livro ou nota no app Lumi ou no cliente web

Uso:
  lumi open [<livro>[/<caminho-da-nota>]] [--web] [--print]
  lumi open <caminho> | --path <caminho> [--print]

  <livro> é o nome, id, número do seletor (1-9) ou pasta do livro; sem ele,
  abre o livro da pasta atual (ou o livro ativo). <caminho-da-nota> é
  relativo à pasta do livro (".md" opcional).

  No macOS abre o app Lumi por lumi://open?… e cai no cliente web quando
  nenhum app atende lumi://. Linux e Windows abrem o cliente web no
  navegador padrão.

  Um argumento que começa com /, ./, ../ ou ~/ (ou um arquivo .md/.markdown/.txt
  que existe) é um caminho, não um livro: no macOS abre o arquivo ou a pasta
  no app Lumi (open -a Lumi <caminho>, arquivo solto, sem registrar livro);
  nos outros sistemas abre o arquivo ou a pasta aqui no terminal. Caminho
  que não existe: erro, código 2. --book força o sentido de livro/nota.

  --web     sempre abre o cliente web
  --print   mostra a URL (ou o comando) em vez de abrir

  O endereço web vem dos Ajustes (web_origins no config.yaml) ou é
  derivado do servidor: https://lumi-api.<host> → https://lumi.<host>.
`, `lumi open — open a book or note in the Lumi app or the web client

Usage:
  lumi open [<book>[/<note-path>]] [--web] [--print]
  lumi open <path> | --path <path> [--print]

  <book> is a book name, id, picker number (1-9) or folder; without it,
  the book of the current folder (or the active book) opens. <note-path>
  is relative to the book folder (".md" optional).

  macOS opens the Lumi app through lumi://open?… and falls back to the
  web client when no app handles lumi://. Linux and Windows open the web
  client in the default browser.

  An argument starting with /, ./, ../ or ~/ (or an existing .md / .markdown
  / .txt file) is a path, not a book: on macOS it opens the file or folder
  in the Lumi app (open -a Lumi <path>, a loose file, no book registered);
  elsewhere it opens the file or folder here in the terminal. A missing
  path is an error, exit 2. --book forces the book/note meaning.

  --web     always open the web client
  --print   print the URL (or the command) instead of opening it

  The web address comes from Settings (web_origins in config.yaml) or is
  derived from the server: https://lumi-api.<host> → https://lumi.<host>.
`},
		CliUsageProjects: {`Projetos (docs/SPEC-PROJECTS.md):
  lumi project list [--book B] [--json]
  lumi project status <livro>/<projeto> [--velocity N] [--json]
  lumi project create --path P --key KEY [--name N] [--cadence 2w]
  lumi milestone create <livro>/<projeto> <nome> [--due D] [--goal G] [--description T]
  lumi epic create <livro>/<projeto> <nome> [--milestone M] [--owner O] [--color C] [--start D] [--target D]
  lumi issue create <livro>/<projeto> <título> [--est N] [--assignee A] [--due D] [--priority p1|p2|p3]
          [--label L …] [--epic E] [--milestone M] [--sprint S | --board B] [--lane L] [--index N]
          [--status S] [--no-card] [--template T] [--body T]
  lumi issue set <livro>/<issue> <campo> <valor|nenhum>
          campos: título, status, responsável, estimativa, prazo, início, alvo, prioridade,
                  rótulos, tags, épico, marco, sprint
  lumi issue move <livro>/<issue> [<coluna>] [--board backlog|<sprint>] [--index N]
  lumi issue move <livro>/<quadro> --card ID|JSON [<coluna>] [--board B] [--index N]
          move o cartão e põe o status da issue no nome da coluna (um desfazer)
  lumi card promote --all <livro>/<quadro> [--dry-run]
          converte os cartões sem nota em issues (um desfazer)
  lumi issue list <livro>/<projeto> [--open | --closed] [--sprint S] [--assignee A] [--epic E] [--milestone M] [--label L]
  lumi roadmap <livro>/<projeto> [--json]
  lumi task status <livro>/<nota> <status|próximo> [--match T | --line N] [--modifier !|?|*|nenhum]
  lumi task statuses [--book B] [--json]
  lumi task toggle <livro>/<nota> (--match T | --line N) [--checked true|false]
Livros no modelo de projetos 2 (docs/SPEC-PROJECTS-V2.md; projects.model: 2):
  lumi issue create <livro>[/<projeto>] <linha de captura> [--project P …] [--type T] [--parent K] [--status S]
          [--before K | --after K]   captura: !tipo @pessoa p1 #rótulo +Projeto >CHAVE ~5 título…
  lumi issue set <livro>/<chave> <campo> <valor|+v|-v|nenhum>   (tipo, projetos, pai, ciclo, release…)
  lumi issue move <livro>/<chave> [<status>] [--before K | --after K]
  lumi issue link add|remove <livro>/<chave> <url> [--title T]   (só https; nunca abre o link)
  lumi issue list|tree <livro>[/<projeto>] [<filtro>] [--tree] [--limit N] [--json]
  lumi issue rerank|relink <livro>   ·   lumi issue remap <livro> status|type <de> <para>
  lumi project list|status|create <livro>[/<projeto>] [--all]   (--all: visão geral)
  lumi roadmap <livro>[/<projeto>] [--json]
  lumi cycle create|plan|close|set · lumi release create|set   (lumi cycle --help)
  lumi project migrate <livro> [--project P] [--map "Bloqueado=doing" …] [--prefix KEY] [--no-promote-cards]
          [--finish] [--dry-run]   ·   lumi project migrate <livro> --revert
Datas aceitam hoje, amanhã, +3d, 25/12, 2026-12-25.
`, `Projects (docs/SPEC-PROJECTS.md):
  lumi project list [--book B] [--json]
  lumi project status <book>/<project> [--velocity N] [--json]
  lumi project create --path P --key KEY [--name N] [--cadence 2w]
  lumi milestone create <book>/<project> <name> [--due D] [--goal G] [--description T]
  lumi epic create <book>/<project> <name> [--milestone M] [--owner O] [--color C] [--start D] [--target D]
  lumi issue create <book>/<project> <title> [--est N] [--assignee A] [--due D] [--priority p1|p2|p3]
          [--label L …] [--epic E] [--milestone M] [--sprint S | --board B] [--lane L] [--index N]
          [--status S] [--no-card] [--template T] [--body T]
  lumi issue set <book>/<issue> <field> <value|nenhum>
          fields: título, status, responsável, estimativa, prazo, início, alvo, prioridade,
                  rótulos, tags, épico, marco, sprint
  lumi issue move <book>/<issue> [<lane>] [--board backlog|<sprint>] [--index N]
  lumi issue move <book>/<board> --card ID|JSON [<lane>] [--board B] [--index N]
          moves the card and sets the issue status to the lane's name (one undo)
  lumi card promote --all <book>/<board> [--dry-run]
          turns the cards without a note into issues (one undo)
  lumi issue list <book>/<project> [--open | --closed] [--sprint S] [--assignee A] [--epic E] [--milestone M] [--label L]
  lumi roadmap <book>/<project> [--json]
  lumi task status <book>/<note> <status|próximo> [--match T | --line N] [--modifier !|?|*|nenhum]
  lumi task statuses [--book B] [--json]
  lumi task toggle <book>/<note> (--match T | --line N) [--checked true|false]
Books on projects model 2 (docs/SPEC-PROJECTS-V2.md; projects.model: 2):
  lumi issue create <book>[/<project>] <capture line> [--project P …] [--type T] [--parent K] [--status S]
          [--before K | --after K]   capture: !type @person p1 #label +Project >KEY ~5 title…
  lumi issue set <book>/<key> <campo> <value|+v|-v|none>   (type, projects, parent, cycle, release…)
  lumi issue move <book>/<key> [<status>] [--before K | --after K]
  lumi issue link add|remove <book>/<key> <url> [--title T]   (https only; the link is never fetched)
  lumi issue list|tree <book>[/<project>] [<filter>] [--tree] [--limit N] [--json]
  lumi issue rerank|relink <book>   ·   lumi issue remap <book> status|type <from> <to>
  lumi project list|status|create <book>[/<project>] [--all]   (--all: the overview)
  lumi roadmap <book>[/<project>] [--json]
  lumi cycle create|plan|close|set · lumi release create|set   (lumi cycle --help)
  lumi project migrate <book> [--project P] [--map "Blocked=doing" …] [--prefix KEY] [--no-promote-cards]
          [--finish] [--dry-run]   ·   lumi project migrate <book> --revert
Dates take hoje, amanhã, +3d, 25/12, 2026-12-25 (and today, tomorrow).
`},
		CliUsageSync: {`lumi vault sync — envia as edições locais e traz as mudanças remotas de um livro do servidor

Uso:
  lumi vault sync <url-do-servidor>/<slug> [<pasta>] [--dry-run] [--new-notes]
  lumi vault sync --server <url> --slug <slug> [<pasta>] [--dry-run] [--new-notes]

Comportamento:
  * Envio: cada *.md local (com 'id:') mudado desde a sua base —
    a versão do servidor da última sincronização, guardada no cache
    do usuário — vai com essa base para POST /api/vaults/:vault/notes/:id/diff.
    O servidor mescla base -> edição local no texto atual (3 vias),
    então as edições remotas feitas enquanto isso sobrevivem; o texto mesclado
    é gravado de volta (frontmatter preservado) e vira a nova base.
  * Conflito: sem uma base usável e com os dois lados mudados, a versão
    do servidor vai para a nota e a sua fica salva ao lado como
    <nota>.conflict-<timestamp>.md. Nada é sobrescrito.
  * Recebimento: notas locais sem mudança recebem o texto mais novo do servidor;
    notas remotas que faltam no disco vêm por GET .../snapshot e são gravadas com
    frontmatter gerado.
  * Anexos (png, jpg, gif, webp, avif, mp4, webm, mov, mp3, m4a,
    ogg, wav, pdf): arquivos do servidor que faltam ou não mudaram aqui são
    baixados; arquivos locais novos são enviados (só criação); uma edição
    local de um arquivo que o servidor não mudou é enviada. Quando os dois
    lados mudaram, a versão do servidor fica com o nome e a sua é guardada
    como <nome>.conflict-<timestamp>.<ext> (nunca enviada). sha256
    igual = nada a fazer.
  * Arquivos sem 'id:' no frontmatter são pulados — a sincronização identifica
    por id, não por caminho. Use 'lumi vault clone' para semear um livro
    pela primeira vez.
  * Sem pasta: usa a pasta registrada do livro no vaults.yaml.
    Senão, ./<slug>.

Opções:
  --server <url>    URL do servidor (quando não vem no primeiro argumento).
  --slug <slug>     Slug do livro (quando não vem no primeiro argumento).
  --dry-run         Mostra o plano de envio/recebimento/pulos sem gravar
                    nada (local OU remoto).
  --new-canvas <arquivo>
                    Envia como novo um canvas que espera (pode repetir): todas as
                    pessoas com acesso à pasta dele vão ver. Se não é novo,
                    apague o arquivo ou tire-o do livro.
  --new-notes       Você confirma: os arquivos que a última sincronização
                    listou e não enviou são notas novas. Envia cada um.

Notas:
  * A sincronização NÃO apaga arquivos aqui nem no servidor (um anexo
    apagado no servidor fica aqui e não é reenviado). Use 'rm' + um futuro
    'lumi note delete' para isso.
  * A sincronização NÃO cria notas novas no servidor. Arquivos sem 'id:' são
    pulados (escreva o id no seu editor ou use 'lumi note create').
`, `lumi vault sync — push local edits and pull remote changes for a server vault

Usage:
  lumi vault sync <server-url>/<slug> [<path>] [--dry-run] [--new-notes]
  lumi vault sync --server <url> --slug <slug> [<path>] [--dry-run] [--new-notes]

Behaviour:
  * Push: every local *.md file (with an 'id:') modified since its base —
    the server version it was last synced with, kept in the user cache
    dir — is sent with that base to POST /api/vaults/:vault/notes/:id/diff.
    The server merges base -> local edit into its current text (3-way),
    so remote edits made meanwhile survive; the merged body is written
    back (frontmatter preserved) and becomes the new base.
  * Conflict: when there is no usable base and both sides changed, the
    server version goes into the note and yours is saved next to it as
    <note>.conflict-<timestamp>.md. Nothing is overwritten.
  * Pull: unmodified local notes get the server's newer text; remote
    notes not on disk are fetched via GET .../snapshot and written with
    synthesized frontmatter.
  * Attachments (png, jpg, gif, webp, avif, mp4, webm, mov, mp3, m4a,
    ogg, wav, pdf): server files missing or unchanged here are
    downloaded; new local files are uploaded (create-only); a local
    edit of a file the server did not change is uploaded. When both
    sides changed, the server version takes the name and yours is kept
    as <name>.conflict-<timestamp>.<ext> (never uploaded). Matching
    sha256 = nothing to do.
  * Files without an 'id:' frontmatter are skipped — sync identifies
    by id, not path. Use 'lumi vault clone' to seed a vault for the
    first time.
  * No path is provided: the vault's registered path in vaults.yaml is
    used. Falls back to ./<slug>.

Flags:
  --server <url>    Server URL (when not embedded in the first arg).
  --slug <slug>     Vault slug (when not embedded in the first arg).
  --dry-run         Print the planned push/pull/skip set without writing
                    anything (local OR remote).
  --new-canvas <file>
                    Send a waiting canvas as a new one (may be repeated):
                    everybody with access to its folder will see it. If it is
                    not new, delete the file or move it out of the book.
  --new-notes       You confirm that the files the last sync listed and did
                    not send are new notes. Sends each one.

Notes:
  * Sync does NOT delete files locally or remotely (an attachment
    deleted on the server is left here and not re-uploaded). Use 'rm' + a future
    'lumi note delete' for that.
  * Sync does NOT create new notes server-side. Files without 'id:' are
    skipped (write the id via your editor or 'lumi note create').
`},
		CliUsageTransfer: {`lumi vault transfer — passa a posse do livro a outro membro

Uso:
  lumi vault transfer <url-do-servidor>/<slug> <usuário> [--yes]

Comportamento:
  * Procura <usuário> entre os membros do livro — a posse só pode
    ir para quem já é membro (convide antes).
  * Só o dono: o servidor recusa a chamada se a sua conta não for dona
    do livro.
  * A transferência NÃO se desfaz à toa: depois dela, só o NOVO
    dono pode devolvê-la. Você confirma de forma interativa
    a menos que passe --yes. Uso não interativo (scripts, pipes)
    exige --yes.

Opções:
  --yes             Pula a confirmação interativa y/N.
`, `lumi vault transfer — hand vault ownership to another member

Usage:
  lumi vault transfer <server-url>/<slug> <username> [--yes]

Behaviour:
  * Resolves <username> against the vault's member list — ownership can
    only move to someone who is already a member (invite them first).
  * Owner-only: the server rejects the call unless your account owns
    the vault.
  * Transfer is NOT casually reversible: once it lands, only the NEW
    owner can transfer it back. You are asked to confirm interactively
    unless --yes is passed. Non-interactive use (scripts, pipes)
    requires --yes.

Flags:
  --yes             Skip the interactive y/N confirmation.
`},
		CliUsageUndo: {`lumi undo — desfaz um changeset (SPEC-OPS §12)

Uso:
  lumi undo <changeset_id> [--book B] [--account U] [--json]

  cs_…   um changeset do servidor: POST /api/changesets/:id/revert. O servidor
         confere se os bytes que cada inverso remove ainda são os que a
         op inseriu; qualquer diferença sai com código 5 e nada muda naquela nota.
  lcs_…  um changeset de livro local feito por este CLI, desfeito com a mesma
         conferência. Changesets locais ficam guardados por 30 dias.
`, `lumi undo — revert a changeset (SPEC-OPS §12)

Usage:
  lumi undo <changeset_id> [--book B] [--account U] [--json]

  cs_…   a server changeset: POST /api/changesets/:id/revert. The server
         checks that the bytes each inverse removes are still the bytes the
         op inserted; any drift is exit 5 and nothing changes in that note.
  lcs_…  a local-book changeset made by this CLI, reverted with the same
         check. Local changesets are kept 30 days.
`},
		CliUsageMain: {`lumi — notas em markdown no terminal

Uso:
  lumi                       Início: livros, notas recentes, hoje (config on_launch: home|last)
  lumi <pasta>               abre uma pasta de arquivos .md (do lumi ou simples)
  lumi <arquivo.md>          abre um único .md (a pasta dele vira o espaço de trabalho)
  lumi login <url-do-servidor>   entra num lumi-server v2
  lumi accounts [--verify]   lista as contas conectadas (várias por servidor)
  lumi accounts link|signout|remove   compartilha a entrada com o Lumi.app; sai aqui ou no Mac inteiro
  lumi mfa status|enable|disable|recovery-codes   segundo fator da conta
  lumi books [list|refresh|link|unlink|rename|use]   gerencia os livros
  lumi vaults                atalho de 'lumi books list'
  lumi vault link <pasta>    registra uma pasta como livro
  lumi vault clone <url>/<slug> [<pasta>]   traz um livro do servidor para este aparelho
  lumi vault transfer <url>/<slug> <usuário>   passa a posse do livro a um membro
  lumi vault copy <url>/<slug> <destinatário>  compartilha uma cópia independente
  lumi open [<livro>[/<nota>]] [--web]   abre no app Lumi (macOS) ou no cliente web
  lumi read|outline|board|search|append|card …|task …   lê e edita notas (lumi-cli/1)
  lumi op <nome> --args '{…}' [--json]   roda qualquer operação lumi-ops/1 (lumi op --list)
  lumi changes <livro> [--after N]       o feed de mudanças do livro
  lumi undo <changeset_id>               desfaz uma mudança feita com lumi op
  lumi agenda [--days N] [--book B] [--json] [--watch]   tarefas, cartões e notas com data; --watch avisa os lembretes
  lumi remind list [--days N] [--book B]  próximos lembretes
  lumi daily [data] [--book B]           abre (cria) a nota do dia
  lumi date set <livro>/<nota> <campo> <valor> [--match T | --line N | --node ID | --note]
  lumi calendar token create|list|revoke  feeds de calendário ICS (tokens lpc_) dos livros ligados
  lumi note create <caminho> [--template M] [--kind note|board|canvas] [--rules=false]   nova nota (as regras da pasta valem)
  lumi template list [--book B] | template insert <livro>/<nota> <modelo> [--at '{"line":N}']
  lumi task promote <livro>/<nota> (--line N | --match T) [--title T] [--folder F] [--template M]   tarefa → nota
  lumi project list|status|create …      projetos: status, velocidade, marcos, épicos
  lumi milestone|epic create <livro>/<projeto> <nome> …   marcos e épicos
  lumi issue create|set|list …           issues (notas KEY-n com um cartão no quadro)
  lumi issue flow <livro>                o fluxo do Quadro: passos, etapas empilhadas, voltas, política
  lumi comment list|add|reply|resolve|reopen <livro>/<nota> …   comentários na nota ([!comment])
  lumi links convert <livro> --frontmatter [--dry-run]   referências do frontmatter viram caminhos
  lumi roadmap <livro>/<projeto>         linha do tempo em texto: sprints, marcos, épicos
  lumi book folder-style <livro>/<pasta> [--tone t] [--icon i] [--inherit=false] | --clear   cor e ícone da pasta (alias: lumi folder style)
  lumi theme [list|check|export|credits]   temas do catálogo e temas em arquivo (~/.config/lumi/themes)
  lumi task status <livro>/<nota> <status> [--match T]    marcadores de tarefa [/] [-] [x!] … (lumi task statuses)
  lumi help op [<nome>]                  operações, argumentos e códigos de saída
  lumi mcp [--read-only] [--book B]      servidor MCP no stdio (claude mcp add lumi -- lumi mcp)
  lumi ai token|pending|approve|deny|policy|consent …   tokens de IA, aprovações, política do livro, consentimento
  lumi --reduce-motion ...   sem destaques nem animação do spinner (também REDUCE_MOTION=1 ou o ajuste)
  lumi [pasta|nota] | cmd    em pipe: texto simples (uma linha "caminho<TAB>título" por nota, ou a própria nota)
  lumi --lang pt-BR|en|auto ...   idioma da interface (também config language:, LUMI_LANG, LANG)
  lumi --help, -h            mostra esta ajuda
  lumi --version, -v         mostra a versão

Notas em markdown simples (sem frontmatter YAML) funcionam. O lumi as lê
sem mudar nada e preserva o formato do disco ao salvar, a menos que a
nota já tivesse frontmatter ou você adicione metadados pela interface.
`, `lumi — terminal markdown notes

Usage:
  lumi                       Home: books, recent notes, today (config on_launch: home|last)
  lumi <directory>           open a directory of .md files (lumi-managed or plain)
  lumi <file.md>             open a single .md file (parent dir becomes the workspace)
  lumi login <server-url>    sign in to a lumi-server v2 instance (Phase 5)
  lumi accounts [--verify]   list signed-in accounts (several per server)
  lumi accounts link|signout|remove   share sign-in with Lumi.app; sign out here or on the whole Mac
  lumi mfa status|enable|disable|recovery-codes   your account's second factor
  lumi books [list|refresh|link|unlink|rename|use]   manage books (livros)
  lumi vaults                alias of 'lumi books list'
  lumi vault link <path>     register a directory as a vault (Phase 5)
  lumi vault clone <url>/<slug> [<path>]   pull a server vault locally (Phase 5)
  lumi vault transfer <url>/<slug> <username>   hand vault ownership to a member (v3)
  lumi vault copy <url>/<slug> <recipient>      share an independent copy (v3)
  lumi open [<book>[/<note>]] [--web]   open in the Lumi app (macOS) or the web client
  lumi read|outline|board|search|append|card …|task …   read and edit notes (lumi-cli/1)
  lumi op <name> --args '{…}' [--json]   run any lumi-ops/1 operation (lumi op --list)
  lumi changes <book> [--after N]        the book's change feed
  lumi undo <changeset_id>               revert a change made with lumi op
  lumi agenda [--days N] [--book B] [--json] [--watch]   dated tasks, cards, notes; --watch prints due reminders
  lumi remind list [--days N] [--book B]  upcoming reminders
  lumi daily [date] [--book B]           open (create) the daily note
  lumi date set <book>/<note> <field> <value> [--match T | --line N | --node ID | --note]
  lumi calendar token create|list|revoke  ICS calendar feeds (lpc_ tokens) for bound books
  lumi note create <path> [--template M] [--kind note|board|canvas] [--rules=false]   new note (folder rules apply)
  lumi template list [--book B] | template insert <book>/<note> <template> [--at '{"line":N}']
  lumi task promote <book>/<note> (--line N | --match T) [--title T] [--folder F] [--template M]   task → note
  lumi project list|status|create …      projects: status, velocity, milestones, epics
  lumi milestone|epic create <book>/<project> <name> …   milestones and epics
  lumi issue create|set|list …           issues (KEY-n notes with a card on the board)
  lumi issue flow <book>                 the Quadro's flow: steps, stacked stages, returns, policy
  lumi comment list|add|reply|resolve|reopen <book>/<note> …   comments in the note ([!comment])
  lumi links convert <book> --frontmatter [--dry-run]   frontmatter references become paths
  lumi roadmap <book>/<project>          text timeline: sprints, milestones, epics
  lumi book folder-style <book>/<folder> [--tone t] [--icon i] [--inherit=false] | --clear   folder colour and icon (alias: lumi folder style)
  lumi theme [list|check|export|credits]   catalogue themes and themes by file (~/.config/lumi/themes)
  lumi task status <book>/<note> <status> [--match T]    task markers [/] [-] [x!] … (lumi task statuses)
  lumi help op [<name>]                  operations, arguments and exit codes
  lumi mcp [--read-only] [--book B]      MCP server on stdio (claude mcp add lumi -- lumi mcp)
  lumi ai token|pending|approve|deny|policy|consent …   AI tokens, approvals, book policy, consent
  lumi --reduce-motion ...   no highlight beats or spinner frames (also REDUCE_MOTION=1 or the setting)
  lumi [dir|note] | cmd      piped: plain text (one "path<TAB>title" line per note, or the note itself)
  lumi --lang pt-BR|en|auto ...   interface language (also config language:, LUMI_LANG, LANG)
  lumi --help, -h            show this help
  lumi --version, -v         print version

Plain markdown notes (no YAML frontmatter) are supported. Lumi reads them
without modification and preserves the on-disk format on save unless the
note already had frontmatter or you explicitly add metadata from the UI.
`},
		CliUsageVault: {`lumi vault — gerencia as entradas do registro de livros

Uso:
  lumi vault link <pasta> [--name <nome>] [--server <url>] [--account <usuário>]
      Registra a pasta de um livro em ~/.config/lumi/vaults.yaml para ela
      aparecer no seletor inicial e em 'lumi vaults'. NÃO mexe
      no servidor.

  lumi vault unlink <id-ou-pasta>
      Tira uma linha do vaults.yaml. <id-ou-pasta> pode ser um UUID (comparado
      com o id da linha) ou uma pasta (comparada com o Path guardado
      depois de filepath.Clean). Os arquivos do livro no disco NÃO
      mudam — unlink só mexe no registro.

  lumi vault clone <url-do-servidor>/<slug> [<pasta>] [--name <nome>] [--force]
      Baixa todas as notas de um livro do servidor para uma pasta
      local e a registra. Exige 'lumi login <url-do-servidor>'
      antes. Rodar de novo numa pasta existente pula os arquivos que
      já estão lá, a menos que passe --force.

  lumi vault sync <url-do-servidor>/<slug> [<pasta>] [--dry-run]
      Envia cada *.md local com 'id:' pelo endpoint de diff do servidor
      (mesclado por CRDT) e traz cada nota remota que falta
      aqui. Use depois de 'lumi vault clone' para manter o livro em dia.
      Sem <pasta>, usa a pasta registrada do livro.

  lumi vault transfer <url-do-servidor>/<slug> <usuário> [--yes]
      Passa a posse do livro a outro membro. Só o dono; o destino
      precisa já ser membro. Pede confirmação interativa
      a menos que passe --yes (a transferência não se desfaz à toa).

  lumi vault copy <url-do-servidor>/<slug> <usuário-destinatário>
      Compartilha uma cópia independente: o servidor copia o livro para um
      livro novo do destinatário. Sem ligação ao vivo — as edições divergem
      para sempre. Exige a capacidade 'vault.export'.

  lumi vault manage
      TUI interativo para gerenciar os livros registrados — abrir, desligar,
      sincronizar, recarregar. Para adicionar livros, continue usando 'link' ou
      'clone' acima.

Opções (link):
  --name <nome>       Nome mostrado (padrão: o nome da <pasta>).
  --server <url>      Liga a um servidor. Precisa bater com uma linha de
                      ~/.config/lumi/accounts.yaml, a menos que --account seja
                      passado.
  --account <usuário> Usuário da conta em <server>. Implica um livro
                      ligado a servidor.

Notas:
  * link: <pasta> precisa ser uma pasta existente.
  * link: rodar de novo com um id novo não sobrescreve linhas existentes; passe
    o id existente (pelo vaults.yaml ou 'lumi vaults') para atualizar.
  * unlink: nunca apaga os arquivos. Use 'rm -rf' você mesmo se
    quiser tirar o livro do disco.
`, `lumi vault — manage vault registry entries

Usage:
  lumi vault link <path> [--name <name>] [--server <url>] [--account <username>]
      Register a vault directory in ~/.config/lumi/vaults.yaml so it
      shows up in the startup picker and in 'lumi vaults'. Does NOT
      touch the server — server-side create / clone is a later slice.

  lumi vault unlink <id-or-path>
      Drop a row from vaults.yaml. <id-or-path> may be a UUID (matched
      against the row's id) or a directory path (matched against the
      stored Path after filepath.Clean). The vault files on disk are
      NOT touched — unlink is purely a registry operation.

  lumi vault clone <server-url>/<slug> [<path>] [--name <name>] [--force]
      Download every note from a server-hosted vault to a local
      directory and register it. Requires 'lumi login <server-url>'
      first. Re-running on an existing directory skips files that are
      already there unless --force is passed.

  lumi vault sync <server-url>/<slug> [<path>] [--dry-run]
      Push every local *.md with an 'id:' via the server's diff
      endpoint (CRDT-merged) and pull every remote note that's missing
      locally. Use after 'lumi vault clone' to keep a vault in step.
      Without <path>, uses the registered vault's path.

  lumi vault transfer <server-url>/<slug> <username> [--yes]
      Hand vault ownership to another member. Owner-only; the target
      must already be a member. Asks for interactive confirmation
      unless --yes is passed (transfer is not casually reversible).

  lumi vault copy <server-url>/<slug> <recipient-username>
      Share an independent copy: the server forks the vault into a new
      vault owned by the recipient. No live link — edits diverge
      permanently. Requires the 'vault.export' capability.

  lumi vault manage
      Interactive TUI for managing registered vaults — open, unlink,
      sync, refresh. Adding new vaults still goes through 'link' or
      'clone' above.

Flags (link):
  --name <name>       Display name (default: basename of <path>).
  --server <url>      Bind to a server URL. Must match a row in
                      ~/.config/lumi/accounts.yaml unless --account is
                      explicitly passed.
  --account <user>    Account username on <server>. Implies --server-
                      bound vault.

Notes:
  * link: <path> must be an existing directory.
  * link: Re-running with a new id overwrites no existing rows; pass
    the existing id (via vaults.yaml or 'lumi vaults') to upsert.
  * unlink: never deletes the actual files. Use 'rm -rf' yourself if
    you want the vault gone from disk.
`},
	})
}
