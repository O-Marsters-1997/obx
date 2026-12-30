package vault_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVault_Modify(t *testing.T) {
	t.Run("keeps the created time", func(t *testing.T) {
		_, dir := openFiles(t, map[string]string{"n.md": "a"})
		old := time.UnixMilli(1_600_000_000_000)
		if err := os.Chtimes(filepath.Join(dir, "n.md"), old, old); err != nil {
			t.Fatal(err)
		}
		app := open(t, dir)
		f := app.Vault.GetFileByPath("n.md")
		if err := app.Vault.Modify(f, "b", nil); err != nil {
			t.Fatal(err)
		}
		if f.Stat.Ctime != old.UnixMilli() || f.Stat.Mtime <= old.UnixMilli() {
			t.Errorf("Stat = %+v, want created %d and modified since", f.Stat, old.UnixMilli())
		}
	})
}
