package opsreg

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViniZap4/lumi-spec/go/ops"
)

// TestRegistryMatchesSpecCheckout is the drift test: inside the umbrella
// checkout (tui-client next to spec/), the embedded copy must equal
// spec/ops/registry.json byte for byte. Standalone clones skip it.
func TestRegistryMatchesSpecCheckout(t *testing.T) {
	p := filepath.Join(specDir(), "ops", "registry.json")
	want, err := os.ReadFile(p)
	if err != nil {
		t.Skipf("no umbrella spec checkout (%v)", err)
	}
	if !bytes.Equal(want, Raw()) {
		t.Fatalf("internal/opsreg/registry.json drifted from %s: copy it and bump the go/ops require", p)
	}
}

// TestRegistryMatchesPlanners: every planner op of the registry has a Go
// planner in the go/ops version go.mod requires (and nothing extra), so
// the embedded registry and the required module are the same release.
func TestRegistryMatchesPlanners(t *testing.T) {
	r := Load()
	single, multi := ops.Planners()
	have := map[string]bool{}
	for _, n := range single {
		have[n] = true
	}
	for _, n := range multi {
		have[n] = true
	}
	for _, o := range r.Ops {
		if o.Executor == "server" {
			if have[o.Name] {
				t.Errorf("%s is a server op but has a planner", o.Name)
			}
			continue
		}
		if !have[o.Name] {
			t.Errorf("%s has no go/ops planner", o.Name)
		}
		if (o.Scope == "multi" || o.Scope == "vault") != ops.IsMulti(o.Name) {
			t.Errorf("%s scope %s disagrees with go/ops", o.Name, o.Scope)
		}
		delete(have, o.Name)
	}
	for n := range have {
		t.Errorf("go/ops plans %s, which is not in the registry", n)
	}
	if r.Contract != "lumi-ops/1" {
		t.Fatalf("contract %q", r.Contract)
	}
}

func TestByCLILongestPrefix(t *testing.T) {
	r := Load()
	cases := map[string]string{
		"board":              "board.read",
		"board create":       "board.create",
		"card move x":        "card.move",
		"outline":            "note.outline",
		"outline add":        "outline.add",
		"canvas node add":    "canvas.node.add",
		"read":               "note.read",
		"append":             "note.append",
		"search foo":         "search",
		"task toggle":        "task.toggle",
		"canvas read":        "canvas.read",
		"meta set":           "note.meta.set",
		"sprint status":      "sprint.status",
		"project list":       "project.list",
		"canvas edge remove": "canvas.edge.remove",
	}
	for in, want := range cases {
		o, _ := r.ByCLI(strings.Fields(in))
		if o == nil || o.Name != want {
			t.Errorf("%q → %v, want %s", in, o, want)
		}
	}
	if o, _ := r.ByCLI([]string{"card"}); o != nil {
		t.Errorf("bare 'card' matched %s", o.Name)
	}
}

func TestValidate(t *testing.T) {
	r := Load()
	mv, _ := r.Op("card.move")
	ok := map[string]any{"card": map[string]any{"lane": "A", "h": "3f9a12c0", "i": 2}, "to_lane": "Feito"}
	if err := r.Validate(mv, ok); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]any{
		{},
		{"card": map[string]any{"lane": "A"}},
		{"card": map[string]any{"h": "nothex!!"}},
		{"card": map[string]any{"h": "3f9a12c0"}, "extra": 1},
		{"card": map[string]any{"h": "3f9a12c0"}, "to_index": -1},
	} {
		if err := r.Validate(mv, bad); err == nil {
			t.Errorf("%v validated", bad)
		}
	}
	ca, _ := r.Op("canvas.node.add")
	if err := r.Validate(ca, map[string]any{"type": "text", "text": "oi"}); err != nil {
		t.Fatal(err)
	}
}

// TestVectorArgsValidate: every vector's args in the umbrella spec pass
// the CLI validator (it must not reject what planners accept).
func TestVectorArgsValidate(t *testing.T) {
	dir := filepath.Join(specDir(), "ops", "vectors")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		t.Skip("no umbrella spec checkout")
	}
	r := Load()
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, "vector.schema.json") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Vectors []struct {
				Name   string          `json:"name"`
				Op     string          `json:"op"`
				Args   json.RawMessage `json:"args"`
				Kind   string          `json:"kind"`
				Expect struct {
					Error *struct {
						Code string `json:"code"`
					} `json:"error"`
				} `json:"expect"`
			} `json:"vectors"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, v := range doc.Vectors {
			if v.Kind == "concurrent" || v.Op == "" {
				continue
			}
			if e := v.Expect.Error; e != nil && (e.Code == "invalid_args" || e.Code == "immutable_key") {
				continue // bad args on purpose: the CLI rejects them earlier (exit 2 either way)
			}
			o, ok := r.Op(v.Op)
			if !ok {
				t.Errorf("%s: unknown op %s", v.Name, v.Op)
				continue
			}
			var args any = map[string]any{}
			if len(v.Args) > 0 {
				_ = json.Unmarshal(v.Args, &args)
			}
			if err := r.Validate(o, args); err != nil {
				t.Errorf("%s (%s): %v", v.Name, v.Op, err)
			}
			n++
		}
	}
	if n < 100 {
		t.Fatalf("only %d vectors checked", n)
	}
}

func TestHelpGenerated(t *testing.T) {
	r := Load()
	var b bytes.Buffer
	r.WriteList(&b)
	for _, o := range r.Ops {
		if !strings.Contains(b.String(), o.Name) || !strings.Contains(b.String(), "lumi "+o.Aliases.CLI) {
			t.Errorf("list misses %s", o.Name)
		}
	}
	b.Reset()
	mv, _ := r.Op("card.move")
	r.WriteOpHelp(&b, mv)
	for _, want := range []string{"--card", "cardAddr", "--to-lane", "laneRef", "lumi card move"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("help misses %q:\n%s", want, b.String())
		}
	}
}

// specDir is the lumi-spec checkout: $LUMI_SPEC_DIR, else the umbrella's
// spec/ next to tui-client.
func specDir() string {
	if d := os.Getenv("LUMI_SPEC_DIR"); d != "" {
		return d
	}
	return filepath.Join("..", "..", "..", "spec")
}
