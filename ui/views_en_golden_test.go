package ui

import (
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/i18n"
)

// English goldens for the board, calendar and project views: the same
// screens as their pt-BR goldens with the UI language set to English.

func TestBoardEnglishGolden(t *testing.T) {
	withLang(t, i18n.En)
	pinToday(t)
	dir := richVault(t)
	m := openNamed(t, sizedModel(t, dir, 100, 30), "Sprint")
	v := stripAnsi(m.View())
	for _, want := range []string{"board · reading", "lane"} {
		if !strings.Contains(v, want) {
			t.Errorf("board missing %q", want)
		}
	}
	golden(t, "board-en-100x30", m.View())
	m = keys(t, m, "i")
	golden(t, "board-edit-en-100x30", m.View())
}

func TestCalendarEnglishGolden(t *testing.T) {
	withLang(t, i18n.En)
	m, _, _ := calModel(t)
	v := stripAnsi(m.View())
	for _, want := range []string{"Calendar · December 2026", "Sun", "Wednesday, 12/02"} {
		if !strings.Contains(v, want) {
			t.Errorf("calendar missing %q", want)
		}
	}
	golden(t, "calendar-en-100x30", m.View())
}

func TestProjectEnglishGolden(t *testing.T) {
	withLang(t, i18n.En)
	m, _ := projViewModel(t)
	m = openNamed(t, m, "App")
	v := stripAnsi(m.View())
	for _, want := range []string{"1 Project", "6 Reports", "Milestones", "Recent issues"} {
		if !strings.Contains(v, want) {
			t.Errorf("project home missing %q", want)
		}
	}
	golden(t, "project-home-en-100x30", m.View())
	m = keys(t, m, "5")
	golden(t, "project-issues-en-100x30", m.View())
}
