package module_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/O-Marsters-1997/obx/internal/module"
)

func TestRequireApiVersion(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../scripts/contract/status/version.json")
	if err != nil {
		t.Fatal(err)
	}
	var accepted struct{ Obsidian string }
	if err := json.Unmarshal(raw, &accepted); err != nil {
		t.Fatal(err)
	}
	if module.ApiVersion != accepted.Obsidian {
		t.Errorf("ApiVersion = %q, want %q", module.ApiVersion, accepted.Obsidian)
	}

	tests := []struct {
		name, version string
		want          bool
	}{
		{"accepted", accepted.Obsidian, true},
		{"older", "0.13.21", true},
		{"older major, higher minor", "0.99.0", true},
		{"short", "1.0", true},
		{"newer", "999.0.0", false},
		{"not a version", "latest", false},
		{"too many parts", "1.0.0.0", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := module.RequireApiVersion(tt.version); got != tt.want {
				t.Errorf("RequireApiVersion(%q) = %v, want %v", tt.version, got, tt.want)
			}
		})
	}
}
