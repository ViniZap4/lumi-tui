package main

import (
	"strings"
	"testing"
)

const tplBookYAML = `daily:
  folder: Diário
templates:
  folder: Modelos
rules:
  - folder: Projetos
    template: Modelos/Projeto.md
    name: "{{date:YYYY-MM-DD}} {{title}}"
  - folder: Inbox
    promote_target: true
`

func seedTemplates(t *testing.T) string {
	t.Helper()
	local := seedOpEnv(t, "")
	old := opNow
	opNow = func() string { return "2026-12-01T09:30:00" }
	t.Cleanup(func() { opNow = old })
	writeFiles(t, local, map[string]string{
		".lumi/book.yaml":    tplBookYAML,
		"Modelos/Projeto.md": "---\ntags: [projeto]\n---\n# {{title}}\n\n{{date:D [de] MMMM}} {{time}} · {{book}}\n- [ ] {{cursor}}\n",
		"semana.md":          "# Semana\n\n- [ ] Ligar para Ana 📅 2026-12-04 #trabalho\n  - levar orçamento\n- [ ] Outra\n",
	})
	return local
}

// A folder rule names and fills a note created from the CLI on a local book.
func TestNoteCreateRuleLocal(t *testing.T) {
	local := seedTemplates(t)
	code, out, errOut := runCLI(t, "note", "create", "Projetos/Lumi", "--book", "Notas")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "criada: Projetos/2026-12-01 Lumi.md") || !strings.Contains(out, "regra da pasta: Projetos") {
		t.Fatalf("human output:\n%s", out)
	}
	want := "---\ntags:\n  - projeto\n---\n# Lumi\n\n1 de dezembro 09:30 · Notas\n- [ ] \n"
	if got := readFile(t, local, "Projetos/2026-12-01 Lumi.md"); got != want {
		t.Fatalf("file %q\nwant %q", got, want)
	}
	// --rules=false creates the plain note; an explicit template wins.
	if code, out, errOut = runCLI(t, "note", "create", "Projetos/Cru", "--book", "Notas", "--rules=false"); code != 0 {
		t.Fatalf("rules off: %d %s %s", code, out, errOut)
	}
	if got := readFile(t, local, "Projetos/Cru.md"); got != "" {
		t.Fatalf("plain note %q", got)
	}
	if code, out, errOut = runCLI(t, "note", "create", "Outros/X", "--book", "Notas", "--template", "Projeto"); code != 0 {
		t.Fatalf("template: %d %s %s", code, out, errOut)
	}
	if got := readFile(t, local, "Outros/X.md"); !strings.HasPrefix(got, "---\ntags:\n  - projeto\n---\n# X\n") {
		t.Fatalf("templated %q", got)
	}
}

func TestTemplateListInsertLocal(t *testing.T) {
	local := seedTemplates(t)
	code, out, errOut := runCLI(t, "template", "list", "--book", "Notas")
	if code != 0 || !strings.Contains(out, "modelos em Modelos/\n  Projeto  — # {{title}}") {
		t.Fatalf("list %d:\n%s %s", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "template", "insert", "Notas/semana", "Projeto")
	if code != 0 {
		t.Fatalf("insert %d: %s %s", code, out, errOut)
	}
	want := "---\ntags:\n  - projeto\n---\n# Semana\n\n- [ ] Ligar para Ana 📅 2026-12-04 #trabalho\n  - levar orçamento\n- [ ] Outra\n\n# semana\n\n1 de dezembro 09:30 · Notas\n- [ ] \n"
	if got := readFile(t, local, "semana.md"); got != want {
		t.Fatalf("inserted %q\nwant %q", got, want)
	}
	if code, _, _ = runCLI(t, "template", "insert", "Notas/semana", "Nada"); code == 0 {
		t.Fatal("missing template accepted")
	}
}

func TestTaskPromoteLocal(t *testing.T) {
	local := seedTemplates(t)
	code, out, errOut := runDates(t, runTaskPromoteCmd, "Notas/semana", "--match", "ligar")
	if code != 0 {
		t.Fatalf("promote %d: %s %s", code, out, errOut)
	}
	if !strings.Contains(out, "criada: Inbox/Ligar para Ana.md") {
		t.Fatalf("human output:\n%s", out)
	}
	note := readFile(t, local, "Inbox/Ligar para Ana.md")
	if note != "---\ndue: 2026-12-04\ntags:\n  - trabalho\ntitle: Ligar para Ana\n---\n# Ligar para Ana\n\n- levar orçamento\n" {
		t.Fatalf("note %q", note)
	}
	src := readFile(t, local, "semana.md")
	if !strings.HasPrefix(src, "# Semana\n\n- [ ] [Ligar para Ana](<Inbox/Ligar para Ana.md>) 📅 2026-12-04 #trabalho ^") || !strings.HasSuffix(src, "\n- [ ] Outra\n") {
		t.Fatalf("source %q", src)
	}
	// A board card goes through card.promote.
	code, out, errOut = runDates(t, runTaskPromoteCmd, "Notas/quadro", "--match", "revisar", "--folder", "posts")
	if code != 0 || !strings.Contains(out, "criada: posts/") {
		t.Fatalf("card promote %d: %s %s", code, out, errOut)
	}
	if code, _, _ = runDates(t, runTaskPromoteCmd, "Notas/semana"); code != 2 {
		t.Fatalf("usage exit %d", code)
	}
}

// A broken .lumi/book.yaml fails the template ops loudly.
func TestBadBookYAML(t *testing.T) {
	local := seedTemplates(t)
	writeFiles(t, local, map[string]string{".lumi/book.yaml": "rules:\n  - folder: ../fora\n"})
	if code, _, errOut := runCLI(t, "note", "create", "x", "--book", "Notas"); code == 0 || !strings.Contains(errOut, "book.yaml") {
		t.Fatalf("bad rules accepted: %d %s", code, errOut)
	}
}
