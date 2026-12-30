package note

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type syntax int

const (
	wikilink syntax = iota
	markdownLink
	angleLink
	singleQuotedWikilink
	doubleQuotedWikilink
)

type span struct{ start, end int }

type Link struct {
	Path   string
	syntax syntax
	at     span
	whole  span
}

func (l Link) encode(p string) string {
	switch l.syntax {
	case markdownLink:
		return markdownEscaper.Replace(p)
	case singleQuotedWikilink:
		return strings.ReplaceAll(p, "'", "''")
	case doubleQuotedWikilink:
		return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p)
	default:
		return p
	}
}

func EncodeDestination(path, subpath string) string {
	encoded := strings.ReplaceAll(markdownEscaper.Replace(subpath), "%23", "#")
	return markdownEscaper.Replace(path) + encoded
}

type Note struct {
	Raw   string
	Links []Link
	Tags  []string
	Cache obsidian.CachedMetadata
	Err   error

	front frontmatter
}

var (
	wikilinkPattern = regexp.MustCompile(`!?\[\[([^\[\]|\n]+)(?:\|([^\]\n]*))?\]\]`)
	linkTailPattern = regexp.MustCompile(`\]\((<[^<>\n]*>|[^\s()<>]*(?:\([^\s()<>]*\)[^\s()<>]*)*)(?:[ \t]+(?:"[^"\n]*"|'[^'\n]*'))?\)`)
	tagPattern      = regexp.MustCompile(`(?:^|\s)(#[\p{L}\p{M}\p{N}\p{So}\x{200d}_/-]+)`)
	schemePattern   = regexp.MustCompile(`^(?:[a-zA-Z][a-zA-Z0-9+.-]*:|//)`)
	markdownEscaper = strings.NewReplacer(
		"%", "%25", " ", "%20", "(", "%28", ")", "%29", "<", "%3C", ">", "%3E", "#", "%23",
	)
)

func Parse(raw string) *Note {
	n := &Note{Raw: raw}
	n.front, n.Err = parseFrontmatter(raw)
	if n.Err == nil {
		n.addFrontmatter()
	}
	n.addBody()
	return n
}

func (n *Note) addFrontmatter() {
	if !n.front.present {
		return
	}
	n.Cache.Frontmatter = n.front.values
	pos := position(n.Raw, n.front.whole)
	n.Cache.FrontmatterPosition = &pos
	n.Tags = FrontmatterTags(n.front.values)
	for _, v := range n.front.links() {
		l, ref := wikilinkAt(v.match, v.text)
		l.syntax, l.at, l.whole = v.locate(n.Raw, l.at)
		n.Links = append(n.Links, l)
		n.Cache.FrontmatterLinks = append(n.Cache.FrontmatterLinks, obsidian.FrontmatterLinkCache{Reference: ref, Key: v.key})
	}
}

func (n *Note) addBody() {
	masked := []byte(n.Raw)
	blank(masked, span{0, n.front.whole.end})
	n.addHeadingsAndMaskCode(masked)

	for _, m := range wikilinkPattern.FindAllSubmatchIndex(masked, -1) {
		l, ref := wikilinkAt(m, n.Raw)
		n.addLink(l, ref)
		blank(masked, l.whole)
	}
	var links []span
	for _, m := range linkTailPattern.FindAllSubmatchIndex(masked, -1) {
		open := openingBracket(masked, m[0])
		if open < 0 {
			continue
		}
		whole := span{open, m[1]}
		links = append(links, whole)
		l, dest, ok := n.markdownLinkAt(span{m[2], m[3]}, whole)
		if !ok {
			continue
		}
		label := strings.TrimPrefix(n.Raw[open:m[0]], "!")[1:]
		n.addLink(l, obsidian.Reference{Link: dest, Original: n.Raw[whole.start:whole.end], DisplayText: &label})
	}
	for _, l := range links {
		blank(masked, l)
	}
	for _, m := range tagPattern.FindAllSubmatchIndex(masked, -1) {
		tag := n.Raw[m[2]:m[3]]
		if !strings.ContainsFunc(tag[1:], func(r rune) bool { return !unicode.IsNumber(r) }) {
			continue
		}
		n.Tags = append(n.Tags, tag[1:])
		n.Cache.Tags = append(n.Cache.Tags, obsidian.TagCache{CacheItem: n.item(span{m[2], m[3]}), Tag: tag})
	}
}

func (n *Note) addHeadingsAndMaskCode(masked []byte) {
	base := n.front.whole.end
	body := []byte(n.Raw[base:])
	doc := goldmark.DefaultParser().Parse(text.NewReader(body))
	mask := func(s text.Segment) { blank(masked, span{base + s.Start, base + s.Stop}) }
	maskLines := func(lines *text.Segments) {
		for i := range lines.Len() {
			mask(lines.At(i))
		}
	}
	for node := range descendants(doc) {
		switch node := node.(type) {
		case *ast.FencedCodeBlock:
			maskLines(node.Lines())
		case *ast.CodeBlock:
			maskLines(node.Lines())
		case *ast.CodeSpan:
			for c := node.FirstChild(); c != nil; c = c.NextSibling() {
				if t, ok := c.(*ast.Text); ok {
					mask(t.Segment)
				}
			}
		case *ast.Heading:
			if node.Lines().Len() == 0 {
				continue
			}
			first, last := node.Lines().At(0), node.Lines().At(node.Lines().Len()-1)
			start := base + first.Start
			lineStart := strings.LastIndexByte(n.Raw[:start], '\n') + 1
			at := span{lineStart, base + last.Stop}
			n.Cache.Headings = append(n.Cache.Headings, obsidian.HeadingCache{
				CacheItem: n.item(at),
				Heading:   strings.TrimSpace(n.Raw[start : base+last.Stop]),
				Level:     node.Level,
			})
		}
	}
}

func wikilinkAt(m []int, in string) (Link, obsidian.Reference) {
	target := strings.TrimSuffix(in[m[2]:m[3]], `\`)
	pathPart, _, _ := strings.Cut(target, "#")
	trimmed := strings.TrimSpace(pathPart)
	start := m[2] + strings.Index(pathPart, trimmed)
	ref := obsidian.Reference{Link: strings.TrimSpace(target), Original: in[m[0]:m[1]]}
	if m[4] >= 0 {
		display := in[m[4]:m[5]]
		ref.DisplayText = &display
	}
	return Link{
		Path:  trimmed,
		at:    span{start, start + len(trimmed)},
		whole: span{m[0], m[1]},
	}, ref
}

func (n *Note) markdownLinkAt(dest, whole span) (Link, string, bool) {
	l := Link{syntax: markdownLink, whole: whole}
	raw := n.Raw[dest.start:dest.end]
	if strings.HasPrefix(raw, "<") {
		l.syntax = angleLink
		dest = span{dest.start + 1, dest.end - 1}
		raw = n.Raw[dest.start:dest.end]
	}
	if raw == "" || schemePattern.MatchString(raw) {
		return Link{}, "", false
	}
	pathPart, _, _ := strings.Cut(raw, "#")
	l.at = span{dest.start, dest.start + len(pathPart)}
	l.Path = unescape(pathPart)
	return l, unescape(raw), true
}

func (n *Note) addLink(l Link, ref obsidian.Reference) {
	n.Links = append(n.Links, l)
	cached := obsidian.ReferenceCache{Reference: ref, CacheItem: n.item(l.whole)}
	if n.Raw[l.whole.start] == '!' {
		n.Cache.Embeds = append(n.Cache.Embeds, obsidian.EmbedCache{ReferenceCache: cached})
		return
	}
	n.Cache.Links = append(n.Cache.Links, obsidian.LinkCache{ReferenceCache: cached})
}

func (n *Note) item(s span) obsidian.CacheItem {
	return obsidian.CacheItem{Position: position(n.Raw, s)}
}

func position(raw string, s span) obsidian.Pos {
	return obsidian.Pos{Start: loc(raw, s.start), End: loc(raw, s.end)}
}

func loc(raw string, offset int) obsidian.Loc {
	before := raw[:offset]
	lineStart := strings.LastIndexByte(before, '\n') + 1
	return obsidian.Loc{
		Line:   strings.Count(before, "\n"),
		Col:    utf16Len(before[lineStart:]),
		Offset: utf16Len(before),
	}
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func blank(b []byte, s span) {
	for i := s.start; i < s.end; i++ {
		if b[i] != '\n' && b[i] != '\r' {
			b[i] = ' '
		}
	}
}

func openingBracket(b []byte, closing int) int {
	depth := 1
	for i := closing - 1; i >= 0; i-- {
		if i > 0 && b[i-1] == '\\' {
			continue
		}
		switch b[i] {
		case ']':
			depth++
		case '[':
			depth--
		case '\n':
			if i > 0 && b[i-1] == '\n' {
				return -1
			}
		}
		if depth == 0 {
			if i > 0 && b[i-1] == '!' {
				return i - 1
			}
			return i
		}
	}
	return -1
}

func unescape(s string) string {
	if out, err := url.PathUnescape(s); err == nil {
		return out
	}
	return s
}

func descendants(root ast.Node) func(yield func(ast.Node) bool) {
	return func(yield func(ast.Node) bool) {
		_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
			if entering && !yield(n) {
				return ast.WalkStop, nil
			}
			return ast.WalkContinue, nil
		})
	}
}
