package module_test

import (
	"testing"

	"github.com/O-Marsters-1997/obx/internal/module"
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
