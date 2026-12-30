package module_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/module"
)

func TestParsePropertyId(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id string
		want     module.BasesProperty
	}{
		{"note", "note.status", module.BasesProperty{Type: module.PropertyNote, Name: "status"}},
		{"file", "file.name", module.BasesProperty{Type: module.PropertyFile, Name: "name"}},
		{"formula with a dot", "formula.a.b", module.BasesProperty{Type: module.PropertyFormula, Name: "a.b"}},
		{"bare name", "file", module.BasesProperty{Type: module.PropertyNote, Name: "file"}},
		{"unknown prefix", "a.b", module.BasesProperty{Type: module.PropertyNote, Name: "a.b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.want, module.ParsePropertyId(tt.id)); diff != "" {
				t.Errorf("ParsePropertyId(%q) mismatch (-want +got):\n%s", tt.id, diff)
			}
		})
	}
}
