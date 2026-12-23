package filesystem

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// frontmatterKeyOrder puts lumi's own keys first, in the order lumi
// writes them; every other key follows sorted (the server hands
// frontmatter over as a JSON object, so the file's own order is gone).
var frontmatterKeyOrder = []string{"id", "title", "created_at", "updated_at", "tags"}

// RenderFrontmatter turns a server note's frontmatter object (the
// `frontmatter` field of GET .../content, JSON-decoded) into the YAML
// lines between the `---` fences, so a mirrored file carries the same
// keys as the server's (`kanban-plugin`, `lumi-view`, `publish`,
// dates...). id is written when the object has none: the mirror finds
// notes by their frontmatter id.
//
// Timestamps come back plain (`created_at: 2026-02-16T11:00:00-03:00`,
// a midnight-UTC value as a date `2026-12-10`), the way the server's
// YAML parser read them; every other string is quoted only when YAML
// would read it as something else.
func RenderFrontmatter(fm map[string]any, id string) ([]byte, error) {
	if fm == nil {
		fm = map[string]any{}
	}
	if _, ok := fm["id"]; !ok && id != "" {
		cp := make(map[string]any, len(fm)+1)
		for k, v := range fm {
			cp[k] = v
		}
		cp["id"] = id
		fm = cp
	}
	root := mappingNode(fm, true)
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, fmt.Errorf("encode frontmatter: %w", err)
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// MissingFromRow is the title and dates of a note's list row that fm, its
// header on the server, does not have.
func MissingFromRow(fm map[string]any, title, createdAt, updatedAt string) map[string]any {
	out := map[string]any{}
	add := func(k, v string) {
		if _, ok := fm[k]; !ok && v != "" {
			out[k] = v
		}
	}
	add("title", title)
	for k, v := range map[string]string{"created_at": createdAt, "updated_at": updatedAt} {
		if _, err := time.Parse(time.RFC3339, v); err == nil {
			add(k, v)
		}
	}
	return out
}

// WithRow is RenderFrontmatter of fm with the title and dates it lacks taken
// from the note's list row.
func WithRow(fm map[string]any, id, title, createdAt, updatedAt string) ([]byte, error) {
	full := MissingFromRow(fm, title, createdAt, updatedAt)
	maps.Copy(full, fm)
	return RenderFrontmatter(full, id)
}

func mappingNode(m map[string]any, top bool) *yaml.Node {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	rank := func(k string) int {
		if top {
			for i, o := range frontmatterKeyOrder {
				if o == k {
					return i
				}
			}
		}
		return len(frontmatterKeyOrder)
	}
	sort.Slice(keys, func(i, j int) bool {
		ri, rj := rank(keys[i]), rank(keys[j])
		if ri != rj {
			return ri < rj
		}
		return keys[i] < keys[j]
	})
	n := &yaml.Node{Kind: yaml.MappingNode}
	for _, k := range keys {
		n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, valueNode(m[k]))
	}
	return n
}

func valueNode(v any) *yaml.Node {
	switch t := v.(type) {
	case map[string]any:
		return mappingNode(t, false)
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode}
		for _, e := range t {
			n.Content = append(n.Content, valueNode(e))
		}
		return n
	case []string:
		n := &yaml.Node{Kind: yaml.SequenceNode}
		for _, e := range t {
			n.Content = append(n.Content, valueNode(e))
		}
		return n
	case string:
		if ts, err := time.Parse(time.RFC3339Nano, t); err == nil {
			if ts.Location() == time.UTC && ts.Equal(ts.Truncate(24*time.Hour)) && strings.HasSuffix(t, "T00:00:00Z") {
				return &yaml.Node{Kind: yaml.ScalarNode, Value: ts.Format("2006-01-02")}
			}
			return &yaml.Node{Kind: yaml.ScalarNode, Value: t}
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: t}
	case float64:
		if t == float64(int64(t)) {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.FormatInt(int64(t), 10)}
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: strconv.FormatFloat(t, 'g', -1, 64)}
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	default:
		n := &yaml.Node{}
		if err := n.Encode(t); err != nil {
			return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: fmt.Sprint(t)}
		}
		return n
	}
}

// MarkdownBytes is a note file: the frontmatter lines (as RenderFrontmatter
// returns them) between `---` fences, a blank line, then the body with
// its own end, or a newline when it has none. An empty fm gives the bare body.
func MarkdownBytes(fm []byte, body string) []byte {
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	if len(fm) == 0 {
		return []byte(plainText(body))
	}
	var buf bytes.Buffer
	buf.WriteString("---\n")
	buf.Write(bytes.TrimRight(fm, "\n"))
	buf.WriteString("\n---\n\n")
	buf.WriteString(body)
	return buf.Bytes()
}

// WriteIfChanged writes data to path atomically unless the file already
// holds exactly data (a mirror pass that changes nothing must not bump
// mtimes, or Obsidian / iCloud / Syncthing see churn). Reports whether
// it wrote.
func WriteIfChanged(path string, data []byte) (bool, error) {
	perm := os.FileMode(0o644)
	if cur, err := os.ReadFile(path); err == nil {
		if bytes.Equal(cur, data) {
			return false, nil
		}
		if info, err := os.Stat(path); err == nil {
			perm = info.Mode().Perm()
		}
	}
	return true, atomicWriteFile(path, data, perm)
}
