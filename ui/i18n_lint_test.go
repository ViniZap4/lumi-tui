package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// TestNoHardcodedPortuguese is a heuristic guard for the i18n catalog
// (package i18n): it flags string literals in ui/*.go that look like
// pt-BR copy (an accented letter, or a common Portuguese word) and are
// not on the allowlist, so new user-visible text goes through i18n.T.
//
// What it skips: switch case values, `Keywords:`/`detail:` search
// aliases, struct tags, imports and _test.go files. What stays allowed
// is listed, one literal per line, in testdata/i18n-allow.txt: data the
// UI parses or writes (date words, folder names like Modelos, ex
// command aliases), language names, and spec tokens. When the test
// flags a literal: move it to the catalog, or, if it is not copy, add
// it to the allowlist. LUMI_I18N_ALLOW_UPDATE=1 rewrites the allowlist
// with every current hit (review that diff like a golden).
func TestNoHardcodedPortuguese(t *testing.T) {
	allowPath := filepath.Join("testdata", "i18n-allow.txt")
	allow := map[string]bool{}
	if data, err := os.ReadFile(allowPath); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			if l != "" && !strings.HasPrefix(l, "#") {
				allow[l] = true
			}
		}
	}
	hits := ptLiterals(t)
	if os.Getenv("LUMI_I18N_ALLOW_UPDATE") == "1" {
		var keys []string
		for k := range hits {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		head := "# Literals in ui/*.go that look Portuguese but are not UI copy (see i18n_lint_test.go).\n"
		if err := os.WriteFile(allowPath, []byte(head+strings.Join(keys, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	var bad []string
	for lit, where := range hits {
		if !allow[lit] {
			bad = append(bad, where+": "+lit)
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Errorf("%d hard-coded pt-BR string(s); use i18n.T (or add non-copy literals to %s):\n%s",
			len(bad), allowPath, strings.Join(bad, "\n"))
	}
}

var (
	ptAccent = regexp.MustCompile(`[ãõçáéíóúâêôàÃÕÇÁÉÍÓÚÂÊÔ]`)
	ptWord   = regexp.MustCompile(`(?i)(^|[^\pL])(de|da|das|dos|para|não|nenhum|nenhuma|uma|um|em|na|ao|sem|livro|livros|nota|notas|abrir|fechar|pasta|conta|contas|servidor|ainda|aqui|já|salvo|erro|novo|nova|apagar|mover|entrar|sair|tecla|teclas|hoje|ontem|amanhã|cancelar|buscar|filtrar)([^\pL]|$)`)
)

// ptLiterals maps each Portuguese-looking literal to its first position.
func ptLiterals(t *testing.T) map[string]string {
	t.Helper()
	files, _ := filepath.Glob("*.go")
	fset := token.NewFileSet()
	out := map[string]string{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		skip := map[*ast.BasicLit]bool{}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ImportSpec:
				skip[x.Path] = true
			case *ast.Field:
				if x.Tag != nil {
					skip[x.Tag] = true
				}
			case *ast.CaseClause:
				for _, e := range x.List {
					if l, ok := e.(*ast.BasicLit); ok {
						skip[l] = true
					}
				}
			case *ast.KeyValueExpr:
				if id, ok := x.Key.(*ast.Ident); ok && (id.Name == "Keywords" || id.Name == "detail") {
					ast.Inspect(x.Value, func(n ast.Node) bool {
						if l, ok := n.(*ast.BasicLit); ok {
							skip[l] = true
						}
						return true
					})
				}
			}
			return true
		})
		ast.Inspect(file, func(n ast.Node) bool {
			l, ok := n.(*ast.BasicLit)
			if !ok || l.Kind != token.STRING || skip[l] {
				return true
			}
			s, err := strconv.Unquote(l.Value)
			if err != nil || strings.TrimSpace(s) == "" {
				return true
			}
			if ptAccent.MatchString(s) || ptWord.MatchString(s) {
				key := strconv.Quote(s)
				if _, seen := out[key]; !seen {
					out[key] = fset.Position(l.Pos()).String()
				}
			}
			return true
		})
	}
	return out
}
