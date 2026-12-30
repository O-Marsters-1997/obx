package module_test

import (
	"os"
	"regexp"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/module"
	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func readNote(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile("../vault/testdata/vault/" + path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestGetAllTags(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, path string
		want       []string
	}{
		{"frontmatter then content", "projects/Alpha.md", []string{"#work", "#urgent"}},
		{"block list", "projects/Beta.md", []string{"#work"}},
		{"none", "people/Zoe.md", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := module.GetAllTags(note.Parse(readNote(t, tt.path)).Cache)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("GetAllTags(%s) (-want +got):\n%s", tt.path, diff)
			}
		})
	}
}

func TestGetFrontMatterInfo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, content string
		want          obsidian.FrontMatterInfo
	}{
		{"block", "---\na: 1\n---\nbody", obsidian.FrontMatterInfo{
			Exists: true, Frontmatter: "a: 1\n", From: 4, To: 9, ContentStart: 13,
		}},
		{"offsets in UTF-16 units", "---\na: é😀\n---\n", obsidian.FrontMatterInfo{
			Exists: true, Frontmatter: "a: é😀\n", From: 4, To: 11, ContentStart: 15,
		}},
		{"none", "body", obsidian.FrontMatterInfo{}},
		{"unclosed", "---\na: 1\n", obsidian.FrontMatterInfo{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, module.GetFrontMatterInfo(tt.content)); diff != "" {
				t.Errorf("GetFrontMatterInfo(%q) (-want +got):\n%s", tt.content, diff)
			}
		})
	}
}

func TestParseFrontMatterEntry(t *testing.T) {
	t.Parallel()
	alpha := note.Parse(readNote(t, "projects/Alpha.md")).Cache.Frontmatter
	tests := []struct {
		name        string
		frontmatter any
		key         module.KeyMatch
		want        any
	}{
		{"name", alpha, module.Key("status"), "active"},
		{"number", alpha, module.Key("priority"), 2},
		{"plain map", map[string]any{"foo": "bar"}, module.Key("foo"), "bar"},
		{"pattern takes the first name in order", map[string]any{"bb": 2, "ba": 1}, module.KeyPattern(regexp.MustCompile(`b.`)), 1},
		{"name is not a prefix", alpha, module.Key("stat"), nil},
		{"no frontmatter", nil, module.Key("status"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, module.ParseFrontMatterEntry(tt.frontmatter, tt.key)); diff != "" {
				t.Errorf("ParseFrontMatterEntry() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestParseFrontMatterStringArray(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		value any
		want  []string
	}{
		{"list, trimmed", []any{" bar ", 1, "baz"}, []string{"bar", "baz"}},
		{"single string", "bar baz", []string{"bar baz"}},
		{"empty list", []any{}, []string{}},
		{"not strings", 1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := module.ParseFrontMatterStringArray(map[string]any{"foo": tt.value}, module.Key("foo"))
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("ParseFrontMatterStringArray(%v) (-want +got):\n%s", tt.value, diff)
			}
		})
	}
}

func TestParseFrontMatterAliases(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		frontmatter any
		want        []string
	}{
		{"list", map[string]any{"aliases": []any{"foo", "bar"}}, []string{"foo", "bar"}},
		{"parsed note", note.Parse("---\naliases:\n  - Al\n---\n").Cache.Frontmatter, []string{"Al"}},
		{"single", map[string]any{"alias": "baz"}, []string{"baz"}},
		{"empty list", map[string]any{"aliases": []any{}}, nil},
		{"none", map[string]any{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, module.ParseFrontMatterAliases(tt.frontmatter)); diff != "" {
				t.Errorf("ParseFrontMatterAliases(%v) (-want +got):\n%s", tt.frontmatter, diff)
			}
		})
	}
}

func TestParseFrontMatterTags(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		frontmatter any
		want        []string
	}{
		{"list", map[string]any{"tags": []any{"foo", "#bar"}}, []string{"#foo", "#bar"}},
		{"single", map[string]any{"tags": "baz"}, []string{"#baz"}},
		{"none", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, module.ParseFrontMatterTags(tt.frontmatter)); diff != "" {
				t.Errorf("ParseFrontMatterTags(%v) (-want +got):\n%s", tt.frontmatter, diff)
			}
		})
	}
}

func TestParseYaml(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, yaml string
		want       any
	}{
		{"mapping", "a: 1\nb: [x]\n", map[string]any{"a": 1, "b": []any{"x"}}},
		{"dates stay strings", "d: 2024-01-02", map[string]any{"d": "2024-01-02"}},
		{"list", "- a\n- b", []any{"a", "b"}},
		{"scalar", "hello", "hello"},
		{"empty", "", nil},
		{"invalid", "a: [", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, module.ParseYaml(tt.yaml)); diff != "" {
				t.Errorf("ParseYaml(%q) (-want +got):\n%s", tt.yaml, diff)
			}
		})
	}
}

func TestStringifyYaml(t *testing.T) {
	t.Parallel()
	t.Run("survives parsing and writing back", func(t *testing.T) {
		t.Parallel()
		want := module.ParseYaml(module.GetFrontMatterInfo(readNote(t, "projects/Alpha.md")).Frontmatter)
		if diff := cmp.Diff(want, module.ParseYaml(module.StringifyYaml(want))); diff != "" {
			t.Errorf("round trip (-want +got):\n%s", diff)
		}
	})
	t.Run("unsupported type", func(t *testing.T) {
		t.Parallel()
		if got := module.StringifyYaml(func() {}); got != "" {
			t.Errorf("StringifyYaml(func) = %q, want empty", got)
		}
	})
	t.Run("indents by two", func(t *testing.T) {
		t.Parallel()
		got := module.StringifyYaml(map[string]any{"a": map[string]any{"b": "2024-01-02"}})
		if diff := cmp.Diff("a:\n  b: \"2024-01-02\"\n", got); diff != "" {
			t.Errorf("StringifyYaml() (-want +got):\n%s", diff)
		}
	})
}
