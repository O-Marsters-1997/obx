package module_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/module"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func TestGetLinkpath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, linktext, want string
	}{
		{"file only", "foo", "foo"},
		{"heading", "foo#bar", "foo"},
		{"block in a folder", "notes/foo#^abc", "notes/foo"},
		{"nested heading", "foo#bar#baz", "foo"},
		{"same file", "#bar", ""},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := module.GetLinkpath(tt.linktext); got != tt.want {
				t.Errorf("GetLinkpath(%q) = %q, want %q", tt.linktext, got, tt.want)
			}
		})
	}
}

func TestParseLinktext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, linktext, path, subpath string
	}{
		{"file only", "foo", "foo", ""},
		{"heading", "foo#bar", "foo", "#bar"},
		{"nested heading", "foo#bar#baz", "foo", "#bar#baz"},
		{"same file", "#^abc", "", "#^abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path, subpath := module.ParseLinktext(tt.linktext)
			if path != tt.path || subpath != tt.subpath {
				t.Errorf("ParseLinktext(%q) = %q, %q, want %q, %q", tt.linktext, path, subpath, tt.path, tt.subpath)
			}
		})
	}
}

func TestNormalizePath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, path, want string
	}{
		{"plain", "foo/bar", "foo/bar"},
		{"leading slash", "/foo/bar", "foo/bar"},
		{"trailing slash", "foo/bar/", "foo/bar"},
		{"double slash", "foo//bar", "foo/bar"},
		{"backslash", `foo\bar`, "foo/bar"},
		{"no-break space", "foo\u00a0bar", "foo bar"},
		{"narrow no-break space", "foo\u202fbar", "foo bar"},
		{"NFC", "cafe\u0301", "caf\u00e9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := module.NormalizePath(tt.path); got != tt.want {
				t.Errorf("NormalizePath(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestStripHeading(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, heading, want string
	}{
		{"punctuation", "foo!\"#$%&()*+,.:;<=>?@^`{|}~/[]\\\r\nbar", "foo bar"},
		{"keeps hyphens", "a-b_c's", "a-b_c's"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := module.StripHeading(tt.heading); got != tt.want {
				t.Errorf("StripHeading(%q) = %q, want %q", tt.heading, got, tt.want)
			}
		})
	}
}

func TestStripHeadingForLink(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, heading, want string
	}{
		{"link breakers", "foo:#|^\\\r\n%%[[]]bar", "foo bar"},
		{"keeps singles", "50% [a]", "50% [a]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := module.StripHeadingForLink(tt.heading); got != tt.want {
				t.Errorf("StripHeadingForLink(%q) = %q, want %q", tt.heading, got, tt.want)
			}
		})
	}
}

func TestIterateRefs(t *testing.T) {
	t.Parallel()
	refs := []obsidian.Reference{{Link: "a"}, {Link: "b"}, {Link: "c"}}
	tests := []struct {
		name, stop string
		want       []string
		stopped    bool
	}{
		{"runs to the end", "", []string{"a", "b", "c"}, false},
		{"stops when cb returns true", "b", []string{"a", "b"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var seen []string
			stopped := module.IterateRefs(refs, func(r obsidian.Reference) bool {
				seen = append(seen, r.Link)
				return r.Link == tt.stop
			})
			if diff := cmp.Diff(tt.want, seen); diff != "" || stopped != tt.stopped {
				t.Errorf("IterateRefs(stop at %q) = %v, want %v; visited (-want +got):\n%s", tt.stop, stopped, tt.stopped, diff)
			}
		})
	}
}

func TestIterateCacheRefs(t *testing.T) {
	t.Parallel()
	ref := func(link string) obsidian.ReferenceCache {
		return obsidian.ReferenceCache{Reference: obsidian.Reference{Link: link}}
	}
	cache := &obsidian.CachedMetadata{
		Links:  []obsidian.LinkCache{{ReferenceCache: ref("a")}},
		Embeds: []obsidian.EmbedCache{{ReferenceCache: ref("b")}, {ReferenceCache: ref("c")}},
	}
	tests := []struct {
		name, stop string
		want       []string
		stopped    bool
	}{
		{"links then embeds", "", []string{"a", "b", "c"}, false},
		{"stops at a link", "a", []string{"a"}, true},
		{"stops at an embed", "b", []string{"a", "b"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var seen []string
			stopped := module.IterateCacheRefs(cache, func(r obsidian.ReferenceCache) bool {
				seen = append(seen, r.Link)
				return r.Link == tt.stop
			})
			if diff := cmp.Diff(tt.want, seen); diff != "" || stopped != tt.stopped {
				t.Errorf("IterateCacheRefs(stop at %q) = %v, want %v; visited (-want +got):\n%s", tt.stop, stopped, tt.stopped, diff)
			}
		})
	}
}
