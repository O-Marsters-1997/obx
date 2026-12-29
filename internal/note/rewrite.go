package note

import (
	"fmt"
	"slices"
	"strings"
)

type Edit struct {
	Link    Link
	NewPath string
}

type Change struct {
	Line          int
	Before, After string
}

func (n *Note) Rewrite(edits []Edit) (string, []Change, error) {
	edits = slices.SortedFunc(slices.Values(edits), func(a, b Edit) int { return a.Link.at.start - b.Link.at.start })
	var b strings.Builder
	changes := make([]Change, 0, len(edits))
	last := 0
	for _, e := range edits {
		at, whole := e.Link.at, e.Link.whole
		if at.start < 0 {
			return "", nil, fmt.Errorf("cannot rewrite the frontmatter link to %s", e.Link.Path)
		}
		text := e.Link.encode(e.NewPath)
		b.WriteString(n.Raw[last:at.start])
		b.WriteString(text)
		last = at.end
		changes = append(changes, Change{
			Line:   strings.Count(n.Raw[:whole.start], "\n") + 1,
			Before: n.Raw[whole.start:whole.end],
			After:  n.Raw[whole.start:at.start] + text + n.Raw[at.end:whole.end],
		})
	}
	b.WriteString(n.Raw[last:])
	return b.String(), changes, nil
}
