package module

import (
	"slices"
	"strings"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type SubpathType string

const (
	SubpathHeading  SubpathType = "heading"
	SubpathBlock    SubpathType = "block"
	SubpathFootnote SubpathType = "footnote"
)

// Subpath holds Obsidian's three result types; only the fields for its Type are set.
type Subpath struct {
	Type     SubpathType
	Start    obsidian.Loc
	End      *obsidian.Loc
	Current  *obsidian.HeadingCache
	Next     *obsidian.HeadingCache
	Block    *obsidian.BlockCache
	List     *obsidian.ListItemCache
	Footnote *obsidian.FootnoteCache
}

// ResolveSubpath finds the heading ("#A#B"), block ("#^id") or footnote
// ("#[^id]") that subpath names in cache, or returns nil.
func ResolveSubpath(cache *obsidian.CachedMetadata, subpath string) *Subpath {
	parts := strings.FieldsFunc(subpath, func(r rune) bool { return r == '#' })
	if cache == nil || len(parts) == 0 {
		return nil
	}
	if id, ok := strings.CutPrefix(parts[0], "[^"); ok {
		return resolveFootnote(cache, strings.TrimSuffix(id, "]"))
	}
	if id, ok := strings.CutPrefix(parts[0], "^"); ok {
		return resolveBlock(cache, id)
	}
	return resolveHeading(cache.Headings, parts)
}

func resolveFootnote(cache *obsidian.CachedMetadata, id string) *Subpath {
	i := slices.IndexFunc(cache.Footnotes, func(f obsidian.FootnoteCache) bool { return strings.EqualFold(f.Id, id) })
	if i < 0 {
		return nil
	}
	f := cache.Footnotes[i]
	return &Subpath{Type: SubpathFootnote, Start: f.Position.Start, End: &f.Position.End, Footnote: &f}
}

func resolveBlock(cache *obsidian.CachedMetadata, id string) *Subpath {
	for key, block := range cache.Blocks {
		if !strings.EqualFold(key, id) {
			continue
		}
		out := &Subpath{Type: SubpathBlock, Start: block.Position.Start, End: &block.Position.End, Block: &block}
		i := slices.IndexFunc(cache.ListItems, func(l obsidian.ListItemCache) bool {
			return l.Id != nil && strings.EqualFold(*l.Id, id)
		})
		if i >= 0 {
			item := cache.ListItems[i]
			out.List, out.Start, out.End = &item, item.Position.Start, &item.Position.End
		}
		return out
	}
	return nil
}

func resolveHeading(headings []obsidian.HeadingCache, parts []string) *Subpath {
	var matched []int
	for i, h := range headings {
		for len(matched) > 0 && h.Level <= matched[len(matched)-1] {
			matched = matched[:len(matched)-1]
		}
		if !strings.EqualFold(StripHeading(h.Heading), StripHeading(parts[len(matched)])) {
			continue
		}
		matched = append(matched, h.Level)
		if len(matched) < len(parts) {
			continue
		}
		out := &Subpath{Type: SubpathHeading, Start: h.Position.Start, Current: &h}
		for _, next := range headings[i+1:] {
			if next.Level <= h.Level {
				out.Next, out.End = &next, &next.Position.Start
				break
			}
		}
		return out
	}
	return nil
}
