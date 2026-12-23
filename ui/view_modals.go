package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/vinizap/lumi/tui-client/filesystem"
	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/internal/termsafe"
	"github.com/vinizap/lumi/tui-client/theme"
)

// renderWithNavModal renders a 3-column navigation modal (parent | current | preview)
// overlaid on top of the note view — the same layout as the main tree browser.
func (m Model) renderWithNavModal(base string) string {
	modalWidth := min(m.width-4, 110)
	modalInner := modalWidth - 6 // padding + border

	// Path header
	navPath := strings.TrimPrefix(m.navDir, m.rootDir)
	if navPath == "" {
		navPath = "~"
	} else {
		navPath = "~" + navPath
	}

	var header strings.Builder
	header.WriteString(lipgloss.NewStyle().
		Bold(true).
		Foreground(primaryColor).
		Render(" " + termsafe.Name(navPath)))
	if m.navDir != m.rootDir {
		parentName := filepath.Base(filepath.Dir(m.navDir))
		if filepath.Dir(m.navDir) == m.rootDir {
			parentName = "~"
		}
		header.WriteString(lipgloss.NewStyle().
			Foreground(mutedColor).
			Render("  <- " + termsafe.Name(parentName)))
	}

	// Column dimensions
	leftW := modalInner / 4
	centerW := modalInner / 3
	rightW := modalInner - leftW - centerW - 6 // separators
	colHeight := min(m.height-10, 20)
	if colHeight < 6 {
		colHeight = 6
	}

	// Build the three columns
	leftCol := m.navParentCol(leftW, colHeight)
	centerCol := m.navCenterCol(centerW, colHeight)
	rightCol := m.navPreviewCol(rightW, colHeight)

	sep := lipgloss.NewStyle().Foreground(theme.Current.Separator).Render(" | ")

	columns := lipgloss.JoinHorizontal(
		lipgloss.Top,
		leftCol,
		sep,
		centerCol,
		sep,
		rightCol,
	)

	// Assemble modal content
	var modal strings.Builder
	modal.WriteString(header.String())
	modal.WriteString("\n")
	modal.WriteString(lipgloss.NewStyle().
		Foreground(theme.Current.Separator).
		Render(strings.Repeat("-", modalInner)))
	modal.WriteString("\n")
	modal.WriteString(columns)

	modalBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.Current.Border).
		Background(surfaceBg).
		Padding(1, 2).
		Width(modalWidth).
		Render(modal.String())

	return lipgloss.Place(
		m.width,
		m.height,
		lipgloss.Center,
		lipgloss.Center,
		modalBox,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceForeground(theme.Current.OverlayBg),
		lipgloss.WithWhitespaceBackground(overlaySurface),
	)
}

// navParentCol renders the left column showing items in the parent directory.
func (m Model) navParentCol(width, height int) string {
	var s strings.Builder

	if m.navDir != m.rootDir {
		parentDir := filepath.Dir(m.navDir)
		parentFolders, _ := filesystem.ListFolders(parentDir)
		parentNotes, _ := filesystem.ListNotes(parentDir)

		maxItems := height
		count := 0

		for _, f := range parentFolders {
			if count >= maxItems {
				break
			}
			name := termsafe.Name(f.Name)
			if f.Path == m.navDir {
				s.WriteString(lipgloss.NewStyle().
					Foreground(accentColor).
					Bold(true).
					Render(" > " + name))
			} else {
				s.WriteString(lipgloss.NewStyle().
					Foreground(mutedColor).
					Render("   " + name))
			}
			s.WriteString("\n")
			count++
		}

		for _, n := range parentNotes {
			if count >= maxItems {
				break
			}
			s.WriteString(lipgloss.NewStyle().
				Foreground(mutedColor).
				Render("   " + termsafe.Name(n.Title)))
			s.WriteString("\n")
			count++
		}
	}

	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		Render(s.String())
}

// navCenterCol renders the center column with the current navItems and navCursor.
func (m Model) navCenterCol(width, height int) string {
	var s strings.Builder

	maxItems := height
	start := 0
	if m.navCursor >= maxItems {
		start = m.navCursor - maxItems + 1
	}

	for i := start; i < len(m.navItems) && i < start+maxItems; i++ {
		item := m.navItems[i]
		name := item.Name
		if item.IsFolder {
			name += "/"
		}

		if i == m.navCursor {
			line := lipgloss.NewStyle().
				Foreground(theme.Current.On(accentColor)).
				Background(accentColor).Reverse(mono).
				Bold(true).
				Width(width - 1).
				Render(" > " + name)
			s.WriteString(line)
		} else {
			s.WriteString(lipgloss.NewStyle().
				Width(width - 1).
				Render("   " + name))
		}
		s.WriteString("\n")
	}

	if len(m.navItems) == 0 {
		s.WriteString(DimItemStyle.Render("   " + i18n.T(i18n.CoreEmptyParen)))
	}

	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		Render(s.String())
}

// navPreviewCol renders the right column showing a preview of the selected item.
func (m Model) navPreviewCol(width, height int) string {
	var s strings.Builder

	if m.navCursor >= len(m.navItems) {
		return lipgloss.NewStyle().Width(width).Height(height).Render("")
	}

	item := m.navItems[m.navCursor]

	if item.IsFolder {
		s.WriteString(lipgloss.NewStyle().
			Foreground(secondaryColor).
			Bold(true).
			Render(" " + item.Name + "/"))
		s.WriteString("\n\n")

		subFolders, _ := filesystem.ListFolders(item.Path)
		notes, _ := filesystem.ListNotes(item.Path)

		if len(subFolders) > 0 || len(notes) > 0 {
			s.WriteString(lipgloss.NewStyle().
				Foreground(mutedColor).
				Render(" " + i18n.N(i18n.CoreNItems, len(subFolders)+len(notes))))
			s.WriteString("\n\n")

			count := 0
			for _, f := range subFolders {
				if count >= height-5 {
					break
				}
				s.WriteString(lipgloss.NewStyle().
					Foreground(mutedColor).
					Render("   " + termsafe.Name(f.Name) + "/"))
				s.WriteString("\n")
				count++
			}
			for _, n := range notes {
				if count >= height-5 {
					break
				}
				s.WriteString("   " + termsafe.Name(n.Title))
				s.WriteString("\n")
				count++
			}
		} else {
			s.WriteString(DimItemStyle.Render(i18n.T(i18n.CoreEmptyFolder)))
		}
	} else if item.Note != nil {
		s.WriteString(lipgloss.NewStyle().
			Foreground(secondaryColor).
			Bold(true).
			Render(" " + termsafe.Name(item.Note.Title)))
		s.WriteString("\n")
		s.WriteString(lipgloss.NewStyle().
			Foreground(mutedColor).
			Render(fmt.Sprintf(" %s", noteDate(item.Note.UpdatedAt))))
		s.WriteString("\n")
		s.WriteString(lipgloss.NewStyle().
			Foreground(theme.Current.Separator).
			Render(" " + strings.Repeat("-", width-3)))
		s.WriteString("\n")

		lines := strings.Split(item.Note.Content, "\n")
		previewLines := min(height-4, len(lines))
		for i := 0; i < previewLines; i++ {
			line := lines[i]
			if len(line) > width-3 {
				line = line[:width-6] + "..."
			}
			s.WriteString(" " + line)
			s.WriteString("\n")
		}
	}

	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		Render(s.String())
}
