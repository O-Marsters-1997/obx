package module

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

var (
	separators         = regexp.MustCompile(`[\\/]+`)
	nonBreakingSpaces  = strings.NewReplacer("\u00a0", " ", "\u202f", " ")
	headingPunctuation = regexp.MustCompile("[!\"#$%&()*+,.:;<=>?@^`{|}~/\\[\\]\\\\\r\n]")
	linkBreakers       = regexp.MustCompile(`%%|\[\[|\]\]|[:#|^\\\r\n]`)
)

func GetLinkpath(linktext string) string {
	path, _ := ParseLinktext(linktext)
	return path
}

func ParseLinktext(linktext string) (path, subpath string) {
	if i := strings.IndexByte(linktext, '#'); i >= 0 {
		return linktext[:i], linktext[i:]
	}
	return linktext, ""
}

func NormalizePath(path string) string {
	path = strings.Trim(separators.ReplaceAllString(path, "/"), "/")
	return norm.NFC.String(nonBreakingSpaces.Replace(path))
}

func StripHeading(heading string) string {
	return collapseSpaces(headingPunctuation.ReplaceAllString(heading, " "))
}

func StripHeadingForLink(heading string) string {
	return collapseSpaces(linkBreakers.ReplaceAllString(heading, " "))
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func IterateRefs(refs []obsidian.Reference, cb func(obsidian.Reference) bool) bool {
	return slices.ContainsFunc(refs, cb)
}

func IterateCacheRefs(cache *obsidian.CachedMetadata, cb func(obsidian.ReferenceCache) bool) bool {
	return slices.ContainsFunc(cache.Links, func(l obsidian.LinkCache) bool { return cb(l.ReferenceCache) }) ||
		slices.ContainsFunc(cache.Embeds, func(e obsidian.EmbedCache) bool { return cb(e.ReferenceCache) })
}
