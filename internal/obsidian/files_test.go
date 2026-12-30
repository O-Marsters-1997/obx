package obsidian_test

import (
	"testing"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func TestTFolder_IsRoot(t *testing.T) {
	tests := []struct {
		name, path string
		want       bool
	}{{"root", "/", true}, {"folder", "a", false}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &obsidian.TFolder{AbstractFile: obsidian.AbstractFile{Path: tt.path}}
			if got := f.IsRoot(); got != tt.want {
				t.Errorf("IsRoot(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}
