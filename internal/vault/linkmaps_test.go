package vault_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

var ambiguousVault = map[string]string{
	"a/Same.md": "",
	"b/Same.md": "",
	"From.md":   "[[Same]] and [[Same#Part]]",
}

func TestMetadataCache_ResolvedLinks(t *testing.T) {
	t.Parallel()

	t.Run("test vault", func(t *testing.T) {
		t.Parallel()
		got := open(t, mockVault).MetadataCache.ResolvedLinks()
		want := map[string]map[string]int{
			"notes/Broken.md":   {},
			"notes/Index.md":    {},
			"notes/Traps.md":    {"projects/Alpha.md": 1, "assets/diagram.png": 1},
			"people/Zoe.md":     {"projects/Alpha.md": 1},
			"projects/Alpha.md": {"projects/Beta.md": 2, "people/Zoe.md": 1},
			"projects/Beta.md":  {"projects/Alpha.md": 1},
			"projects/Index.md": {"notes/Index.md": 1},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("ResolvedLinks() (-want +got):\n%s", diff)
		}
	})

	t.Run("ambiguous link", func(t *testing.T) {
		t.Parallel()
		app, _ := openFiles(t, ambiguousVault)
		got := app.MetadataCache.ResolvedLinks()["From.md"]
		if diff := cmp.Diff(map[string]int{}, got); diff != "" {
			t.Errorf("ResolvedLinks() (-want +got):\n%s", diff)
		}
	})
}

func TestMetadataCache_UnresolvedLinks(t *testing.T) {
	t.Parallel()

	t.Run("test vault", func(t *testing.T) {
		t.Parallel()
		got := open(t, mockVault).MetadataCache.UnresolvedLinks()
		want := map[string]map[string]int{
			"notes/Broken.md":   {},
			"notes/Index.md":    {},
			"notes/Traps.md":    {},
			"people/Zoe.md":     {"Missing note": 1},
			"projects/Alpha.md": {},
			"projects/Beta.md":  {},
			"projects/Index.md": {},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("UnresolvedLinks() (-want +got):\n%s", diff)
		}
	})

	t.Run("ambiguous link", func(t *testing.T) {
		t.Parallel()
		app, _ := openFiles(t, ambiguousVault)
		got := app.MetadataCache.UnresolvedLinks()["From.md"]
		if diff := cmp.Diff(map[string]int{"Same": 2}, got); diff != "" {
			t.Errorf("UnresolvedLinks() (-want +got):\n%s", diff)
		}
	})
}
