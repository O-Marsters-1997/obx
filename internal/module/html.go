package module

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var (
	spaces     = regexp.MustCompile(`[ \t\r\n\f]+`)
	backticks  = regexp.MustCompile("`+")
	listMarker = regexp.MustCompile(`^(- |\d+\. )`)
	numbered   = regexp.MustCompile(`^(\d+)([.)])( |$)`)
	leading    = regexp.MustCompile(`^[#>+=|-]`)
	entity     = regexp.MustCompile(`&(#?\w+;)`)
	blankLines = regexp.MustCompile(`\n[ \n]*\n`)
	escaper    = strings.NewReplacer(`\`, `\\`, "`", "\\`", `*`, `\*`, `_`, `\_`, `~`, `\~`,
		`[`, `\[`, `]`, `\]`, `<`, `\<`)
	cellPipes = strings.NewReplacer(`\\`, `\\`, `\|`, `\|`, `|`, `\|`)
)

func HtmlToMarkdown(source string) string {
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return source
	}
	return strings.Join(blocks(doc), "\n\n")
}

func blocks(n *html.Node) []string {
	var out []string
	var run strings.Builder
	flush := func() {
		if text := paragraph(run.String()); text != "" {
			out = append(out, text)
		}
		run.Reset()
	}
	for c := range n.ChildNodes() {
		if !isBlock(c) {
			run.WriteString(inline(c))
			continue
		}
		flush()
		out = append(out, block(c)...)
	}
	flush()
	return out
}

func isBlock(n *html.Node) bool {
	switch n.DataAtom {
	case atom.Address, atom.Article, atom.Aside, atom.Blockquote, atom.Body, atom.Caption, atom.Dd, atom.Details,
		atom.Div, atom.Dl, atom.Dt, atom.Figcaption, atom.Figure, atom.Footer, atom.H1, atom.H2, atom.H3, atom.H4,
		atom.H5, atom.H6, atom.Header, atom.Hr, atom.Html, atom.Li, atom.Main, atom.Nav, atom.Ol, atom.P, atom.Pre,
		atom.Section, atom.Summary, atom.Table, atom.Ul:
		return true
	case atom.A:
		return false
	default:
		return slices.ContainsFunc(slices.Collect(n.ChildNodes()), isBlock)
	}
}

func block(n *html.Node) []string {
	var text string
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		if title := strings.Join(strings.Fields(children(n)), " "); title != "" {
			if body, ok := strings.CutSuffix(title, "#"); ok {
				title = body + `\#`
			}
			text = strings.Repeat("#", int(n.Data[1]-'0')) + " " + title
		}
	case atom.Ul, atom.Ol:
		text = list(n)
	case atom.Li:
		text = item("- ", n)
	case atom.Blockquote:
		if inner := strings.Join(blocks(n), "\n\n"); inner != "" {
			text = strings.ReplaceAll("> "+strings.ReplaceAll(inner, "\n", "\n> "), "> \n", ">\n")
		}
	case atom.Pre:
		text = fence(n)
	case atom.Hr:
		text = "---"
	case atom.Table:
		return table(n)
	default:
		return blocks(n)
	}
	if text == "" {
		return nil
	}
	return []string{text}
}

func list(n *html.Node) string {
	number, err := strconv.Atoi(attr(n, "start"))
	if err != nil {
		number = 1
	}
	var items []string
	marker := "- "
	for c := range n.ChildNodes() {
		switch c.DataAtom {
		case atom.Li:
			if n.DataAtom == atom.Ol {
				marker = strconv.Itoa(number) + ". "
				number++
			}
			items = append(items, item(marker, c))
		case atom.Ul, atom.Ol:
			pad := strings.Repeat(" ", len(marker))
			items = append(items, pad+indent(pad, list(c)))
		default:
			if text := paragraph(inline(c)); text != "" {
				items = append(items, text)
			}
		}
	}
	return strings.Join(items, "\n")
}

func item(marker string, n *html.Node) string {
	var body strings.Builder
	for i, part := range blocks(n) {
		if i > 0 {
			body.WriteString("\n")
			if !listMarker.MatchString(part) {
				body.WriteString("\n")
			}
		}
		body.WriteString(part)
	}
	return strings.TrimRight(marker+indent(strings.Repeat(" ", len(marker)), body.String()), " ")
}

func indent(pad, text string) string {
	lines := strings.Split(text, "\n")
	for i := 1; i < len(lines); i++ {
		if lines[i] != "" {
			lines[i] = pad + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func fence(n *html.Node) string {
	language := ""
	for _, node := range []*html.Node{n, n.FirstChild} {
		if node == nil {
			continue
		}
		for class := range strings.FieldsSeq(attr(node, "class")) {
			if name, ok := strings.CutPrefix(class, "language-"); ok {
				language = name
			}
		}
	}
	code := strings.TrimSuffix(raw(n), "\n")
	marks := ticks(code, 3)
	return marks + language + "\n" + code + "\n" + marks
}

func ticks(code string, least int) string {
	for _, run := range backticks.FindAllString(code, -1) {
		least = max(least, len(run)+1)
	}
	return strings.Repeat("`", least)
}

func table(n *html.Node) []string {
	var out []string
	var rows [][]string
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		for c := range node.ChildNodes() {
			switch c.DataAtom {
			case atom.Caption:
				out = append(out, blocks(c)...)
			case atom.Tr:
				var row []string
				for cell := range c.ChildNodes() {
					if cell.DataAtom == atom.Td || cell.DataAtom == atom.Th {
						text := strings.Join(strings.Fields(strings.Join(blocks(cell), " ")), " ")
						row = append(row, cellPipes.Replace(text))
					}
				}
				rows = append(rows, row)
			default:
				walk(c)
			}
		}
	}
	walk(n)

	width := 0
	for _, row := range rows {
		width = max(width, len(row))
	}
	if width == 0 {
		return out
	}
	line := func(row []string) string {
		return "| " + strings.Join(append(row, make([]string, width-len(row))...), " | ") + " |"
	}
	lines := []string{line(rows[0]), line(slices.Repeat([]string{"---"}, width))}
	for _, row := range rows[1:] {
		lines = append(lines, line(row))
	}
	return append(out, strings.Join(lines, "\n"))
}

func paragraph(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		line = numbered.ReplaceAllString(strings.Trim(line, " "), `$1\$2$3`)
		lines[i] = leading.ReplaceAllString(line, `\$0`)
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func children(n *html.Node) string {
	var b strings.Builder
	for c := range n.ChildNodes() {
		b.WriteString(inline(c))
	}
	return b.String()
}

func inline(n *html.Node) string {
	switch n.Type {
	case html.TextNode:
		return entity.ReplaceAllString(escaper.Replace(spaces.ReplaceAllString(n.Data, " ")), `\&$1`)
	case html.CommentNode, html.DoctypeNode:
		return ""
	default:
	}
	switch n.DataAtom {
	case atom.Head, atom.Script, atom.Style, atom.Template, atom.Noscript, atom.Iframe, atom.Svg:
		return ""
	case atom.Br:
		return "\n"
	case atom.Em, atom.I:
		return wrap(children(n), "*", "*")
	case atom.Strong, atom.B:
		return wrap(children(n), "**", "**")
	case atom.Del, atom.S, atom.Strike:
		return wrap(children(n), "~~", "~~")
	case atom.Code:
		return codeSpan(strings.ReplaceAll(raw(n), "\n", " "))
	case atom.A:
		if href := attr(n, "href"); href != "" {
			return wrap(children(n), "[", "]("+destination(href)+")")
		}
	case atom.Img:
		if src := attr(n, "src"); src != "" {
			return "![" + escaper.Replace(attr(n, "alt")) + "](" + destination(src) + ")"
		}
	default:
	}
	if isBlock(n) {
		return " " + children(n) + " "
	}
	return children(n)
}

func wrap(text, opening, closing string) string {
	inner := strings.Trim(text, " \n")
	if inner == "" {
		return text
	}
	before, after, _ := strings.Cut(text, inner)
	return before + opening + blankLines.ReplaceAllString(inner, "\n") + closing + after
}

func codeSpan(code string) string {
	if code == "" {
		return ""
	}
	marks := ticks(code, 1)
	if strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") {
		code = " " + code + " "
	}
	return marks + code + marks
}

func destination(url string) string {
	if strings.ContainsAny(url, " ()<>\n") {
		return "<" + strings.NewReplacer("<", "%3C", ">", "%3E", "\n", "").Replace(url) + ">"
	}
	return url
}

func raw(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	if n.DataAtom == atom.Br {
		return "\n"
	}
	var b strings.Builder
	for c := range n.ChildNodes() {
		b.WriteString(raw(c))
	}
	return b.String()
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
