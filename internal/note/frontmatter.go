package note

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type frontmatter struct {
	present bool
	whole   span
	yaml    span
	root    *yaml.Node
	values  obsidian.FrontMatterCache
}

var (
	frontmatterOpen  = regexp.MustCompile(`\A---[ \t]*\r?\n`)
	frontmatterClose = regexp.MustCompile(`(?m)^---[ \t]*\r?(?:\n|\z)`)
	datePattern      = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:T\d{2}:\d{2}(?::\d{2})?)?$`)
)

func frontmatterSpans(raw string) (whole, yamlSpan span, ok bool) {
	open := frontmatterOpen.FindStringIndex(raw)
	if open == nil {
		return span{}, span{}, false
	}
	closing := frontmatterClose.FindStringIndex(raw[open[1]:])
	if closing == nil {
		return span{}, span{}, false
	}
	return span{0, open[1] + closing[1]}, span{open[1], open[1] + closing[0]}, true
}

func FrontmatterInfo(raw string) obsidian.FrontMatterInfo {
	whole, yamlSpan, ok := frontmatterSpans(raw)
	if !ok {
		return obsidian.FrontMatterInfo{}
	}
	return obsidian.FrontMatterInfo{
		Exists:       true,
		Frontmatter:  raw[yamlSpan.start:yamlSpan.end],
		From:         float64(loc(raw, yamlSpan.start).Offset),
		To:           float64(loc(raw, yamlSpan.end).Offset),
		ContentStart: float64(loc(raw, whole.end).Offset),
	}
}

func ParseYAML(src string) (any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	datesToStrings(&doc)
	var out any
	if err := doc.Decode(&out); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	return out, nil
}

func parseFrontmatter(raw string) (frontmatter, error) {
	whole, yamlSpan, ok := frontmatterSpans(raw)
	if !ok {
		return frontmatter{}, nil
	}
	f := frontmatter{present: true, whole: whole, yaml: yamlSpan}
	var err error
	f.root, f.values, err = decodeYAML(raw[f.yaml.start:f.yaml.end])
	return f, err
}

func decodeYAML(src string) (*yaml.Node, map[string]any, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		return nil, nil, fmt.Errorf("parse frontmatter: %w", err)
	}
	empty := &yaml.Node{Kind: yaml.MappingNode}
	if len(doc.Content) == 0 || doc.Content[0].Tag == "!!null" {
		return empty, map[string]any{}, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil, errors.New("parse frontmatter: not a list of properties")
	}
	datesToStrings(root)
	values := map[string]any{}
	if err := root.Decode(&values); err != nil {
		return nil, nil, fmt.Errorf("parse frontmatter: %w", err)
	}
	return root, values, nil
}

func datesToStrings(n *yaml.Node) {
	if n.Tag == "!!timestamp" {
		n.Tag = "!!str"
	}
	for _, c := range n.Content {
		datesToStrings(c)
	}
}

func FrontmatterTags(values map[string]any) []string {
	var out []string
	for _, key := range []string{"tags", "tag"} {
		for _, v := range items(values[key]) {
			s, ok := v.(string)
			if !ok {
				continue
			}
			for _, tag := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
				out = append(out, strings.TrimPrefix(tag, "#"))
			}
		}
	}
	return out
}

func (n *Note) PropertyValues(name string) []any {
	return items(n.front.values[name])
}

func items(v any) []any {
	switch v := v.(type) {
	case nil:
		return nil
	case []any:
		return v
	default:
		return []any{v}
	}
}

type frontLink struct {
	key   string
	text  string
	match []int
	node  *yaml.Node
	yaml  span
}

func (f frontmatter) links() []frontLink {
	var out []frontLink
	var walk func(key string, n *yaml.Node)
	walk = func(key string, n *yaml.Node) {
		switch n.Kind {
		case yaml.MappingNode:
			for i := 0; i+1 < len(n.Content); i += 2 {
				walk(joinKey(key, n.Content[i].Value), n.Content[i+1])
			}
		case yaml.SequenceNode:
			for i, c := range n.Content {
				walk(joinKey(key, strconv.Itoa(i)), c)
			}
		case yaml.ScalarNode:
			m := wikilinkPattern.FindStringSubmatchIndex(n.Value)
			if m != nil && m[0] == 0 && m[1] == len(n.Value) {
				out = append(out, frontLink{key: key, text: n.Value, match: m, node: n, yaml: f.yaml})
			}
		default:
		}
	}
	walk("", f.root)
	return out
}

func joinKey(parent, child string) string {
	if parent == "" {
		return child
	}
	return parent + "." + child
}

func (l frontLink) locate(raw string, inValue span) (syntax, span, span) {
	start := l.yaml.start + nodeOffset(raw[l.yaml.start:l.yaml.end], l.node)
	style := wikilink
	switch l.node.Style {
	case yaml.SingleQuotedStyle:
		style = singleQuotedWikilink
		start++
	case yaml.DoubleQuotedStyle:
		style = doubleQuotedWikilink
		start++
	default:
	}
	if !strings.HasPrefix(raw[min(start, len(raw)):], l.text) {
		return style, span{-1, -1}, span{-1, -1}
	}
	return style,
		span{start + inValue.start, start + inValue.end},
		span{start, start + len(l.text)}
}

func nodeOffset(src string, n *yaml.Node) int {
	offset := lineOffset(src, n.Line)
	column := 1
	for i := range src[offset:] {
		if column == n.Column {
			return offset + i
		}
		column++
	}
	return len(src)
}

func lineOffset(src string, line int) int {
	offset := 0
	for range line - 1 {
		next := strings.IndexByte(src[offset:], '\n')
		if next < 0 {
			return len(src)
		}
		offset += next + 1
	}
	return offset
}

func SetFrontmatter(raw string, fn func(any)) (string, error) {
	f, err := parseFrontmatter(raw)
	if err != nil {
		return "", err
	}
	newline := "\n"
	if strings.Contains(raw, "\r\n") {
		newline = "\r\n"
	}
	src := raw[f.yaml.start:f.yaml.end]
	root, want, err := decodeYAML(src)
	if err != nil {
		return "", err
	}
	fn(want)

	edited, err := editYAML(src, root, f.values, want, newline)
	if err != nil {
		return "", err
	}
	_, got, err := decodeYAML(edited)
	if err != nil {
		return "", fmt.Errorf("edit frontmatter: %w", err)
	}
	if same, err := sameYAML(got, want); err != nil || !same {
		return "", errors.Join(errors.New("edit frontmatter: this layout cannot be edited safely"), err)
	}
	if f.present {
		return raw[:f.yaml.start] + edited + raw[f.yaml.end:], nil
	}
	if edited == "" {
		return raw, nil
	}
	return "---" + newline + edited + "---" + newline + raw, nil
}

func editYAML(src string, root *yaml.Node, before, want map[string]any, newline string) (string, error) {
	seen := map[string]bool{}
	for i := len(root.Content) - 2; i >= 0; i -= 2 {
		key, value := root.Content[i], root.Content[i+1]
		seen[key.Value] = true
		next, keep := want[key.Value]
		if keep {
			same, err := sameYAML(before[key.Value], next)
			if err != nil {
				return "", err
			}
			if same {
				continue
			}
		}
		block := propertySpan(src, root, i)
		if !keep {
			src = src[:block.start] + src[block.end:]
			continue
		}
		if at, ok := scalarSpan(src, key, value, block); ok {
			if token, ok := scalarToken(next, value.Style); ok {
				src = src[:at.start] + token + src[at.end:]
				continue
			}
		}
		line, err := property(key.Value, next, value.LineComment, newline)
		if err != nil {
			return "", err
		}
		src = src[:block.start] + line + src[block.end:]
	}
	for _, key := range slices.Sorted(maps.Keys(want)) {
		if seen[key] {
			continue
		}
		line, err := property(key, want[key], "", newline)
		if err != nil {
			return "", err
		}
		src += line
	}
	return src, nil
}

func propertySpan(src string, root *yaml.Node, i int) span {
	start := lineOffset(src, root.Content[i].Line)
	end := len(src)
	if i+2 < len(root.Content) {
		end = lineOffset(src, root.Content[i+2].Line)
	}
	for {
		last := strings.LastIndexByte(strings.TrimSuffix(src[start:end], "\n"), '\n')
		if last < 0 {
			return span{start, end}
		}
		line := src[start+last+1 : end]
		if strings.TrimSpace(line) != "" && !strings.HasPrefix(line, "#") {
			return span{start, end}
		}
		end = start + last + 1
	}
}

func scalarSpan(src string, key, value *yaml.Node, block span) (span, bool) {
	if value.Kind != yaml.ScalarNode || value.Value == "" || value.Line != key.Line ||
		strings.Count(src[block.start:block.end], "\n") > 1 {
		return span{}, false
	}
	start := nodeOffset(src, value)
	var raw string
	switch value.Style {
	case 0:
		raw = value.Value
	case yaml.SingleQuotedStyle:
		raw = "'" + strings.ReplaceAll(value.Value, "'", "''") + "'"
	case yaml.DoubleQuotedStyle:
		raw = `"` + value.Value + `"`
	default:
		return span{}, false
	}
	if !strings.HasPrefix(src[start:], raw) {
		return span{}, false
	}
	return span{start, start + len(raw)}, true
}

func scalarToken(v any, style yaml.Style) (string, bool) {
	if s, ok := v.(string); ok && style == 0 && datePattern.MatchString(s) {
		return s, true
	}
	var n yaml.Node
	if err := n.Encode(v); err != nil || n.Kind != yaml.ScalarNode {
		return "", false
	}
	if n.Tag == "!!str" && style != 0 {
		n.Style = style
	}
	out, err := yaml.Marshal(&n)
	if err != nil {
		return "", false
	}
	token := strings.TrimSuffix(string(out), "\n")
	return token, !strings.Contains(token, "\n")
}

func property(key string, v any, comment, newline string) (string, error) {
	if token, ok := scalarToken(v, 0); ok {
		name, ok := scalarToken(key, 0)
		if !ok {
			return "", fmt.Errorf("write property %q: unsupported name", key)
		}
		if comment != "" {
			token += " " + comment
		}
		return name + ": " + token + newline, nil
	}
	out, err := yaml.Marshal(map[string]any{key: v})
	if err != nil {
		return "", fmt.Errorf("write property %q: %w", key, err)
	}
	return strings.ReplaceAll(string(out), "\n", newline), nil
}

func sameYAML(a, b any) (bool, error) {
	left, err := yaml.Marshal(a)
	if err != nil {
		return false, fmt.Errorf("encode property: %w", err)
	}
	right, err := yaml.Marshal(b)
	if err != nil {
		return false, fmt.Errorf("encode property: %w", err)
	}
	return string(left) == string(right), nil
}
