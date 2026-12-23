// Package settings is the TUI's port of the lumi-spec settings reference
// (spec/go/settings, docs/SPEC-SETTINGS.md §4, §5.2, §6): validation,
// legacy migration, the byte-exact settings.yaml writer/reader and scope
// precedence. registry.yaml here is a vendored copy of
// spec/settings/registry.yaml (drift test: registry_test.go); update both
// together with `cp ../spec/settings/registry.yaml settings/`.
package settings

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/vinizap/lumi/tui-client/internal/yamlrest"
	"gopkg.in/yaml.v3"
)

// Row is one registry row (the fields the S1 contract needs).
type Row struct {
	ID        string                    `yaml:"id"`
	Section   string                    `yaml:"section"`
	Platforms []string                  `yaml:"platforms"`
	Label     map[string]string         `yaml:"label"`
	Help      map[string]string         `yaml:"help"`
	Type      string                    `yaml:"type"`
	Default   any                       `yaml:"default"`
	Values    any                       `yaml:"values"`
	Scopes    []string                  `yaml:"scopes"`
	Legacy    map[string]string         `yaml:"legacy"`
	LegacyMap map[string]map[string]any `yaml:"legacy_map"`
	Hidden    bool                      `yaml:"hidden"` // a feature gate: never listed or searched
}

// Registry is the parsed registry.yaml.
type Registry struct {
	Version  int
	Sections []string
	Rows     []*Row
	ByID     map[string]*Row
}

//go:embed registry.yaml
var embedded []byte

var (
	regOnce sync.Once
	reg     *Registry
)

// Default is the vendored registry.
func Default() *Registry {
	regOnce.Do(func() {
		r, err := ParseRegistry(embedded)
		if err != nil {
			panic("settings: embedded registry: " + err.Error())
		}
		reg = r
	})
	return reg
}

// LoadRegistry reads a registry.yaml file.
func LoadRegistry(path string) (*Registry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseRegistry(raw)
}

// ParseRegistry parses registry.yaml bytes.
func ParseRegistry(raw []byte) (*Registry, error) {
	var doc struct {
		Version  int      `yaml:"version"`
		Sections []string `yaml:"sections"`
		Settings []*Row   `yaml:"settings"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	r := &Registry{Version: doc.Version, Sections: doc.Sections, Rows: doc.Settings, ByID: map[string]*Row{}}
	for _, row := range r.Rows {
		row.Default = Norm(row.Default)
		if vs, ok := row.Values.([]any); ok {
			for i := range vs {
				vs[i] = Norm(vs[i])
			}
		}
		for _, m := range row.LegacyMap {
			for k, v := range m {
				m[k] = Norm(v)
			}
		}
		r.ByID[row.ID] = row
	}
	return r, nil
}

// HasScope reports whether the row lists the scope.
func (r *Row) HasScope(s string) bool {
	for _, x := range r.Scopes {
		if x == s {
			return true
		}
	}
	return false
}

// Norm normalises decoded JSON/YAML values: every number is a float64,
// lists are []any and maps are map[string]any.
func Norm(v any) any {
	switch x := v.(type) {
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	case []any:
		out := make([]any, len(x))
		for i := range x {
			out[i] = Norm(x[i])
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			out[k] = Norm(e)
		}
		return out
	}
	return v
}

func isScalar(v any) bool {
	switch v.(type) {
	case bool, float64, string:
		return true
	}
	return false
}

func validString(s string) bool {
	for _, c := range s {
		if (c < 0x20 && c != '\n' && c != '\t') || c == 0x7f {
			return false
		}
	}
	return true
}

// Valid is the §3.4 check: type, enum membership and min/max (step is a UI
// concern and is not enforced). v must be Norm'ed.
func (r *Row) Valid(v any) bool {
	switch r.Type {
	case "bool":
		_, ok := v.(bool)
		return ok
	case "string":
		s, ok := v.(string)
		return ok && validString(s)
	case "int", "float":
		f, ok := v.(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
			return false
		}
		if r.Type == "int" && f != math.Trunc(f) {
			return false
		}
		if rg, ok := r.Values.(map[string]any); ok {
			if mn, ok := Norm(rg["min"]).(float64); ok && f < mn {
				return false
			}
			if mx, ok := Norm(rg["max"]).(float64); ok && f > mx {
				return false
			}
		}
		return true
	case "enum":
		vs, _ := r.Values.([]any)
		for _, e := range vs {
			if e == v {
				return true
			}
		}
		return false
	case "list":
		l, ok := v.([]any)
		if !ok {
			return false
		}
		for _, e := range l {
			if !isScalar(e) {
				return false
			}
			if s, ok := e.(string); ok && !validString(s) {
				return false
			}
		}
		return true
	}
	return false
}

// File is the logical content of settings.yaml (or of the web
// lumi.v2.settings object).
type File struct {
	Registry int            // 0 means 1
	Settings map[string]any // id -> value (device scope), unset ids absent
	Unknown  map[string]any
	Legacy   map[string]any // "<client>/<legacy key>" -> verbatim value
	Extra    string         // YAML of the file's other keys, written back as it is
}

// Diag is a §5.2 rule 4 conflict.
type Diag struct {
	ID     string `json:"id"`
	Winner string `json:"winner"` // "legacy" | "settings"
}

func cloneMap(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

var clientOf = map[string]string{"tui-config": "tui", "apple-yaml": "apple", "web-localstorage": "web"}

// Migrate applies §5.2 rules 1, 2 and 4 for one legacy store. For tui-config
// and apple-yaml, legacy holds the decoded flat file (scalars and lists).
// For web-localstorage it holds raw localStorage strings by storage key.
// existing is the current new-store content or nil; legacyNewer says the
// legacy file's mtime is newer (rule 4). Legacy keys without a registry
// row are never copied (they may be credentials).
func Migrate(reg *Registry, store string, legacy map[string]any, existing *File, legacyNewer bool) (File, []Diag) {
	client := clientOf[store]
	out := File{Registry: 1, Settings: map[string]any{}, Unknown: map[string]any{}, Legacy: map[string]any{}}
	if existing != nil {
		if existing.Registry > 1 {
			out.Registry = existing.Registry
		}
		out.Settings = cloneMap(existing.Settings)
		out.Unknown = cloneMap(existing.Unknown)
		out.Legacy = cloneMap(existing.Legacy)
		out.Extra = existing.Extra
	}
	diags := []Diag{}
	parsed := map[string]any{}  // web: storage key -> parsed JSON
	badBox := map[string]bool{} // web: storage key unparseable
	for _, row := range reg.Rows {
		key, ok := row.Legacy[client]
		if !ok || !row.HasScope("device") {
			continue
		}
		lkey := client + "/" + key
		var val any
		if client == "web" {
			box, field, hasField := strings.Cut(key, "#")
			raw, present := legacy[box]
			if !present {
				continue
			}
			bkey := client + "/" + box
			if badBox[box] {
				continue
			}
			p, done := parsed[box]
			if !done {
				s, _ := raw.(string)
				var dec any
				if err := json.Unmarshal([]byte(s), &dec); err != nil {
					badBox[box] = true
					out.Legacy[bkey] = s
					continue
				}
				p = Norm(dec)
				parsed[box] = p
			}
			if hasField {
				obj, isObj := p.(map[string]any)
				if !isObj {
					badBox[box] = true
					out.Legacy[bkey] = raw
					continue
				}
				v, has := obj[field]
				if !has {
					continue
				}
				val = v
			} else {
				val = p
			}
		} else {
			v, has := legacy[key]
			if !has {
				continue
			}
			val = Norm(v)
		}
		// legacy_map keys are strings; a scalar that JSON-parsed to a number or
		// bool (web '1') is looked up by its text.
		if s, ok := legacyMapKey(val); ok {
			if m, has := row.LegacyMap[client][s]; has {
				val = m
			}
		}
		if !row.Valid(val) {
			out.Legacy[lkey] = val
			continue
		}
		delete(out.Legacy, lkey)
		cur, has := out.Settings[row.ID]
		switch {
		case !has:
			out.Settings[row.ID] = val
		case !equal(cur, val):
			if legacyNewer {
				out.Settings[row.ID] = val
				diags = append(diags, Diag{row.ID, "legacy"})
			} else {
				diags = append(diags, Diag{row.ID, "settings"})
			}
		}
	}
	sort.Slice(diags, func(i, j int) bool { return diags[i].ID < diags[j].ID })
	return out, diags
}

func legacyMapKey(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case bool, int, int64, float64:
		return fmt.Sprint(x), true
	}
	return "", false
}

// Equal compares two normalised values.
func Equal(a, b any) bool { return equal(a, b) }

func equal(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

// ---- settings.yaml (§6) ----

const header = "# ~/.config/lumi/settings.yaml — lumi device settings. Format: SPEC-SETTINGS §6.\n"

var plainRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._/#-]*$`)

var reserved = map[string]bool{"true": true, "false": true, "null": true, "yes": true, "no": true, "on": true, "off": true, "y": true, "n": true}

func fmtNum(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func quote(s string) (string, error) {
	if !validString(s) {
		return "", fmt.Errorf("control character in string")
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`, nil
}

func scalar(s string) (string, error) {
	if plainRe.MatchString(s) && !reserved[strings.ToLower(s)] {
		return s, nil
	}
	return quote(s)
}

// canon turns anything that is not a scalar or a list of scalars into a
// one-line JSON string (sorted keys), so the writer stays total.
func canon(v any) any {
	if isScalar(v) {
		return v
	}
	if l, ok := v.([]any); ok {
		all := true
		for _, e := range l {
			all = all && isScalar(e)
		}
		if all {
			return v
		}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.Encode(v)
	return strings.TrimSuffix(buf.String(), "\n")
}

func writeValue(b *strings.Builder, key string, v any) error {
	k, err := scalar(key)
	if err != nil {
		return err
	}
	one := func(x any) (string, error) {
		switch t := x.(type) {
		case bool:
			return strconv.FormatBool(t), nil
		case float64:
			return fmtNum(t), nil
		case string:
			return scalar(t)
		}
		return "null", nil
	}
	v = canon(v)
	if l, ok := v.([]any); ok {
		if len(l) == 0 {
			b.WriteString("  " + k + ": []\n")
			return nil
		}
		b.WriteString("  " + k + ":\n")
		for _, e := range l {
			s, err := one(e)
			if err != nil {
				return err
			}
			b.WriteString("    - " + s + "\n")
		}
		return nil
	}
	s, err := one(v)
	if err != nil {
		return err
	}
	b.WriteString("  " + k + ": " + s + "\n")
	return nil
}

func sortedKeys(m map[string]any) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Elided reports whether the writer omits id=v: v equals the default and no
// higher scope can override the device value.
func Elided(row *Row, v any) bool {
	return equal(v, row.Default) && !row.HasScope("account") && !row.HasScope("book")
}

// Serialize writes the canonical settings.yaml (§6).
func Serialize(reg *Registry, f File) (string, error) {
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("version: 1\n")
	rv := f.Registry
	if rv < 1 {
		rv = 1
	}
	fmt.Fprintf(&b, "registry: %d\n", rv)
	var keep []string
	for _, id := range sortedKeys(f.Settings) {
		row := reg.ByID[id]
		if row == nil || !row.HasScope("device") || !row.Valid(f.Settings[id]) {
			return "", fmt.Errorf("%s: not a valid device setting", id)
		}
		if !Elided(row, f.Settings[id]) {
			keep = append(keep, id)
		}
	}
	if len(keep) == 0 {
		b.WriteString("settings: {}\n")
	} else {
		b.WriteString("settings:\n")
		for _, id := range keep {
			if err := writeValue(&b, id, f.Settings[id]); err != nil {
				return "", err
			}
		}
	}
	for _, sec := range []struct {
		name string
		m    map[string]any
	}{{"unknown", f.Unknown}, {"legacy", f.Legacy}} {
		if len(sec.m) == 0 {
			continue
		}
		b.WriteString(sec.name + ":\n")
		for _, k := range sortedKeys(sec.m) {
			if err := writeValue(&b, k, sec.m[k]); err != nil {
				return "", err
			}
		}
	}
	yamlrest.Write(&b, f.Extra, "")
	return b.String(), nil
}

// Parse reads a settings.yaml. A file that does not parse, is not a map or
// has a version other than 1 is an error (the caller leaves it untouched and
// uses defaults). Ids the registry does not know, and known ids
// whose value is invalid here, move to Unknown (preserved, never applied);
// an Unknown id that is known and valid is promoted to Settings. The keys of
// the file other than the five below go to Extra.
func Parse(reg *Registry, text string) (File, error) {
	var doc struct {
		Version  int            `yaml:"version"`
		Registry int            `yaml:"registry"`
		Settings map[string]any `yaml:"settings"`
		Unknown  map[string]any `yaml:"unknown"`
		Legacy   map[string]any `yaml:"legacy"`
	}
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return File{}, err
	}
	if doc.Version != 1 {
		return File{}, fmt.Errorf("unsupported version %d", doc.Version)
	}
	f := File{Registry: doc.Registry, Settings: map[string]any{}, Unknown: Norm(orEmpty(doc.Unknown)).(map[string]any), Legacy: Norm(orEmpty(doc.Legacy)).(map[string]any)}
	if f.Registry < 1 {
		f.Registry = 1
	}
	root, err := yamlrest.Root([]byte(text))
	if err != nil {
		return File{}, err
	}
	if f.Extra, err = yamlrest.Rest(root, "version", "registry", "settings", "unknown", "legacy"); err != nil {
		return File{}, err
	}
	ok := func(row *Row, v any) bool { return row != nil && row.HasScope("device") && row.Valid(v) }
	for id, v := range doc.Settings {
		v = Norm(v)
		if ok(reg.ByID[id], v) {
			f.Settings[id] = v
		} else if _, dup := f.Unknown[id]; !dup {
			// unknown to this client, or invalid here (maybe valid for a
			// newer registry): keep it verbatim, never interpret it
			f.Unknown[id] = v
		}
	}
	// an id this client now understands is promoted out of unknown
	for id, v := range f.Unknown {
		if _, set := f.Settings[id]; !set && ok(reg.ByID[id], v) {
			f.Settings[id] = v
			delete(f.Unknown, id)
		}
	}
	return f, nil
}

func orEmpty(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

// ---- precedence (§4) ----

// Source of a resolved value.
const (
	SrcBook    = "book"
	SrcAccount = "account"
	SrcDevice  = "device"
	SrcDefault = "default"
)

// Shadow is a lower-scope value that a higher scope overrides.
type Shadow struct {
	Source string `json:"source"`
	Value  any    `json:"value"`
}

// Resolved is the precedence result.
type Resolved struct {
	Value      any     `json:"value"`
	Source     string  `json:"source"`
	Overridden *Shadow `json:"overridden"`
}

// Resolve applies book > account > device > default. A scope value counts
// only when the row lists that scope and the value is valid (§3.4, §4).
// Overridden is the nearest lower scope holding a different valid value.
func Resolve(row *Row, device, account, book map[string]any) Resolved {
	type layer struct {
		src string
		m   map[string]any
	}
	var winner *Resolved
	for _, l := range []layer{{SrcBook, book}, {SrcAccount, account}, {SrcDevice, device}} {
		v, has := l.m[row.ID]
		if !has || !row.HasScope(l.src) {
			continue
		}
		v = Norm(v)
		if !row.Valid(v) {
			continue
		}
		if winner == nil {
			winner = &Resolved{Value: v, Source: l.src}
			continue
		}
		if winner.Overridden == nil && !equal(v, winner.Value) {
			winner.Overridden = &Shadow{Source: l.src, Value: v}
		}
	}
	if winner == nil {
		return Resolved{Value: row.Default, Source: SrcDefault}
	}
	return *winner
}
