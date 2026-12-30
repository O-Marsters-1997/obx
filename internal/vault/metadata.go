package vault

import (
	"github.com/O-Marsters-1997/obx/internal/links"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type MetadataCache struct{ index *index }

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
	n, ok := c.index.notes[path]
	if !ok || n.Err != nil {
		return nil
	}
	return &n.Cache
}

func (c *MetadataCache) FileToLinktext(file *obsidian.TFile, sourcePath string, omitMdExtension *bool) string {
	omit := omitMdExtension == nil || *omitMdExtension
	return c.index.links.Shortest(file.Path, sourcePath, omit)
}
