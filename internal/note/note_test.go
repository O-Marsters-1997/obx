package note_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func TestParse(t *testing.T) {
	t.Run("positions count UTF-16 units", func(t *testing.T) {
		got := note.Parse("é\n😀é [[x]]").Cache.Links[0].Position.Start
		if diff := cmp.Diff(obsidian.Loc{Line: 1, Col: 4, Offset: 6}, got); diff != "" {
			t.Errorf("position (-want +got):\n%s", diff)
		}
	})
	t.Run("links and tags in code are ignored", func(t *testing.T) {
		got := note.Parse("``[[a]] ` #a``\n\n~~~\n[[b]] #b\n~~~\n\n    [[c]] #c\n\n[x](https://e.com#d) #123 [[real]] #tag/sub\n")
		if len(got.Links) != 1 || got.Links[0].Path != "real" {
			t.Errorf("links = %v, want only real", got.Links)
		}
		if diff := cmp.Diff([]string{"tag/sub"}, got.Tags); diff != "" {
			t.Errorf("tags (-want +got):\n%s", diff)
		}
	})
	t.Run("invalid frontmatter still yields body links", func(t *testing.T) {
		got := note.Parse("---\nx: [\n---\n[[A]]")
		if got.Err == nil {
			t.Error("Err = nil, want a parse error")
		}
		if len(got.Links) != 1 || got.Links[0].Path != "A" {
			t.Errorf("links = %v, want only A", got.Links)
		}
	})
}
