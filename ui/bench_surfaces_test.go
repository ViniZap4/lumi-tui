package ui

// Keypress-to-frame benchmarks for the surfaces bench_test.go does not
// cover (docs/PERF-BUDGETS.md §3.5): Início, the calendar pane, the
// project view, a terminal resize and a cold start. Each op is one
// Update plus the View that follows it, the work a key costs before
// the terminal sees the frame.
//
//   go test ./ui -run '^$' -bench . -benchmem

import (
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/vinizap/lumi/tui-client/internal/perfcorpus"
)

// benchKeys alternates two keys so the cursor stays in range.
func benchKeys(b *testing.B, m Model, fwd, back string, span int) {
	b.Helper()
	_ = m.View()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		k := fwd
		if i%(2*span) >= span {
			k = back
		}
		m = benchPress(m, k)
		_ = m.View()
	}
}

// BenchmarkStartKey: `j`/`k` on Início.
func BenchmarkStartKey(b *testing.B) {
	m, _, _, _ := newStartModel(b)
	benchKeys(b, m, "j", "k", 3)
}

// BenchmarkCalendarKey: `l`/`h` (next / previous day) in the month view.
func BenchmarkCalendarKey(b *testing.B) {
	m, _, _ := calModel(b)
	benchKeys(b, m, "l", "h", 5)
}

// BenchmarkProjectKey: `j`/`k` on the project home tab.
func BenchmarkProjectKey(b *testing.B) {
	m, _ := projViewModel(b)
	m = openNamed(b, m, "App")
	if m.ws.focus.proj == nil {
		b.Fatal("setup: project view not open")
	}
	benchKeys(b, m, "j", "k", 3)
}

// BenchmarkResize: a terminal resize with a 200 KB note in the reader
// (the prose re-wraps; widths alternate so the cache never answers).
func BenchmarkResize(b *testing.B) {
	m := benchNoteModel(b, 200*perfcorpus.KB, 100, 30)
	widths := []int{80, 81, 82, 83, 84, 85, 86, 87, 88, 89, 90}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next, cmd := m.Update(tea.WindowSizeMsg{Width: widths[i%len(widths)] + 10*(i/len(widths)%7), Height: 30})
		m = settle(next.(Model), cmd)
		_ = m.View()
	}
}

// BenchmarkColdStart: `lumi` on a 10k-note book to its first frame
// (model, Init, listing, first View) and Início to its first frame.
func BenchmarkColdStart(b *testing.B) {
	b.Run("book10k", func(b *testing.B) {
		dir := benchBook(b, benchBookNotes)
		forgetLastNoteB(dir)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			m := benchResize(drive(NewModelWithInitialNote(dir, "")), 80, 24)
			_ = m.View()
		}
	})
	b.Run("inicio", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			b.StopTimer()
			m, _, _, _ := newStartModel(b)
			b.StartTimer()
			_ = m.View()
		}
	})
}

// BenchmarkBookOpen: entering a 10k-note folder (listing + first frame).
func BenchmarkBookOpen(b *testing.B) {
	dir := benchBook(b, benchBookNotes)
	forgetLastNoteB(dir)
	base := benchResize(drive(NewModelWithInitialNote(dir, "")), 80, 24)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m := benchPressSync(base, "l")
		if len(m.items) < benchBookNotes {
			b.Fatal(fmt.Sprintf("%d items", len(m.items)))
		}
		_ = m.View()
	}
}
