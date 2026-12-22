package main

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/vinizap/lumi/tui-client/ui"
)

// hangup is a program whose terminal closes as soon as it starts.
type hangup struct{ t *testing.T }

func (h hangup) Init() tea.Cmd                       { return func() tea.Msg { hangUp(h.t); return nil } }
func (h hangup) Update(tea.Msg) (tea.Model, tea.Cmd) { return h, nil }
func (h hangup) View() string                        { return "" }

func hangUp(t *testing.T) {
	p, err := os.FindProcess(os.Getpid())
	if err == nil {
		err = p.Signal(syscall.SIGHUP)
	}
	if err != nil {
		t.Error(err)
	}
}

// The terminal window closing ends the program in an orderly way, and a second
// signal does not stop main from saving what is open.
func TestTheTerminalClosingKeepsTheEdits(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no SIGHUP; closing the console is a SIGTERM")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	dir := t.TempDir()
	file := filepath.Join(dir, "um.md")
	if err := os.WriteFile(file, []byte("corpo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	model := ui.NewModelWithInitialNote(dir, file)
	var tm tea.Model = model
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	for _, k := range []string{"i", "A", "m", "e", "u"} {
		tm, _ = tm.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
	}

	h := watchHangups()
	p := tea.NewProgram(hangup{t}, tea.WithInput(nil), tea.WithOutput(io.Discard))
	stuck := time.AfterFunc(10*time.Second, p.Kill)
	defer stuck.Stop()
	if m, err := h.run(p); err != nil || m == nil {
		t.Fatalf("%v, %v", m, err)
	}
	hangUp(t)
	for seen, end := 0, time.Now().Add(10*time.Second); seen < 2; time.Sleep(time.Millisecond) {
		h.mu.Lock()
		seen = h.seen
		h.mu.Unlock()
		if time.Now().After(end) {
			t.Fatal("the second signal did not come")
		}
	}
	model.Edits().Flush(io.Discard, false)
	if b, err := os.ReadFile(file); err != nil || string(b) != "corpomeu\n" {
		t.Fatalf("%q, %v", b, err)
	}
}

// TestParseArgs locks in the launch behaviour of `lumi`, `lumi <dir>`,
// `lumi <file.md>`, and `lumi --help`. The most subtle case is when no
// CLI arg is supplied: splash=true only if $LUMI_NOTES_DIR is also
// unset — anyone with the env var pointing at their notes dir wants
// the file browser, not an animation.
func TestParseArgs(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "note.md")
	if err := os.WriteFile(mdPath, []byte("# x\n"), 0644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	nonMd := filepath.Join(dir, "thing.txt")
	if err := os.WriteFile(nonMd, []byte("x"), 0644); err != nil {
		t.Fatalf("seed: %v", err)
	}

	type want struct {
		rootDir, initialNote string
		splash, ok           bool
		exitCode             int
	}

	cases := []struct {
		name string
		args []string
		env  map[string]string
		want want
	}{
		{
			name: "no args, no env -> splash on cwd",
			args: nil,
			want: want{rootDir: ".", splash: true, ok: true},
		},
		{
			name: "no args, LUMI_NOTES_DIR set -> tree on env dir",
			args: nil,
			env:  map[string]string{"LUMI_NOTES_DIR": dir},
			want: want{rootDir: dir, splash: false, ok: true},
		},
		{
			name: "explicit dir -> tree, no splash",
			args: []string{dir},
			want: want{rootDir: dir, splash: false, ok: true},
		},
		{
			name: "explicit file -> tree on parent + initial note",
			args: []string{mdPath},
			want: want{rootDir: dir, initialNote: mdPath, splash: false, ok: true},
		},
		{
			name: "non-md file -> error exit",
			args: []string{nonMd},
			want: want{ok: false, exitCode: 1},
		},
		{
			name: "missing path -> error exit",
			args: []string{filepath.Join(dir, "ghost.md")},
			want: want{ok: false, exitCode: 1},
		},
		{
			name: "--help -> exit 0",
			args: []string{"--help"},
			want: want{ok: false, exitCode: 0},
		},
		{
			name: "--version -> exit 0",
			args: []string{"--version"},
			want: want{ok: false, exitCode: 0},
		},
		{
			name: "unknown flag -> usage exit",
			args: []string{"--bogus"},
			want: want{ok: false, exitCode: 64},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Restore env after each case so cases don't leak.
			t.Setenv("LUMI_NOTES_DIR", "")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			gotRoot, gotInit, gotSplash, gotExit, gotOk := parseArgs(tc.args)
			if gotOk != tc.want.ok {
				t.Fatalf("ok = %v, want %v", gotOk, tc.want.ok)
			}
			if !tc.want.ok {
				if gotExit != tc.want.exitCode {
					t.Fatalf("exitCode = %d, want %d", gotExit, tc.want.exitCode)
				}
				return
			}
			if gotRoot != tc.want.rootDir {
				t.Fatalf("rootDir = %q, want %q", gotRoot, tc.want.rootDir)
			}
			if gotInit != tc.want.initialNote {
				t.Fatalf("initialNote = %q, want %q", gotInit, tc.want.initialNote)
			}
			if gotSplash != tc.want.splash {
				t.Fatalf("splash = %v, want %v", gotSplash, tc.want.splash)
			}
		})
	}
}

func TestTakeReduceMotion(t *testing.T) {
	t.Setenv("REDUCE_MOTION", "")
	got := takeReduceMotion([]string{"--reduce-motion", "notes"})
	if len(got) != 1 || got[0] != "notes" || os.Getenv("REDUCE_MOTION") != "1" {
		t.Fatalf("args %v env %q", got, os.Getenv("REDUCE_MOTION"))
	}
	t.Setenv("REDUCE_MOTION", "")
	if got := takeReduceMotion([]string{"notes"}); len(got) != 1 || os.Getenv("REDUCE_MOTION") != "" {
		t.Fatal("no flag, no change")
	}
}
