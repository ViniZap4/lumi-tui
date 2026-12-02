package opsreg

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// TypeLabel is a short human label for a schema: a `$defs` name
// (cardAddr), a type with its bounds, or an enum.
func (r *Registry) TypeLabel(s any) string {
	m, ok := s.(map[string]any)
	if !ok {
		return "any"
	}
	if ref, ok := m["$ref"].(string); ok {
		return ref[strings.LastIndex(ref, "/")+1:]
	}
	if en, ok := m["enum"].([]any); ok {
		parts := make([]string, len(en))
		for i, e := range en {
			parts[i] = fmt.Sprint(e)
		}
		return strings.Join(parts, "|")
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		if alts, ok := m[k].([]any); ok && m["type"] == nil {
			parts := make([]string, 0, len(alts))
			for _, a := range alts {
				parts = append(parts, r.TypeLabel(a))
			}
			return strings.Join(parts, "|")
		}
	}
	t, _ := m["type"].(string)
	switch t {
	case "array":
		return "[" + r.TypeLabel(m["items"]) + "]"
	case "integer", "number":
		lo, hasLo := m["minimum"].(float64)
		hi, hasHi := m["maximum"].(float64)
		switch {
		case hasLo && hasHi:
			return fmt.Sprintf("%s %g..%g", t, lo, hi)
		case hasLo:
			return fmt.Sprintf("%s ≥%g", t, lo)
		}
	case "":
		return "any"
	}
	return t
}

// Flags is how an argument is passed as a sugar flag.
func Flag(name string) string { return "--" + strings.ReplaceAll(name, "_", "-") }

func (o *Op) traits() string {
	var t []string
	if o.Read {
		t = append(t, "read")
	} else {
		t = append(t, "write")
	}
	if o.Destructive {
		t = append(t, "destructive")
	}
	if o.Idempotent {
		t = append(t, "idempotent")
	}
	if o.Executor == "server" {
		t = append(t, "server")
	}
	return strings.Join(t, ",")
}

// WriteList prints every op with its CLI verb and arguments (`lumi op
// --list`). It is generated from the registry so an agent can discover
// the whole surface in one call.
func (r *Registry) WriteList(w io.Writer) {
	fmt.Fprintf(w, "lumi-ops/1 registry %s — %d ops (lumi help op <name> for details)\n\n", r.Version, len(r.Ops))
	for _, o := range r.Sorted() {
		var args []string
		for _, p := range r.Properties(o) {
			a := p.Name + ":" + r.TypeLabel(p.Raw)
			if !p.Required {
				a = "[" + a + "]"
			}
			args = append(args, a)
		}
		fmt.Fprintf(w, "%-20s lumi %-20s %-24s %s\n", o.Name, o.Aliases.CLI, "("+o.traits()+")", o.Summary)
		if len(args) > 0 {
			fmt.Fprintf(w, "%-20s   args: %s\n", "", strings.Join(args, " "))
		}
	}
}

// ListJSON is the machine form of the list: every op with its args
// schema (`$defs` included once at the top).
func (r *Registry) ListJSON() map[string]any {
	type entry struct {
		Name        string   `json:"name"`
		CLI         string   `json:"cli"`
		Summary     string   `json:"summary"`
		SummaryPT   string   `json:"summary_pt"`
		Scope       string   `json:"scope"`
		Kinds       []string `json:"kinds"`
		Read        bool     `json:"read"`
		Destructive bool     `json:"destructive"`
		Idempotent  bool     `json:"idempotent"`
		Executor    string   `json:"executor"`
		Args        any      `json:"args"`
	}
	ops := make([]entry, 0, len(r.Ops))
	for _, o := range r.Sorted() {
		ops = append(ops, entry{o.Name, o.Aliases.CLI, o.Summary, o.SummaryPT, o.Scope, o.Kinds,
			o.Read, o.Destructive, o.Idempotent, o.Executor, o.Args})
	}
	return map[string]any{"contract": r.Contract, "version": r.Version, "$defs": r.Defs, "ops": ops}
}

// WriteOpHelp prints one op: summary, verbs, arguments (as sugar flags)
// and the shared shapes it uses.
func (r *Registry) WriteOpHelp(w io.Writer, o *Op) {
	fmt.Fprintf(w, "%s (v%d) — %s\n  %s\n\n", o.Name, o.Version, o.Summary, o.SummaryPT)
	target := "<book>/<note> | --book B <note>"
	switch o.Scope {
	case "multi":
		target = "[--book B]"
	case "vault":
		target = "[--book B]"
	}
	fmt.Fprintf(w, "Usage:\n  lumi %s %s [flags]\n  lumi op %s %s --args '<json>' [--dry-run] [--json]\n\n", o.Aliases.CLI, target, o.Name, target)
	fmt.Fprintf(w, "  scope: %s   kinds: %s   caps: %s   %s\n\n", o.Scope, strings.Join(o.Kinds, ","), strings.Join(o.Caps, ","), o.traits())
	props := r.Properties(o)
	if len(props) > 0 {
		fmt.Fprintln(w, "Arguments (--args keys, or one flag each; JSON values for objects/arrays/numbers):")
		for _, p := range props {
			req := ""
			if p.Required {
				req = " (required)"
			}
			desc := ""
			if m, ok := p.Raw.(map[string]any); ok {
				if d, ok := m["description"].(string); ok {
					desc = "  " + d
				}
			}
			fmt.Fprintf(w, "  %-18s %s%s%s\n", Flag(p.Name), r.TypeLabel(p.Raw), req, desc)
		}
		fmt.Fprintln(w)
	}
	// shared shapes this op references
	seen := map[string]bool{}
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case map[string]any:
			if ref, ok := t["$ref"].(string); ok {
				name := ref[strings.LastIndex(ref, "/")+1:]
				if !seen[name] {
					seen[name] = true
					walk(r.Defs[name])
				}
			}
			for _, v := range t {
				walk(v)
			}
		case []any:
			for _, v := range t {
				walk(v)
			}
		}
	}
	walk(o.Args)
	if len(seen) > 0 {
		names := make([]string, 0, len(seen))
		for n := range seen {
			names = append(names, n)
		}
		sort.Strings(names)
		fmt.Fprintln(w, "Shapes ($defs):")
		for _, n := range names {
			b, _ := json.Marshal(r.Defs[n])
			fmt.Fprintf(w, "  %s = %s\n", n, b)
		}
		fmt.Fprintln(w)
	}
}
