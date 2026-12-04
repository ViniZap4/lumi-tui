package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/vinizap/lumi/tui-client/i18n"
)

func TestTakeLang(t *testing.T) {
	defer i18n.Set(i18n.PtBR)
	got := takeLang([]string{"books", "--lang", "en", "list"})
	if strings.Join(got, " ") != "books list" || i18n.Current() != i18n.En {
		t.Fatalf("--lang en: %v %s", got, i18n.Current())
	}
	got = takeLang([]string{"--lang=pt-BR", "accounts"})
	if strings.Join(got, " ") != "accounts" || i18n.Current() != i18n.PtBR {
		t.Fatalf("--lang=pt-BR: %v %s", got, i18n.Current())
	}
	// after `--` the flag is data, not ours
	got = takeLang([]string{"op", "x", "--", "--lang", "en"})
	if strings.Join(got, " ") != "op x -- --lang en" || i18n.Current() != i18n.PtBR {
		t.Fatalf("after --: %v %s", got, i18n.Current())
	}
}

// TestCLIEnglish: the same command speaks English when the language is en,
// while the JSON envelope keeps message_pt in pt-BR.
func TestCLIEnglish(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withLang(t, i18n.En)
	var out, errb bytes.Buffer
	if code := runBooksCmd([]string{"list"}, &out, &errb); code != 0 {
		t.Fatalf("%d %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "No books yet. Add one with 'lumi books link <path>'") {
		t.Fatalf("books list: %q", out.String())
	}
	out.Reset()
	errb.Reset()
	code := runUndoCmd([]string{}, &out, &errb)
	if code != 2 || !strings.Contains(errb.String(), "error (usage): say the changeset id (lumi undo <id>)") {
		t.Fatalf("undo: %d %q", code, errb.String())
	}
	out.Reset()
	errb.Reset()
	runUndoCmd([]string{"--json"}, &out, &errb)
	if !strings.Contains(out.String(), `"message_pt":"diga o id do changeset (lumi undo <id>)"`) {
		t.Fatalf("json envelope must stay pt-BR: %q", out.String())
	}
}
