package main

import (
	"testing"

	"github.com/vinizap/lumi/tui-client/account"
)

// The full-screen TUI never prompts for a step-up password on the tty
// (it would fight Bubbletea); CLI subcommands do, `lumi mcp` never.
func TestStepUpPrompterNilOnTUIPath(t *testing.T) {
	t.Cleanup(func() { account.SetStepUpPrompter(nil) })
	for _, first := range []string{"open", "/tmp/notes", "notes.md"} {
		enableCLIStepUp(first) // main() runs this before the dispatch
		disableStepUpForTUI()  // and this before parseArgs / the TUI
		if account.StepUpPrompter() != nil {
			t.Fatalf("%q: TUI path kept the prompter", first)
		}
	}
	enableCLIStepUp("vault")
	if account.StepUpPrompter() == nil {
		t.Fatal("CLI subcommand has no prompter")
	}
	enableCLIStepUp("mcp")
	if account.StepUpPrompter() != nil {
		t.Fatal("mcp must never prompt")
	}
}
