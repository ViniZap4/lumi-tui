// tui-client/main.go
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/account"
	"github.com/vinizap/lumi/tui-client/books"
	"github.com/vinizap/lumi/tui-client/bookyaml"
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

// exit is os.Exit after the sessions that an accounts file no longer has were
// ended, or a moment later: nobody would end them after this program.
func exit(code int) {
	account.WaitEnded(2 * time.Second)
	os.Exit(code)
}

func usage() string { return i18n.T(i18n.CliUsageMain) }

func main() {
	// Interface language: --lang (any command) > config `language` >
	// LUMI_LANG > (macOS) AppleLanguages > LC_ALL / LC_MESSAGES / LANG.
	os.Args = append(os.Args[:1], takeLang(os.Args[1:])...)
	i18n.Apply(config.Load().Language)

	// Subcommand dispatch happens before parseArgs so `lumi <subcommand>` is
	// not mis-parsed as `lumi <directory>`.
	if len(os.Args) >= 2 {
		// CLI subcommands confirm a 428 step_up_required on the terminal
		// (SPEC-ENTERPRISE §13.4); the MCP server never prompts (stdin is
		// its protocol) and the full-screen TUI never does either: the
		// prompt is removed again below before the TUI starts.
		enableCLIStepUp(os.Args[1])
		localWarn = func(msg string) { fmt.Fprintln(os.Stderr, msg) }
		switch os.Args[1] {
		case "login":
			exit(runLoginCmd(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		case "mfa":
			exit(runMFACmd(os.Args[2:], os.Stdout, os.Stderr))
		case "accounts":
			exit(runAccountsCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "books", "livros":
			exit(runBooksCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "vaults":
			// SPEC-LIVROS §6 T2: `lumi vaults` is an alias of `lumi books list`.
			exit(runBooksCmd(append([]string{"list"}, os.Args[2:]...), os.Stdout, os.Stderr))
		case "vault":
			exit(runVaultCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "open":
			if code := runOpenCmd(os.Args[2:], os.Stdout, os.Stderr); code != openFallThrough {
				exit(code)
			}
			// `lumi open <path>` off macOS: the TUI opens the file or folder
			os.Args = []string{os.Args[0], openTUIPath}
		case "op":
			exit(runOpCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "changes":
			exit(runChangesCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "undo":
			exit(runUndoCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "ai":
			exit(runAICmd(os.Args[2:], os.Stdout, os.Stderr))
		case "mcp":
			exit(runMcpCmd(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		case "agenda":
			exit(runAgendaCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "remind":
			exit(runRemindCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "daily":
			exit(runDailyCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "date":
			exit(runDateCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "calendar":
			exit(runCalendarCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "project", "projeto":
			exit(runProjectCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "milestone", "marco":
			exit(runMilestoneCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "epic", "epico", "épico":
			exit(runEpicCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "issue":
			exit(runIssueCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "cycle", "ciclo", "release":
			exit(runCycleCmd(os.Args[1], os.Args[2:], os.Stdout, os.Stderr))
		case "roadmap":
			exit(runRoadmapCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "book":
			// SPEC-CORES-TIPOS §7.5: lumi book folder-style (primary form)
			exit(runBookCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "theme", "tema":
			exit(runThemeCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "folder":
			// alias: lumi folder style
			exit(runFolderCmd(os.Args[2:], os.Stdout, os.Stderr))
		case "task":
			if len(os.Args) >= 3 && os.Args[2] == "status" {
				exit(runTaskStatusCmd(os.Args[3:], os.Stdout, os.Stderr))
			}
			if len(os.Args) >= 3 && os.Args[2] == "statuses" {
				exit(runTaskStatusesCmd(os.Args[3:], os.Stdout, os.Stderr))
			}
			if isTaskToggle(os.Args[1:]) {
				exit(runTaskToggleCmd(os.Args[3:], os.Stdout, os.Stderr))
			}
		case "help":
			if len(os.Args) >= 3 && os.Args[2] == "op" {
				exit(runHelpOp(os.Args[3:], os.Stdout, os.Stderr))
			}
		}
		if isCardPromoteAll(os.Args[1:]) {
			exit(runCardPromoteAll(os.Args[3:], os.Stdout, os.Stderr))
		}
		if isTaskPromote(os.Args[1:]) {
			exit(runTaskPromoteCmd(os.Args[3:], os.Stdout, os.Stderr))
		}
		if isSugarVerb(os.Args[1:]) {
			exit(runSugarCmd(os.Args[1:], os.Stdout, os.Stderr))
		}
	}

	// Past this point the full-screen TUI runs (`lumi`, `lumi <dir>`,
	// `lumi open` falling through): it must never prompt on the terminal.
	disableStepUpForTUI()
	localWarn, bookWait = ui.Warn, bookyaml.WaitUI

	rootDir, initialNote, splash, exitCode, ok := parseArgs(takeReduceMotion(os.Args[1:]))
	if !ok {
		exit(exitCode)
	}

	// Book registry (books.yaml; imported once from vaults.yaml). A
	// failure here never blocks opening notes.
	store, berr := books.Open()
	if berr != nil {
		fmt.Fprintf(os.Stderr, i18n.T(i18n.CliWarnBooksYaml), berr)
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
		exit(runPiped(rootDir, initialNote, os.Stdout, os.Stderr))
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
	f, err := account.Load()
	if err == nil {
		accounts = f.Accounts
	} else {
		fmt.Fprintf(os.Stderr, i18n.T(i18n.CliErrReadAccountsFile), err)
	}
	ui.SetAccountsFault(err) // the status line shows it until a Load works
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr := feed.NewManager(store, accounts)
	mgr.Start(ctx)
	if err == nil && saysWhoSignedOut(f) {
		go mgr.ForgetSignedOut()
	}
	// Find the image renderer (a PATH walk; inside tmux, tmux processes)
	// off the event loop, before the first note with an image needs it.
	go image.TextRenderer()
	// Shared sign-in with Lumi.app (SPEC-LIVROS §8).
	acctSync := startAccountSync(ctx, mgr, accounts)
	defer acctSync.stop()
	installHomeServices(mgr)
	hup := watchHangups()

	for first := true; ; first = false {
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
					fmt.Fprintf(os.Stderr, i18n.T(i18n.CliWarnBooksYamlUpdate), err)
				}
			}
			// Keep vaults.yaml's last_opened_at fresh for older clients.
			_, _ = account.BumpLastOpenedAt(rootDir, time.Now())
		}

		// Opens the note, or the book's last note, or the empty home
		// with the floating explorer open (ui/lastnote.go).
		ui.AppVersion = Version
		var model ui.Model // its Edits outlive a panic
		if startHome {
			model = ui.NewStartModel(rootDir).WithBooks(mgr, activeID)
			startHome = false
		} else {
			model = ui.NewModelWithInitialNote(rootDir, initialNote).WithBooks(mgr, activeID)
		}

		if first {
			model = model.TellRecovered()
		}

		p := tea.NewProgram(model, ui.ProgramOptions(nil, nil)...)
		acctSync.setSend(p.Send)
		ui.SetProgramSend(p.Send)
		final, err := hup.run(p)
		ui.SetProgramSend(nil)
		acctSync.setSend(nil)
		// the built-in editor may have changed the cursor shape (DECSCUSR)
		fmt.Fprint(os.Stdout, vim.ResetCursorShape)
		model.Edits().Flush(os.Stderr, errors.Is(err, tea.ErrProgramPanic))
		if err != nil {
			fmt.Fprintf(os.Stderr, i18n.T(i18n.CliErrorV), err)
			exit(1)
		}
		// `gb` / `g1`–`g9` picked another book: restart the model on it.
		if fm, ok := final.(ui.Model); ok && fm.SwitchTarget() != "" {
			rootDir, initialNote, splash = fm.SwitchTarget(), fm.SwitchNote(), false
			continue
		}
		account.WaitEnded(2 * time.Second)
		return
	}
}

// hangups ends the running program, as quitting does, when the terminal window
// closes (SIGHUP), so that what comes after it still runs. bubbletea sees to
// the other signals.
type hangups struct {
	mu   sync.Mutex
	seen int
	p    *tea.Program
}

// watchHangups never stops: a second SIGHUP must not end lumi while it saves.
// (An ignored signal would be ignored by $EDITOR too.)
func watchHangups() *hangups {
	h := &hangups{}
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGHUP)
	go func() {
		for range c {
			h.mu.Lock()
			h.seen++
			p := h.p
			h.mu.Unlock()
			if p != nil {
				go p.Quit() // waits when p has not started
			}
		}
	}()
	return h
}

func (h *hangups) run(p *tea.Program) (tea.Model, error) {
	h.mu.Lock()
	h.p = p
	gone := h.seen > 0
	h.mu.Unlock()
	if gone { // there is no terminal for another book
		go p.Quit()
	}
	return p.Run()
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
		fmt.Print(usage())
		return "", "", false, 0, false
	case "--version", "-v", "version":
		fmt.Printf("lumi %s\n", Version)
		return "", "", false, 0, false
	}

	if strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(os.Stderr, i18n.T(i18n.CliErrUnknownFlag), args[0])
		fmt.Fprint(os.Stderr, usage())
		return "", "", false, 64, false
	}

	target := args[0]
	info, err := os.Stat(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, i18n.T(i18n.CliErrCannotOpen), target, err)
		return "", "", false, 1, false
	}
	if info.IsDir() {
		return target, "", false, 0, true
	}
	// Single file: must be markdown for lumi to make sense of it.
	if !strings.HasSuffix(strings.ToLower(target), ".md") {
		fmt.Fprintf(os.Stderr, i18n.T(i18n.CliErrNotDirOrMd), target)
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
		fmt.Fprintf(os.Stderr, i18n.T(i18n.CliErrCannotOpen), dir, err)
		return "", "", 1, false
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, i18n.T(i18n.CliErrNotDir), dir)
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

// saysWhoSignedOut: f was read whole, so an account in it without a token has none.
func saysWhoSignedOut(f *account.File) bool {
	return f.Version >= account.RegistryVersion && !f.ReadOnly && !f.NoTokens
}
