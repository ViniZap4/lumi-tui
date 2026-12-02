// Package opsreg is the TUI/CLI's copy of the lumi-ops/1 registry
// (lumi-spec ops/registry.json, SPEC-OPS §3). The CLI verbs, `lumi op
// --list`, `lumi help op <name>` and the argument validation that runs
// before any network call are generated from it, never hand-written.
//
// registry.json is a byte copy of spec/ops/registry.json; the drift test
// fails when the umbrella checkout's spec moves on without this copy.
package opsreg

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

//go:embed registry.json
var registryJSON []byte

// Raw returns the embedded registry bytes.
func Raw() []byte { return registryJSON }

// Aliases are the generated surface names of an op.
type Aliases struct {
	MCP string `json:"mcp"`
	CLI string `json:"cli"`
	Ex  string `json:"ex"`
}

// Op is one registry entry.
type Op struct {
	Name        string         `json:"name"`
	Version     int            `json:"version"`
	Summary     string         `json:"summary"`
	SummaryPT   string         `json:"summary_pt"`
	Caps        []string       `json:"caps"`
	Read        bool           `json:"read"`
	Destructive bool           `json:"destructive"`
	Idempotent  bool           `json:"idempotent"`
	Kinds       []string       `json:"kinds"`
	Scope       string         `json:"scope"`
	Executor    string         `json:"executor"`
	Aliases     Aliases        `json:"aliases"`
	Args        map[string]any `json:"args"`
}

// Registry is the parsed registry.
type Registry struct {
	Contract string         `json:"contract"`
	Version  string         `json:"version"`
	Defs     map[string]any `json:"$defs"`
	Ops      []Op           `json:"ops"`

	root   map[string]any
	byName map[string]*Op
}

var (
	once sync.Once
	reg  *Registry
)

// Load parses the embedded registry (once).
func Load() *Registry {
	once.Do(func() {
		r, err := Parse(registryJSON)
		if err != nil {
			panic("opsreg: embedded registry: " + err.Error())
		}
		reg = r
	})
	return reg
}

// Parse reads a registry document.
func Parse(data []byte) (*Registry, error) {
	r := &Registry{}
	if err := json.Unmarshal(data, r); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &r.root); err != nil {
		return nil, err
	}
	r.byName = map[string]*Op{}
	for i := range r.Ops {
		r.byName[r.Ops[i].Name] = &r.Ops[i]
	}
	return r, nil
}

// Op returns the op named name.
func (r *Registry) Op(name string) (*Op, bool) {
	o, ok := r.byName[name]
	return o, ok
}

// Sorted returns the ops sorted by name.
func (r *Registry) Sorted() []*Op {
	out := make([]*Op, 0, len(r.Ops))
	for i := range r.Ops {
		out = append(out, &r.Ops[i])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ByCLI finds the op whose `aliases.cli` is the longest prefix of words
// (`card move …` → card.move; `board …` → board.read; `board create …` →
// board.create). n is how many words the alias used.
func (r *Registry) ByCLI(words []string) (op *Op, n int) {
	for i := range r.Ops {
		a := strings.Fields(r.Ops[i].Aliases.CLI)
		if len(a) == 0 || len(a) > len(words) || len(a) <= n {
			continue
		}
		match := true
		for k := range a {
			if a[k] != words[k] {
				match = false
				break
			}
		}
		if match {
			op, n = &r.Ops[i], len(a)
		}
	}
	return op, n
}

// IsCLIWord reports whether w starts some op's CLI alias.
func (r *Registry) IsCLIWord(w string) bool {
	for i := range r.Ops {
		if f := strings.Fields(r.Ops[i].Aliases.CLI); len(f) > 0 && f[0] == w {
			return true
		}
	}
	return false
}

// Resolve follows a local `$ref` (`#/$defs/x`) once; other schemas are
// returned as they are.
func (r *Registry) Resolve(s any) any {
	for i := 0; i < 8; i++ {
		m, ok := s.(map[string]any)
		if !ok {
			return s
		}
		ref, ok := m["$ref"].(string)
		if !ok {
			return s
		}
		t, err := r.resolveRef(ref)
		if err != nil {
			return s
		}
		s = t
	}
	return s
}

func (r *Registry) resolveRef(ref string) (any, error) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, fmt.Errorf("only local refs: %s", ref)
	}
	var cur any = r.root
	for _, part := range strings.Split(ref[2:], "/") {
		part = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("bad ref %s", ref)
		}
		if cur, ok = m[part]; !ok {
			return nil, fmt.Errorf("missing ref %s", ref)
		}
	}
	return cur, nil
}

// Property is one top-level argument of an op.
type Property struct {
	Name     string
	Schema   any // resolved
	Raw      any // as written (may be a $ref)
	Required bool
}

// Properties lists an op's top-level arguments in a stable order
// (required first, then by name).
func (r *Registry) Properties(o *Op) []Property {
	s, _ := r.Resolve(o.Args).(map[string]any)
	props, _ := s["properties"].(map[string]any)
	req := map[string]bool{}
	if rq, ok := s["required"].([]any); ok {
		for _, x := range rq {
			if k, ok := x.(string); ok {
				req[k] = true
			}
		}
	}
	out := make([]Property, 0, len(props))
	for k, v := range props {
		out = append(out, Property{Name: k, Schema: r.Resolve(v), Raw: v, Required: req[k]})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Required != out[j].Required {
			return out[i].Required
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Property returns one argument of o.
func (r *Registry) Property(o *Op, name string) (Property, bool) {
	for _, p := range r.Properties(o) {
		if p.Name == name {
			return p, true
		}
	}
	return Property{}, false
}

// IsStringSchema reports whether a resolved schema only takes strings.
func IsStringSchema(s any) bool {
	m, ok := s.(map[string]any)
	if !ok {
		return false
	}
	if t, _ := m["type"].(string); t == "string" {
		return true
	}
	if en, ok := m["enum"].([]any); ok && len(en) > 0 {
		for _, e := range en {
			if _, ok := e.(string); !ok {
				return false
			}
		}
		return true
	}
	return false
}

// Validate checks args against op's schema (SPEC-OPS §3: before any
// network call; exit 2 on failure).
func (r *Registry) Validate(o *Op, args any) error {
	v := &validator{r: r}
	return v.validate(o.Args, normalize(args), "args")
}

// ValidateValue checks one value against a (sub)schema.
func (r *Registry) ValidateValue(schema, x any) error {
	v := &validator{r: r}
	return v.validate(schema, normalize(x), "value")
}

// normalize round-trips x through JSON so numbers are float64 and maps
// are map[string]any, like a decoded request.
func normalize(x any) any {
	b, err := json.Marshal(x)
	if err != nil {
		return x
	}
	var out any
	if json.Unmarshal(b, &out) != nil {
		return x
	}
	return out
}
