package booklink

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"gopkg.in/yaml.v3"
)

// settingsShape is the subset of `<book>/.lumi/book.yaml` that
// `PATCH /api/vaults/:vault/settings` accepts, key by key (the server
// decodes strictly, so one unknown key would refuse the whole patch).
// A nil map value means "scalar or list of scalars, pass as is"; a list of
// objects uses the same map for each element. `issues.seq` is left out:
// the server owns the key high-water mark and refuses it in a patch.
var settingsShape = map[string]map[string]any{
	"timezone":       nil,
	"daily":          {"folder": nil, "format": nil, "template": nil},
	"templates":      {"folder": nil},
	"rules":          {"folder": nil, "template": nil, "name": nil, "kind": nil, "promote_target": nil},
	"task_statuses":  {"symbol": nil, "name": nil, "type": nil, "next": nil, "icon": nil, "tone": nil},
	"projects":       {"model": nil, "overview": nil, "folders": map[string]any{"projects": nil, "issues": nil, "cycles": nil, "releases": nil}},
	"issues":         {"prefix": nil, "flow_policy": nil, "trail": nil, "follow": nil},
	"issue_statuses": {"id": nil, "name": nil, "category": nil, "default": nil, "icon": nil, "tone": nil, "step": nil, "to": nil},
	"issue_types":    {"id": nil, "name": nil, "level": nil, "default": nil, "icon": nil, "tone": nil},
	"comments":       {"heading": nil},
	"explorer":       {"folders": map[string]any{"path": nil, "tone": nil, "icon": nil, "inherit": nil}},
}

// SettingsPatch reads the folder's `.lumi/book.yaml` and returns the body
// for `PATCH /api/vaults/:vault/settings` plus the top-level keys it
// carries, so linking a local book to a new vault takes its settings along
// (templates, folder rules, task statuses, projects, issue registries,
// folder styles; LUMI-248). Keys the server does not take (`issues.seq`,
// `issues.labels`, anything unknown) are dropped. A missing file returns
// (nil, nil, nil); a file that does not parse is an error.
func SettingsPatch(root string) (map[string]any, []string, error) {
	b, err := os.ReadFile(filepath.Join(root, ".lumi", "book.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, nil, fmt.Errorf(".lumi/book.yaml: %w", err)
	}
	out := map[string]any{}
	for key, shape := range settingsShape {
		v, ok := doc[key]
		if !ok || v == nil {
			continue
		}
		if shape == nil {
			out[key] = v
			continue
		}
		if f := filterShape(v, shape); f != nil {
			out[key] = f
		}
	}
	if len(out) == 0 {
		return nil, nil, nil
	}
	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return out, keys, nil
}

// filterShape keeps the keys of v that shape names (recursively). v is an
// object or a list of objects; anything else does not fit and is dropped.
func filterShape(v any, shape map[string]any) any {
	switch x := v.(type) {
	case map[string]any:
		o := map[string]any{}
		for k, sub := range shape {
			val, ok := x[k]
			if !ok {
				continue
			}
			if m, nested := sub.(map[string]any); nested && val != nil {
				if f := filterShape(val, m); f != nil {
					o[k] = f
				}
				continue
			}
			o[k] = val
		}
		if len(o) == 0 {
			return nil
		}
		return o
	case []any:
		l := make([]any, 0, len(x))
		for _, e := range x {
			if f := filterShape(e, shape); f != nil {
				l = append(l, f)
			}
		}
		return l
	}
	return nil
}
