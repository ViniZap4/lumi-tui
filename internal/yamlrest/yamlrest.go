// Package yamlrest keeps the keys of a YAML mapping that this lumi does not
// know. The files it shares with other programs (books.yaml, accounts.yaml,
// settings.yaml) are written key by key; what a newer lumi put there goes back
// after the known keys, in the order of the file.
package yamlrest

import (
	"bytes"
	"errors"
	"strings"

	"gopkg.in/yaml.v3"
)

// Limits of what is kept: aliases are written out, and a few of them can stand
// for a tree of any size.
const (
	maxNodes = 10000
	maxDepth = 100
)

var errTooBig = errors.New("the keys this version does not know are too big to keep")

// Root is the mapping of a document; nil when it has none.
func Root(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	return follow(doc.Content[0]), nil
}

func follow(n *yaml.Node) *yaml.Node {
	for i := 0; n != nil && n.Kind == yaml.AliasNode && i < maxDepth; i++ {
		n = n.Alias
	}
	return n
}

// Child is the value of key in the mapping m, or nil.
func Child(m *yaml.Node, key string) *yaml.Node {
	if m = follow(m); m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return follow(m.Content[i+1])
		}
	}
	return nil
}

// Items are the items of the list n without the null ones, which yaml.v3
// leaves out of a slice of structs too.
func Items(n *yaml.Node) (out []*yaml.Node) {
	if n = follow(n); n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	for _, it := range n.Content {
		if it = follow(it); it != nil && it.ShortTag() != "!!null" {
			out = append(out, it)
		}
	}
	return out
}

// Rest is the YAML of the keys of the mapping m other than known, "" when
// there are none. Comments are not kept.
func Rest(m *yaml.Node, known ...string) (string, error) {
	if m = follow(m); m == nil || m.Kind != yaml.MappingNode {
		return "", nil
	}
	c := copier{left: maxNodes, seen: map[string]bool{}}
	for _, k := range known {
		c.seen[k] = true
	}
	out := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	if err := c.pairs(out, m, 0); err != nil {
		return "", err
	}
	if len(out.Content) == 0 {
		return "", nil
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(out); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	// never into a file that could not be read again
	if back, err := Root(b.Bytes()); err != nil {
		return "", err
	} else if back == nil || len(back.Content) != len(out.Content) {
		return "", errors.New("the keys this version does not know cannot be written back")
	}
	return b.String(), nil
}

// Write appends rest, each line after indent.
func Write(b *strings.Builder, rest, indent string) {
	if rest == "" {
		return
	}
	for _, line := range strings.Split(strings.TrimSuffix(rest, "\n"), "\n") {
		if line != "" {
			b.WriteString(indent + line)
		}
		b.WriteByte('\n')
	}
}

type copier struct {
	left int
	seen map[string]bool
}

// pairs copies the pairs of m that are not seen yet, then those of its merge
// keys (`<<`), which count less.
func (c *copier) pairs(out, m *yaml.Node, depth int) error {
	if depth > maxDepth {
		return errTooBig
	}
	var merged []*yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		if k.ShortTag() == "!!merge" {
			merged = append(merged, v)
			continue
		}
		if k.Kind == yaml.ScalarNode {
			if c.seen[k.Value] {
				continue
			}
			c.seen[k.Value] = true
		}
		kk, err := c.copy(k, depth)
		if err != nil {
			return err
		}
		vv, err := c.copy(v, depth)
		if err != nil {
			return err
		}
		out.Content = append(out.Content, kk, vv)
	}
	for _, v := range merged {
		from := []*yaml.Node{follow(v)}
		if from[0] != nil && from[0].Kind == yaml.SequenceNode {
			from = from[0].Content
		}
		for _, f := range from {
			if c.left--; c.left < 0 {
				return errTooBig
			}
			if f = follow(f); f == nil || f.Kind != yaml.MappingNode {
				continue
			}
			if err := c.pairs(out, f, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// copy is n with its aliases written out and no anchor.
func (c *copier) copy(n *yaml.Node, depth int) (*yaml.Node, error) {
	if c.left--; c.left < 0 || depth > maxDepth {
		return nil, errTooBig
	}
	if n.Kind == yaml.AliasNode {
		return c.copy(n.Alias, depth+1)
	}
	out := &yaml.Node{Kind: n.Kind, Style: n.Style, Tag: n.Tag, Value: n.Value}
	for _, x := range n.Content {
		y, err := c.copy(x, depth+1)
		if err != nil {
			return nil, err
		}
		out.Content = append(out.Content, y)
	}
	return out, nil
}
