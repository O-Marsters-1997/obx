package module

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type KeyMatch func(name string) bool

func Key(name string) KeyMatch {
	return func(other string) bool { return other == name }
}

func KeyPattern(re *regexp.Regexp) KeyMatch {
	return re.MatchString
}

var aliasKey = KeyPattern(regexp.MustCompile(`^alias(es)?$`))

func GetAllTags(cache obsidian.CachedMetadata) []string {
	out := ParseFrontMatterTags(cache.Frontmatter)
	for _, tag := range cache.Tags {
		out = append(out, tag.Tag)
	}
	return out
}

func GetFrontMatterInfo(content string) obsidian.FrontMatterInfo {
	return note.FrontmatterInfo(content)
}

func ParseFrontMatterEntry(frontmatter any, key KeyMatch) any {
	properties := propertiesOf(frontmatter)
	for _, name := range slices.Sorted(maps.Keys(properties)) {
		if key(name) {
			return properties[name]
		}
	}
	return nil
}

func ParseFrontMatterStringArray(frontmatter any, key KeyMatch) []string {
	switch v := ParseFrontMatterEntry(frontmatter, key).(type) {
	case string:
		return []string{strings.TrimSpace(v)}
	case []any:
		out := []string{}
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	default:
		return nil
	}
}

func ParseFrontMatterAliases(frontmatter any) []string {
	aliases := ParseFrontMatterStringArray(frontmatter, aliasKey)
	if len(aliases) == 0 {
		return nil
	}
	return aliases
}

func ParseFrontMatterTags(frontmatter any) []string {
	var out []string
	for _, tag := range note.FrontmatterTags(propertiesOf(frontmatter)) {
		out = append(out, "#"+tag)
	}
	return out
}

func ParseYaml(src string) any {
	out, err := note.ParseYAML(src)
	if err != nil {
		return nil
	}
	return out
}

func StringifyYaml(obj any) (text string) {
	defer func() {
		if recover() != nil {
			text = ""
		}
	}()
	var out strings.Builder
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(2)
	if err := encoder.Encode(obj); err != nil {
		return ""
	}
	if err := encoder.Close(); err != nil {
		return ""
	}
	return out.String()
}

func propertiesOf(frontmatter any) map[string]any {
	switch f := frontmatter.(type) {
	case obsidian.FrontMatterCache:
		return f
	case map[string]any:
		return f
	default:
		return nil
	}
}
