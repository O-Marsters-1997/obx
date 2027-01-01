package vault

import (
	"github.com/O-Marsters-1997/obx/internal/events"
	"github.com/O-Marsters-1997/obx/internal/links"
	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type MetadataCache struct {
	events.Emitter
	index *index
}

func (c *MetadataCache) OnChanged(
	cb func(file *obsidian.TFile, data string, cache *obsidian.CachedMetadata),
) obsidian.EventRef {
	return c.On("changed", func(data ...any) {
		cb(data[0].(*obsidian.TFile), data[1].(string), data[2].(*obsidian.CachedMetadata))
	})
}

func (c *MetadataCache) OnDeleted(
	cb func(file *obsidian.TFile, previous *obsidian.CachedMetadata),
) obsidian.EventRef {
	return c.On("deleted", func(data ...any) {
		cb(data[0].(*obsidian.TFile), data[1].(*obsidian.CachedMetadata))
	})
}

func (c *MetadataCache) OnResolve(cb func(file *obsidian.TFile)) obsidian.EventRef {
	return c.On("resolve", func(data ...any) { cb(data[0].(*obsidian.TFile)) })
}

func (c *MetadataCache) OnResolved(cb func()) obsidian.EventRef {
	return c.On("resolved", func(...any) { cb() })
}

func (c *MetadataCache) ResolvedLinks() map[string]map[string]int {
	return c.linkCounts(true)
}

func (c *MetadataCache) UnresolvedLinks() map[string]map[string]int {
	return c.linkCounts(false)
}

func (c *MetadataCache) linkCounts(resolved bool) map[string]map[string]int {
	out := make(map[string]map[string]int, len(c.index.notes))
	for source, n := range c.index.notes {
		out[source] = map[string]int{}
		for _, l := range n.Links {
			dest, reason := c.index.links.Resolve(l.Path, source)
			if (reason == links.Resolved) != resolved {
				continue
			}
			if !resolved {
				dest = l.Path
			}
			out[source][dest]++
		}
	}
	return out
}

func (c *MetadataCache) GetFirstLinkpathDest(linkpath string, sourcePath string) *obsidian.TFile {
	dest, _ := c.index.links.Resolve(linkpath, sourcePath)
	return c.index.files[dest]
}

func (c *MetadataCache) GetFileCache(file *obsidian.TFile) *obsidian.CachedMetadata {
	return c.GetCache(file.Path)
}

func (c *MetadataCache) GetCache(path string) *obsidian.CachedMetadata {
	return cacheOf(c.index.notes[path])
}

func cacheOf(n *note.Note) *obsidian.CachedMetadata {
	if n == nil || n.Err != nil {
		return nil
	}
	return &n.Cache
}

func (c *MetadataCache) FileToLinktext(file *obsidian.TFile, sourcePath string, omitMdExtension *bool) string {
	omit := omitMdExtension == nil || *omitMdExtension
	return c.index.links.Shortest(file.Path, sourcePath, omit)
}
