package module_test

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/module"
)

func TestHtmlToMarkdown(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, html, want string
	}{
		{"headings", "<h1>One</h1><h3>Three <em>x</em></h3>", "# One\n\n### Three *x*"},
		{"paragraphs and whitespace", "<p>a\n   b</p>\n<p>c<br>d</p>", "a b\n\nc\nd"},
		{"emphasis", "<p><strong>bold </strong>and <i>it</i>, <del>gone</del></p>", "**bold** and *it*, ~~gone~~"},
		{"links and images", `<a href="https://x.test">x</a> <a href="a b.md">y</a> <img src="p.png" alt="P">`,
			"[x](https://x.test) [y](<a b.md>) ![P](p.png)"},
		{"nested list", "<ul><li>a<ul><li>b</li></ul></li><li>c</li></ul>", "- a\n  - b\n- c"},
		{"ordered list", `<ol start="3"><li>a</li><li><p>b</p><p>c</p></li></ol>`, "3. a\n4. b\n\n   c"},
		{"inline code", "<p><code>a*b</code> <code>`x`</code></p>", "`a*b` `` `x` ``"},
		{"code block", "<pre><code class=\"language-go\">a := 1\n\n\tb()\n</code></pre>",
			"```go\na := 1\n\n\tb()\n```"},
		{"table", "<table><thead><tr><th>A</th><th>B</th></tr></thead><tbody><tr><td>1|2</td></tr></tbody></table>",
			"| A | B |\n| --- | --- |\n| 1\\|2 |  |"},
		{"blockquote", "<blockquote><p>a</p><p>b</p></blockquote>", "> a\n>\n> b"},
		{"rule", "<p>a</p><hr><p>b</p>", "a\n\n---\n\nb"},
		{"text that looks like Markdown", "<p># a *b* [c]</p><p>1. d</p>", "\\# a \\*b\\* \\[c\\]\n\n1\\. d"},
		{"scripts and comments dropped", "<style>p{}</style><!-- c --><script>x()</script><p>a</p>", "a"},
		{"paragraphs inside an inline wrapper", "<b><p>a</p><p>b</p></b>", "a\n\nb"},
		{"stray content in a list", "<ul><div>a</div><li>b</li></ul>", "a\n- b"},
		{"plain text", "just text", "just text"},
		{"empty", "", ""},
		{"blocks inside a link stay apart", `<a href="u"><div>a</div><div>b</div></a>`, "[a  b](u)"},
		{"tildes and entities escaped", "<p>~~~</p><p>&amp;copy; &amp; co</p>", "\\~\\~\\~\n\n\\&copy; & co"},
		{"heading ending in a hash", "<h1>C #</h1>", "# C \\#"},
		{"blank lines inside emphasis", "<em>a<br><br>b</em>", "*a\nb*"},
		{"spaced blank lines inside emphasis", "<em>a<br>\n<br>b</em>", "*a\nb*"},
		{"leading pipe in a cell escaped once", "<table><tr><th>|a</th></tr></table>", "| \\|a |\n| --- |"},
		{"pipe line outside a table", "<p>|a|</p>", "\\|a|"},
		{"list directly under an ordered list", "<ol><li>a</li><ul><li>b</li></ul></ol>", "1. a\n   - b"},
		{"too deep to parse", strings.Repeat("<div>", 600), strings.Repeat("<div>", 600)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, module.HtmlToMarkdown(tt.html)); diff != "" {
				t.Errorf("HtmlToMarkdown(%q) (-want +got):\n%s", tt.html, diff)
			}
		})
	}
}
