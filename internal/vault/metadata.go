package vault

import "github.com/O-Marsters-1997/obx/internal/obsidian"

type MetadataCache struct{ index *index }

var _ obsidian.MetadataCache = (*MetadataCache)(nil)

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
