package module_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/module"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func at(line int) obsidian.CacheItem {
	return obsidian.CacheItem{Position: obsidian.Pos{Start: obsidian.Loc{Line: line}, End: obsidian.Loc{Line: line, Col: 5}}}
}

func TestResolveSubpath(t *testing.T) {
	t.Parallel()
	alpha := obsidian.HeadingCache{CacheItem: at(0), Heading: "Alpha", Level: 1}
	first := obsidian.HeadingCache{CacheItem: at(1), Heading: "First: part", Level: 2}
	other := obsidian.HeadingCache{CacheItem: at(2), Heading: "Other", Level: 2}
	deep := obsidian.HeadingCache{CacheItem: at(3), Heading: "Deep", Level: 3}
	second := obsidian.HeadingCache{CacheItem: at(4), Heading: "Second", Level: 2}
	beta := obsidian.HeadingCache{CacheItem: at(5), Heading: "Beta", Level: 1}
	para := obsidian.BlockCache{CacheItem: at(6), Id: "para"}
	item := obsidian.BlockCache{CacheItem: at(7), Id: "item"}
	itemID := "item"
	list := obsidian.ListItemCache{CacheItem: at(8), Id: &itemID}
	note := obsidian.FootnoteCache{CacheItem: at(9), Id: "1"}
	cache := &obsidian.CachedMetadata{
		Headings:  []obsidian.HeadingCache{alpha, first, other, deep, second, beta},
		Blocks:    map[string]obsidian.BlockCache{"para": para, "item": item},
		ListItems: []obsidian.ListItemCache{list},
		Footnotes: []obsidian.FootnoteCache{note},
	}

	heading := func(current obsidian.HeadingCache, next *obsidian.HeadingCache) *module.Subpath {
		out := &module.Subpath{Type: module.SubpathHeading, Start: current.Position.Start, Current: &current, Next: next}
		if next != nil {
			out.End = &next.Position.Start
		}
		return out
	}

	tests := []struct {
		name, subpath string
		want          *module.Subpath
	}{
		{"heading", "#First part", heading(first, &other)},
		{"heading ignores case", "#alpha", heading(alpha, &beta)},
		{"last heading", "#Beta", heading(beta, nil)},
		{"nested heading", "#Alpha#Deep", heading(deep, &second)},
		{"nested past a sibling", "#Alpha#Second", heading(second, &beta)},
		{"block", "#^para", &module.Subpath{
			Type: module.SubpathBlock, Start: para.Position.Start, End: &para.Position.End, Block: &para,
		}},
		{"list item block", "#^ITEM", &module.Subpath{
			Type: module.SubpathBlock, Start: list.Position.Start, End: &list.Position.End, Block: &item, List: &list,
		}},
		{"footnote", "#[^1]", &module.Subpath{
			Type: module.SubpathFootnote, Start: note.Position.Start, End: &note.Position.End, Footnote: &note,
		}},
		{"no heading", "#Missing", nil},
		{"child of another heading", "#Beta#Deep", nil},
		{"no block", "#^nope", nil},
		{"no footnote", "#[^2]", nil},
		{"empty", "", nil},
		{"hash only", "#", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, module.ResolveSubpath(cache, tt.subpath)); diff != "" {
				t.Errorf("ResolveSubpath(%q) (-want +got):\n%s", tt.subpath, diff)
			}
		})
	}

	t.Run("no cache", func(t *testing.T) {
		t.Parallel()
		if got := module.ResolveSubpath(nil, "#Alpha"); got != nil {
			t.Errorf("ResolveSubpath(nil) = %v, want nil", got)
		}
	})
}
