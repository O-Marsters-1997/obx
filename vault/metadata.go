package vault

import "github.com/O-Marsters-1997/obx/api"

// MetadataCache answers questions about parsed notes and links.
type MetadataCache struct{ index *index }

var _ api.MetadataCache = (*MetadataCache)(nil)

// GetFirstLinkpathDest returns nil when the link is missing or ambiguous.
func (c *MetadataCache) GetFirstLinkpathDest(linkpath string, sourcePath string) *api.TFile {
	dest, _ := c.index.links.resolve(linkpath, sourcePath)
	return c.index.files[dest]
}

// GetFileCache returns nil for a note that fails to parse; see App.ParseErrors.
func (c *MetadataCache) GetFileCache(file *api.TFile) *api.CachedMetadata {
	return c.GetCache(file.Path)
}

// GetCache fills links, embeds, tags, headings and frontmatter only.
func (c *MetadataCache) GetCache(path string) *api.CachedMetadata {
	n, ok := c.index.notes[path]
	if !ok || n.err != nil {
		return nil
	}
	return &n.cache
}

func (c *MetadataCache) FileToLinktext(file *api.TFile, sourcePath string, omitMdExtension *bool) string {
	omit := omitMdExtension == nil || *omitMdExtension
	return c.index.links.shortest(file.Path, sourcePath, omit)
}
