// Package canvas reads and writes Obsidian's .canvas files.
package canvas

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Canvas is the content of a .canvas file.
type Canvas struct {
	Nodes []Node
	Edges []Edge
	Extra map[string]json.RawMessage
}

// NodeType says which of the type-specific fields of a Node apply.
type NodeType string

// The node types Obsidian has.
const (
	NodeFile  NodeType = "file"
	NodeText  NodeType = "text"
	NodeLink  NodeType = "link"
	NodeGroup NodeType = "group"
)

// Node holds Obsidian's four node types; only the fields for its Type are set.
type Node struct {
	ID                  string
	Type                NodeType
	X, Y, Width, Height float64
	Color               *string
	File, Subpath       *string
	Text                *string
	URL                 *string
	Label               *string
	Background          *string
	BackgroundStyle     *string
	Extra               map[string]json.RawMessage
}

// Edge joins two nodes.
type Edge struct {
	ID               string
	FromNode, ToNode string
	FromSide, ToSide *string
	FromEnd, ToEnd   *string
	Color, Label     *string
	Extra            map[string]json.RawMessage
}

// Parse reads the content of a .canvas file. Empty content is an empty canvas.
func Parse(data []byte) (*Canvas, error) {
	c := &Canvas{}
	if len(bytes.TrimSpace(data)) == 0 {
		return c, nil
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, fmt.Errorf("parse canvas: %w", err)
	}
	var err error
	if c.Nodes, err = parseList(obj, "nodes", parseNode); err != nil {
		return nil, fmt.Errorf("parse canvas: %w", err)
	}
	if c.Edges, err = parseList(obj, "edges", parseEdge); err != nil {
		return nil, fmt.Errorf("parse canvas: %w", err)
	}
	c.Extra = rest(obj)
	return c, nil
}

// Encode writes the canvas with one node or edge to a line, so that changing one
// changes only its line.
func (c *Canvas) Encode() ([]byte, error) {
	var members []string
	nodes, err := encodeList("nodes", c.Nodes, (*Node).fields, func(n *Node) map[string]json.RawMessage { return n.Extra })
	if err != nil {
		return nil, fmt.Errorf("encode canvas: %w", err)
	}
	edges, err := encodeList("edges", c.Edges, (*Edge).fields, func(e *Edge) map[string]json.RawMessage { return e.Extra })
	if err != nil {
		return nil, fmt.Errorf("encode canvas: %w", err)
	}
	for _, list := range []string{nodes, edges} {
		if list != "" {
			members = append(members, list)
		}
	}
	extra, err := encodeMembers(nil, c.Extra, map[string]bool{"nodes": c.Nodes != nil, "edges": c.Edges != nil})
	if err != nil {
		return nil, fmt.Errorf("encode canvas: %w", err)
	}
	members = append(members, extra...)
	if len(members) == 0 {
		return []byte("{}"), nil
	}
	return []byte("{\n\t" + strings.Join(members, ",\n\t") + "\n}"), nil
}

type field struct {
	key  string
	ptr  any
	only NodeType
}

func (n *Node) fields() []field {
	return []field{
		{key: "id", ptr: &n.ID},
		{key: "type", ptr: &n.Type},
		{key: "file", ptr: &n.File, only: NodeFile},
		{key: "subpath", ptr: &n.Subpath, only: NodeFile},
		{key: "text", ptr: &n.Text, only: NodeText},
		{key: "url", ptr: &n.URL, only: NodeLink},
		{key: "label", ptr: &n.Label, only: NodeGroup},
		{key: "background", ptr: &n.Background, only: NodeGroup},
		{key: "backgroundStyle", ptr: &n.BackgroundStyle, only: NodeGroup},
		{key: "x", ptr: &n.X},
		{key: "y", ptr: &n.Y},
		{key: "width", ptr: &n.Width},
		{key: "height", ptr: &n.Height},
		{key: "color", ptr: &n.Color},
	}
}

func (e *Edge) fields() []field {
	return []field{
		{key: "id", ptr: &e.ID},
		{key: "fromNode", ptr: &e.FromNode},
		{key: "fromSide", ptr: &e.FromSide},
		{key: "fromEnd", ptr: &e.FromEnd},
		{key: "toNode", ptr: &e.ToNode},
		{key: "toSide", ptr: &e.ToSide},
		{key: "toEnd", ptr: &e.ToEnd},
		{key: "color", ptr: &e.Color},
		{key: "label", ptr: &e.Label},
	}
}

func parseNode(obj map[string]json.RawMessage) (Node, error) {
	var n Node
	if err := decode(obj, []field{{key: "type", ptr: &n.Type}}); err != nil {
		return n, err
	}
	fields := slices.DeleteFunc(n.fields(), func(f field) bool { return f.only != "" && f.only != n.Type })
	err := decode(obj, fields)
	n.Extra = rest(obj)
	return n, err
}

func parseEdge(obj map[string]json.RawMessage) (Edge, error) {
	var e Edge
	err := decode(obj, e.fields())
	e.Extra = rest(obj)
	return e, err
}

// decode moves the fields it finds out of obj. A null stays in obj so it is written back.
func decode(obj map[string]json.RawMessage, fields []field) error {
	for _, f := range fields {
		raw, ok := obj[f.key]
		if !ok || string(raw) == "null" {
			continue
		}
		if err := json.Unmarshal(raw, f.ptr); err != nil {
			return fmt.Errorf("field %q: %w", f.key, err)
		}
		delete(obj, f.key)
	}
	return nil
}

func rest(obj map[string]json.RawMessage) map[string]json.RawMessage {
	if len(obj) == 0 {
		return nil
	}
	return obj
}

func parseList[T any](
	obj map[string]json.RawMessage, key string, parse func(map[string]json.RawMessage) (T, error),
) ([]T, error) {
	raw, ok := obj[key]
	if !ok || string(raw) == "null" {
		return nil, nil
	}
	var items []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}
	out := make([]T, len(items))
	for i, item := range items {
		var err error
		if out[i], err = parse(item); err != nil {
			return nil, fmt.Errorf("%s[%d]: %w", key, i, err)
		}
	}
	delete(obj, key)
	return out, nil
}

func encodeList[T any](
	key string, items []T, fields func(*T) []field, extra func(*T) map[string]json.RawMessage,
) (string, error) {
	if items == nil {
		return "", nil
	}
	lines := make([]string, len(items))
	for i := range items {
		members, err := encodeMembers(fields(&items[i]), extra(&items[i]), nil)
		if err != nil {
			return "", fmt.Errorf("%s[%d]: %w", key, i, err)
		}
		lines[i] = "\n\t\t{" + strings.Join(members, ",") + "}"
	}
	if len(lines) == 0 {
		return `"` + key + `":[]`, nil
	}
	return `"` + key + `":[` + strings.Join(lines, ",") + "\n\t]", nil
}

// encodeMembers writes the set fields, then the extra keys in order, as "key":value.
func encodeMembers(fields []field, extra map[string]json.RawMessage, written map[string]bool) ([]string, error) {
	if written == nil {
		written = map[string]bool{}
	}
	var members []string
	add := func(key string, value any) error {
		k, err := marshal(key)
		if err != nil {
			return err
		}
		v, err := marshal(value)
		if err != nil {
			return fmt.Errorf("field %q: %w", key, err)
		}
		if _, isExtra := value.(json.RawMessage); v == "null" && !isExtra {
			return nil
		}
		written[key] = true
		members = append(members, k+":"+v)
		return nil
	}
	for _, f := range fields {
		if err := add(f.key, f.ptr); err != nil {
			return nil, err
		}
	}
	for _, key := range slices.Sorted(maps.Keys(extra)) {
		if written[key] {
			continue
		}
		if err := add(key, extra[key]); err != nil {
			return nil, err
		}
	}
	return members, nil
}

func marshal(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}
