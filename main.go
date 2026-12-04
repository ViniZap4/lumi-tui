// tui-client/main.go
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/config"
	"github.com/vinizap/lumi/tui-client/feed"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/image"
	"github.com/vinizap/lumi/tui-client/internal/opsreg"
	"github.com/vinizap/lumi/tui-client/ui"
	"github.com/vinizap/lumi/tui-client/vim"
)

// Version is overridden at link time via -ldflags="-X main.Version=...".
var Version = "dev"

const usage = `lumi — terminal markdown notes

Usage:
  lumi                       Início: books, recent notes, today (config on_launch: home|last)
  lumi <directory>           open a directory of .md files (lumi-managed or plain)
  lumi <file.md>             open a single .md file (parent dir becomes the workspace)
  lumi login <server-url>    sign in to a lumi-server v2 instance (Phase 5)
  lumi accounts [--verify]   list signed-in accounts (several per server)
  lumi accounts link|signout|remove   share sign-in with Lumi.app; sign out here or on the whole Mac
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
  lumi roadmap <book>/<project>          text timeline: sprints, milestones, epics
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
`

func main() {
	// Interface language: --lang (any command) > config `language` >
	// LUMI_LANG / LC_ALL / LC_MESSAGES / LANG.
	os.Args = append(os.Args[:1], takeLang(os.Args[1:])...)
	i18n.Apply(config.Load().Language)

	// Subcommand dispatch happens before parseArgs so `lumi <subcommand>` is
	// not mis-parsed as `lumi <directory>`.
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "login":
			os.Exit(runLoginCmd(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		case "accounts":
			os.Exit(runAccountsCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "books", "livros":
			os.Exit(runBooksCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "vaults":
			// SPEC-LIVROS §6 T2: `lumi vaults` is an alias of `lumi books list`.
			os.Exit(runBooksCmd(append([]string{"list"}, os.Args[2:]...), os.Stdout, os.Stderr))
		case "vault":
			os.Exit(runVaultCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "open":
			os.Exit(runOpenCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "op":
			os.Exit(runOpCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "changes":
			os.Exit(runChangesCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "undo":
			os.Exit(runUndoCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "ai":
			os.Exit(runAICmd(os.Args[2:], os.Stdout, os.Stderr))
		case "mcp":
			os.Exit(runMcpCmd(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		case "agenda":
			os.Exit(runAgendaCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "remind":
			os.Exit(runRemindCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "daily":
			os.Exit(runDailyCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "date":
			os.Exit(runDateCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "calendar":
			os.Exit(runCalendarCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "project", "projeto":
			os.Exit(runProjectCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "milestone", "marco":
			os.Exit(runMilestoneCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "epic", "epico", "épico":
			os.Exit(runEpicCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "issue":
			os.Exit(runIssueCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "roadmap":
			os.Exit(runRoadmapCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "task":
			if len(os.Args) >= 3 && os.Args[2] == "status" {
				os.Exit(runTaskStatusCmd(os.Args[3:], os.Stdout, os.Stderr))
			}
			if len(os.Args) >= 3 && os.Args[2] == "statuses" {
				os.Exit(runTaskStatusesCmd(os.Args[3:], os.Stdout, os.Stderr))
			}
			if isTaskToggle(os.Args[1:]) {
				os.Exit(runTaskToggleCmd(os.Args[3:], os.Stdout, os.Stderr))
			}
		case "help":
			if len(os.Args) >= 3 && os.Args[2] == "op" {
				os.Exit(runHelpOp(os.Args[3:], os.Stdout, os.Stderr))
			}
		}
		if isCardPromoteAll(os.Args[1:]) {
			os.Exit(runCardPromoteAll(os.Args[3:], os.Stdout, os.Stderr))
		}
		if isTaskPromote(os.Args[1:]) {
			os.Exit(runTaskPromoteCmd(os.Args[3:], os.Stdout, os.Stderr))
		}
		if isSugarVerb(os.Args[1:]) {
			os.Exit(runSugarCmd(os.Args[1:], os.Stdout, os.Stderr))
		}
	}

	rootDir, initialNote, splash, exitCode, ok := parseArgs(takeReduceMotion(os.Args[1:]))
	if !ok {
		os.Exit(exitCode)
	}

	// Book registry (books.yaml; imported once from vaults.yaml). A
	// failure here never blocks opening notes.
	store, berr := books.Open()
	if berr != nil {
		fmt.Fprintf(os.Stderr, "Warning: books.yaml: %v\n", berr)
		store = &books.Store{Registry: &books.Registry{}}
	}

	// No hint at all (no CLI arg AND no $LUMI_NOTES_DIR): Início (HOME.md,
	// config on_launch: home, the default), anchored to the book of the
	// current folder, else the active book, else the current folder.
	// on_launch: last keeps the older flow (the book picker first).
	startHome := splash && initialNote == "" && config.Load().OnLaunch != config.OnLaunchLast
	if startHome {
		if abs, err := filepath.Abs(rootDir); err == nil && store.Registry.ByPath(abs) == nil {
			if b := store.Registry.ActiveBook(); b != nil && b.Path != "" {
				rootDir = b.AbsPath()
			}
		}
	}
	// Not a terminal (a pipe, a file): plain text, never the interface.
	if !stdoutIsTerminal() {
		os.Exit(runPiped(rootDir, initialNote, os.Stdout, os.Stderr))
	}

	if splash && initialNote == "" && !startHome {
		var withFolder []books.Book
		for _, b := range store.Registry.Books {
			if b.Path != "" {
				withFolder = append(withFolder, b)
			}
		}
		if shouldRunVaultPicker(splash, initialNote, len(withFolder)) {
			picked, perr := runVaultPicker(withFolder)
			if perr == nil && picked != nil {
				rootDir = picked.AbsPath()
				splash = false
			}
			// Cancellation or loader error → fall through to the current
			// folder so the user is never blocked by a misbehaving registry.
		}
	}

	if abs, err := filepath.Abs(rootDir); err == nil {
		rootDir = abs
	}
	if initialNote != "" {
		if abs, err := filepath.Abs(initialNote); err == nil {
			initialNote = abs
		}
	}

	// Legacy per-folder token (<root>/.lumi/config.yaml) → accounts.yaml,
	// then scrub it from the folder (SPEC-LIVROS §2.5). Best-effort.
	importFolderToken(rootDir, os.Stderr)

	accounts := []account.Account{}
	if f, err := account.Load(); err == nil {
		accounts = f.Accounts
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr := feed.NewManager(store, accounts)
	mgr.Start(ctx)
	// Find the image renderer (a PATH walk; inside tmux, tmux processes)
	// off the event loop, before the first note with an image needs it.
	go image.TextRenderer()
	// Shared sign-in with Lumi.app (SPEC-LIVROS §8).
	acctSync := startAccountSync(ctx, mgr, accounts)
	defer acctSync.stop()
	installHomeServices(mgr)

	for {
		activeID := ""
		if startHome {
			if b, ok := mgr.BookByPath(rootDir); ok {
				activeID = b.ID
			}
		} else if !splash {
			if b, ok := mgr.BookByPath(rootDir); ok {
				activeID = b.ID
				// Opening a book counts as using it (active + last_opened_at).
				if store.Registry.ReadOnly {
					// never rewrite a newer books.yaml
				} else if err := mgr.SetActive(b.ID); err != nil {
					fmt.Fprintf(os.Stderr, "Warning: could not update books.yaml: %v\n", err)
				}
			}
			// Keep vaults.yaml's last_opened_at fresh for older clients.
			_, _ = account.BumpLastOpenedAt(rootDir, time.Now())
		}

		// Opens the note, or the book's last note, or the empty home
		// with the floating explorer open (ui/lastnote.go).
		ui.AppVersion = Version
		var model ui.Model
		if startHome {
			model = ui.NewStartModel(rootDir).WithBooks(mgr, activeID)
			startHome = false
		} else {
			model = ui.NewModelWithInitialNote(rootDir, initialNote).WithBooks(mgr, activeID)
		}

		p := tea.NewProgram(model, ui.ProgramOptions(nil, nil)...)
		acctSync.setSend(p.Send)
		ui.SetProgramSend(p.Send)
		final, err := p.Run()
		ui.SetProgramSend(nil)
		acctSync.setSend(nil)
		// the built-in editor may have changed the cursor shape (DECSCUSR)
		fmt.Fprint(os.Stdout, vim.ResetCursorShape)
		if fm, ok := final.(ui.Model); ok {
			fm.FlushEdits()
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
		// `gb` / `g1`–`g9` picked another book: restart the model on it.
		if fm, ok := final.(ui.Model); ok && fm.SwitchTarget() != "" {
			rootDir, initialNote, splash = fm.SwitchTarget(), fm.SwitchNote(), false
			continue
		}
		return
	}
}

// parseArgs resolves CLI arguments to (rootDir, initialNote, splash)
// and an exit signal. ok=false means the caller should exit
// immediately (help/version printed, or a usage error was emitted).
//
//   - No args, no $LUMI_NOTES_DIR: rootDir = current dir; splash = true
//     ("no hint": the only case that offers the book picker first).
//   - $LUMI_NOTES_DIR set: rootDir = env var; splash = false.
//   - One dir: rootDir = dir; splash = false.
//   - One .md file: rootDir = parent dir; initialNote = file path; splash = false.
//   - Help / version flag: print + exit 0.
//   - Anything else: print error + usage to stderr; exit 64 (EX_USAGE).
func parseArgs(args []string) (rootDir, initialNote string, splash bool, exitCode int, ok bool) {
	if len(args) == 0 {
		envDir := os.Getenv("LUMI_NOTES_DIR")
		if envDir == "" {
			d, n, code, dirOk := validateDir(".")
			return d, n, true, code, dirOk
		}
		d, n, code, dirOk := validateDir(envDir)
		return d, n, false, code, dirOk
	}

	switch args[0] {
	case "--help", "-h", "help":
		fmt.Print(usage)
		return "", "", false, 0, false
	case "--version", "-v", "version":
		fmt.Printf("lumi %s\n", Version)
		return "", "", false, 0, false
	}

	if strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(os.Stderr, "Error: unknown flag %q\n\n", args[0])
		fmt.Fprint(os.Stderr, usage)
		return "", "", false, 64, false
	}

	target := args[0]
	info, err := os.Stat(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot open %q: %v\n", target, err)
		return "", "", false, 1, false
	}
	if info.IsDir() {
		return target, "", false, 0, true
	}
	// Single file: must be markdown for lumi to make sense of it.
	if !strings.HasSuffix(strings.ToLower(target), ".md") {
		fmt.Fprintf(os.Stderr, "Error: %q is not a directory or .md file\n", target)
		return "", "", false, 1, false
	}
	parent := filepath.Dir(target)
	if parent == "" {
		parent = "."
	}
	return parent, target, false, 0, true
}

func validateDir(dir string) (string, string, int, bool) {
	info, err := os.Stat(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot open %q: %v\n", dir, err)
		return "", "", 1, false
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "Error: %q is not a directory\n", dir)
		return "", "", 1, false
	}
	return dir, "", 0, true
}

// takeLang removes `--lang X` / `--lang=X` (before any `--`) from args
// and forces that language (auto | pt-BR | en) for the whole run.
func takeLang(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return append(out, args[i:]...)
		}
		if v, ok := strings.CutPrefix(a, "--lang="); ok {
			i18n.Force(v)
			continue
		}
		if a == "--lang" && i+1 < len(args) {
			i18n.Force(args[i+1])
			i++
			continue
		}
		out = append(out, a)
	}
	return out
}

// takeReduceMotion removes --reduce-motion from args and turns motion
// off for this run (DESIGN-LANGUAGE §8 row 30): the UI reads
// REDUCE_MOTION, which always wins over the setting.
func takeReduceMotion(args []string) []string {
	out := args[:0:0]
	for _, a := range args {
		if a == "--reduce-motion" {
			os.Setenv("REDUCE_MOTION", "1")
			continue
		}
		out = append(out, a)
	}
	return out
}

// isSugarVerb reports whether args start with a registry CLI verb
// (`lumi read`, `lumi card move`, …). A lone word that names an existing
// file or folder keeps opening it (`lumi board` in a folder named board).
func isSugarVerb(args []string) bool {
	if len(args) == 0 || !opsreg.Load().IsCLIWord(args[0]) {
		return false
	}
	if len(args) == 1 {
		if _, err := os.Stat(args[0]); err == nil {
			return false
		}
	}
	return true
}
