package vault

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/O-Marsters-1997/obx/api"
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

type link struct {
	path   string
	syntax syntax
	at     span
	whole  span
}

func (l link) encode(p string) string {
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

type note struct {
	raw   string
	front frontmatter
	links []link
	tags  []string
	cache api.CachedMetadata
	err   error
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

func parseNote(raw string) *note {
	n := &note{raw: raw}
	n.front, n.err = parseFrontmatter(raw)
	if n.err == nil {
		n.addFrontmatter()
	}
	n.addBody()
	return n
}

func (n *note) addFrontmatter() {
	if !n.front.present {
		return
	}
	n.cache.Frontmatter = n.front.values
	pos := position(n.raw, n.front.whole)
	n.cache.FrontmatterPosition = &pos
	n.tags = n.front.tags()
	for _, v := range n.front.links() {
		l, ref := wikilinkAt(v.match, v.text)
		l.syntax, l.at, l.whole = v.locate(n.raw, l.at)
		n.links = append(n.links, l)
		n.cache.FrontmatterLinks = append(n.cache.FrontmatterLinks, api.FrontmatterLinkCache{Reference: ref, Key: v.key})
	}
}

func (n *note) addBody() {
	masked := []byte(n.raw)
	blank(masked, span{0, n.front.whole.end})
	n.addHeadingsAndMaskCode(masked)

	for _, m := range wikilinkPattern.FindAllSubmatchIndex(masked, -1) {
		l, ref := wikilinkAt(m, n.raw)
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
		label := strings.TrimPrefix(n.raw[open:m[0]], "!")[1:]
		n.addLink(l, api.Reference{Link: dest, Original: n.raw[whole.start:whole.end], DisplayText: &label})
	}
	for _, l := range links {
		blank(masked, l)
	}
	for _, m := range tagPattern.FindAllSubmatchIndex(masked, -1) {
		tag := n.raw[m[2]:m[3]]
		if !strings.ContainsFunc(tag[1:], func(r rune) bool { return !unicode.IsNumber(r) }) {
			continue
		}
		n.tags = append(n.tags, tag[1:])
		n.cache.Tags = append(n.cache.Tags, api.TagCache{CacheItem: n.item(span{m[2], m[3]}), Tag: tag})
	}
}

func (n *note) addHeadingsAndMaskCode(masked []byte) {
	base := n.front.whole.end
	body := []byte(n.raw[base:])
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
			lineStart := strings.LastIndexByte(n.raw[:start], '\n') + 1
			at := span{lineStart, base + last.Stop}
			n.cache.Headings = append(n.cache.Headings, api.HeadingCache{
				CacheItem: n.item(at),
				Heading:   strings.TrimSpace(n.raw[start : base+last.Stop]),
				Level:     node.Level,
			})
		}
	}
}

func wikilinkAt(m []int, in string) (link, api.Reference) {
	target := strings.TrimSuffix(in[m[2]:m[3]], `\`)
	pathPart, _, _ := strings.Cut(target, "#")
	trimmed := strings.TrimSpace(pathPart)
	start := m[2] + strings.Index(pathPart, trimmed)
	ref := api.Reference{Link: strings.TrimSpace(target), Original: in[m[0]:m[1]]}
	if m[4] >= 0 {
		display := in[m[4]:m[5]]
		ref.DisplayText = &display
	}
	return link{
		path:  trimmed,
		at:    span{start, start + len(trimmed)},
		whole: span{m[0], m[1]},
	}, ref
}

func (n *note) markdownLinkAt(dest, whole span) (link, string, bool) {
	l := link{syntax: markdownLink, whole: whole}
	raw := n.raw[dest.start:dest.end]
	if strings.HasPrefix(raw, "<") {
		l.syntax = angleLink
		dest = span{dest.start + 1, dest.end - 1}
		raw = n.raw[dest.start:dest.end]
	}
	if raw == "" || schemePattern.MatchString(raw) {
		return link{}, "", false
	}
	pathPart, _, _ := strings.Cut(raw, "#")
	l.at = span{dest.start, dest.start + len(pathPart)}
	l.path = unescape(pathPart)
	return l, unescape(raw), true
}

func (n *note) addLink(l link, ref api.Reference) {
	n.links = append(n.links, l)
	cached := api.ReferenceCache{Reference: ref, CacheItem: n.item(l.whole)}
	if n.raw[l.whole.start] == '!' {
		n.cache.Embeds = append(n.cache.Embeds, api.EmbedCache{ReferenceCache: cached})
		return
	}
	n.cache.Links = append(n.cache.Links, api.LinkCache{ReferenceCache: cached})
}

func (n *note) item(s span) api.CacheItem {
	return api.CacheItem{Position: position(n.raw, s)}
}

func position(raw string, s span) api.Pos {
	return api.Pos{Start: loc(raw, s.start), End: loc(raw, s.end)}
}

func loc(raw string, offset int) api.Loc {
	before := raw[:offset]
	lineStart := strings.LastIndexByte(before, '\n') + 1
	return api.Loc{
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
