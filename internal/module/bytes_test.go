package module_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/module"
)

var byteCases = []struct {
	name        string
	data        []byte
	base64, hex string
}{
	{"text", []byte("hi"), "aGk=", "6869"},
	{"high bytes", []byte{0x00, 0xff, 0x10}, "AP8Q", "00ff10"},
	{"empty", []byte{}, "", ""},
}

func TestArrayBufferToBase64(t *testing.T) {
	t.Parallel()
	for _, tt := range byteCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := module.ArrayBufferToBase64(tt.data); got != tt.base64 {
				t.Errorf("ArrayBufferToBase64(%x) = %q, want %q", tt.data, got, tt.base64)
			}
		})
	}
}

func TestArrayBufferToHex(t *testing.T) {
	t.Parallel()
	for _, tt := range byteCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := module.ArrayBufferToHex(tt.data); got != tt.hex {
				t.Errorf("ArrayBufferToHex(%x) = %q, want %q", tt.data, got, tt.hex)
			}
		})
	}
}

func TestBase64ToArrayBuffer(t *testing.T) {
	t.Parallel()
	for _, tt := range byteCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.data, module.Base64ToArrayBuffer(tt.base64)); diff != "" {
				t.Errorf("Base64ToArrayBuffer(%q) (-want +got):\n%s", tt.base64, diff)
			}
		})
	}
	t.Run("invalid", func(t *testing.T) {
		t.Parallel()
		if got := module.Base64ToArrayBuffer("!"); got != nil {
			t.Errorf("Base64ToArrayBuffer(\"!\") = %x, want nil", got)
		}
	})
}

func TestHexToArrayBuffer(t *testing.T) {
	t.Parallel()
	for _, tt := range byteCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if diff := cmp.Diff(tt.data, module.HexToArrayBuffer(tt.hex)); diff != "" {
				t.Errorf("HexToArrayBuffer(%q) (-want +got):\n%s", tt.hex, diff)
			}
		})
	}
	t.Run("invalid", func(t *testing.T) {
		t.Parallel()
		if got := module.HexToArrayBuffer("abz"); got != nil {
			t.Errorf("HexToArrayBuffer(\"abz\") = %x, want nil", got)
		}
	})
}
