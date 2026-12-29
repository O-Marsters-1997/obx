package links_test

import (
	"slices"
	"testing"

	"github.com/O-Marsters-1997/obx/internal/links"
)

func TestResolver_Resolve(t *testing.T) {
	r := links.NewResolver(slices.Values([]string{"a/One.md", "a/Dup.md", "b/Dup.md", "b/pic.png", "v1.2.md", "c/Case.md", "d/case.md"}))
	tests := []struct {
		name, link, source, want string
		reason                   links.Reason
	}{
		{"unique name", "One", "b/Dup.md", "a/One.md", links.Resolved},
		{"ignores case", "one", "b/Dup.md", "a/One.md", links.Resolved},
		{"exact case wins", "case", "a/One.md", "d/case.md", links.Resolved},
		{"path from root", "a/Dup", "b/Dup.md", "a/Dup.md", links.Resolved},
		{"ambiguous", "Dup", "a/One.md", "", links.Ambiguous},
		{"relative", "../b/Dup.md", "a/One.md", "b/Dup.md", links.Resolved},
		{"attachment", "pic.png", "a/One.md", "b/pic.png", links.Resolved},
		{"dot in name", "v1.2", "a/One.md", "v1.2.md", links.Resolved},
		{"same note", "", "a/One.md", "a/One.md", links.Resolved},
		{"missing", "Nope", "a/One.md", "", links.Missing},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, reason := r.Resolve(tt.link, tt.source)
			if got != tt.want || reason != tt.reason {
				t.Errorf("Resolve(%q, %q) = %q, %q, want %q, %q", tt.link, tt.source, got, reason, tt.want, tt.reason)
			}
		})
	}
}
