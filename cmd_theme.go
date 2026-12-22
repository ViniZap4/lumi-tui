package main

// `lumi theme list|check|export|credits` (docs/SPEC-THEMES.md §8.3): the
// themes this device has, and what lumi makes of a theme file. Nothing
// here writes a file.

import (
	"fmt"
	"io"
	"strings"

	"github.com/ViniZap4/lumi-spec/go/themes"

	"github.com/vinizap/lumi/tui-client/i18n"
	"github.com/vinizap/lumi/tui-client/theme"
)

func runThemeCmd(args []string, stdout, stderr io.Writer) int {
	f, cerr := parseCmdFlags(args, nil, []string{"help"})
	if cerr != nil {
		return emit(stdout, stderr, f.json, nil, cerr, nil)
	}
	verb := ""
	if len(f.pos) > 0 {
		verb = f.pos[0]
	}
	switch {
	case f.bools["help"] || verb == "help" || verb == "-h":
		fmt.Fprint(stdout, i18n.T(i18n.CliUsageTheme))
		return 0
	case verb == "list" && len(f.pos) == 1:
		return themeList(stdout, stderr, f.json)
	case verb == "check" && len(f.pos) == 2:
		return themeCheck(f.pos[1], stdout)
	case verb == "export" && len(f.pos) == 2:
		text, ok := theme.Export(f.pos[1])
		if !ok {
			fmt.Fprintln(stderr, i18n.T(i18n.ThemeNotFound, theme.Printable(f.pos[1])))
			return exitFor("not_found")
		}
		fmt.Fprint(stdout, text)
		return 0
	case verb == "credits" && len(f.pos) == 1:
		fmt.Fprint(stdout, theme.Credits())
		return 0
	}
	fmt.Fprint(stderr, i18n.T(i18n.CliUsageTheme))
	return exitFor("usage")
}

type themeRow struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Family     string `json:"family"`
	Appearance string `json:"appearance"`
	File       string `json:"file,omitempty"`
}

type themeFileRow struct {
	File     string        `json:"file"`
	ID       string        `json:"id,omitempty"`
	Shadowed string        `json:"shadowed_by,omitempty"`
	Errors   []themes.Diag `json:"errors,omitempty"`
	Warnings []themes.Diag `json:"warnings,omitempty"`
}

// themeList prints the themes by family. A pipe and --json get the ids and
// the English names, whatever the interface language.
func themeList(stdout, stderr io.Writer, jsonOut bool) int {
	human := !jsonOut && stdoutIsTerminal()
	if !human {
		defer i18n.Set(i18n.Current())
		i18n.Set(i18n.En)
	}
	var rows []themeRow
	names := map[string]string{}
	for _, in := range theme.List() {
		r := themeRow{ID: theme.Printable(in.ID), Name: in.Name, Family: in.Family, Appearance: "light", File: theme.Printable(in.File)}
		if in.Dark {
			r.Appearance = "dark"
		}
		names[in.Family] = in.FamilyName
		rows = append(rows, r)
	}
	var files []themeFileRow
	for _, s := range theme.Files() {
		files = append(files, themeFileRow{theme.Printable(s.File), theme.Printable(s.ID), theme.Printable(s.Shadowed), s.Errors, s.Warnings})
	}
	if jsonOut {
		return emit(stdout, stderr, true, map[string]any{"themes": rows, "files": files}, nil, nil)
	}
	if !human {
		for _, r := range rows {
			fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\n", r.ID, r.Appearance, r.Family, r.Name, r.File)
		}
		return 0
	}
	last := ""
	for _, r := range rows {
		if r.Family != last {
			if last != "" {
				fmt.Fprintln(stdout)
			}
			fmt.Fprintln(stdout, names[r.Family])
			last = r.Family
		}
		mode := i18n.T(i18n.ThemeLight)
		if r.Appearance == "dark" {
			mode = i18n.T(i18n.ThemeDark)
		}
		fmt.Fprintln(stdout, strings.TrimRight(fmt.Sprintf("  %-24s %-7s %-22s %s", r.Name, mode, r.ID, r.File), " "))
	}
	for _, s := range theme.Files() {
		if len(s.Errors) > 0 {
			fmt.Fprintf(stdout, "\n%s (%s)\n", theme.Printable(s.File), i18n.T(i18n.ThemeNotUsed))
			printDiags(stdout, s.Errors, nil)
		} else if s.Shadowed != "" {
			fmt.Fprintf(stdout, "\n%s (%s)\n  %s\n", theme.Printable(s.File), i18n.T(i18n.ThemeNotUsed), theme.ShadowedText(s.Shadowed))
		}
	}
	return 0
}

func printDiags(w io.Writer, errs, warns []themes.Diag) {
	for _, d := range errs {
		fmt.Fprintln(w, "  ✗ "+theme.ErrorText(d))
	}
	for _, d := range warns {
		fmt.Fprintln(w, "  ! "+theme.WarningText(d))
	}
}

// themeCheck says what lumi makes of one file (exit 1 on an error).
func themeCheck(path string, stdout io.Writer) int {
	s := theme.Check(path)
	if len(s.Errors) > 0 {
		fmt.Fprintln(stdout, theme.Printable(s.File))
		printDiags(stdout, s.Errors, s.Warnings)
		return 1
	}
	fmt.Fprintln(stdout, i18n.T(i18n.ThemeOK, theme.Printable(s.File), s.Name, theme.Printable(s.ID)))
	printDiags(stdout, nil, s.Warnings)
	if s.Legacy {
		fmt.Fprintln(stdout, "  "+i18n.T(i18n.ThemeOldDrawn))
	}
	return 0
}
