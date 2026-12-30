package vault_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/vault"
)

func TestVault_WriteAPI(t *testing.T) {
	t.Run("writes files and folders", testWrites)
	t.Run("refuses", testWritesRefused)
}

func testWrites(t *testing.T) {
	app, dir := openFiles(t, map[string]string{"old.md": ""})
	v := app.Vault

	folder, err := v.CreateFolder("a/b")
	if err != nil || folder == nil || folder.Path != "a/b" {
		t.Fatalf("CreateFolder(a/b) = %v, %v", folder, err)
	}
	note, err := v.Create("a/b/n.md", "one", nil)
	if err != nil {
		t.Fatal(err)
	}
	pic, err := v.CreateBinary("a/pic.png", []byte("\x89\x00"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Append(note, " two", nil); err != nil {
		t.Fatal(err)
	}
	if err := v.AppendBinary(pic, []byte{0xff}, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := v.CachedRead(note); err != nil || got != "one two" {
		t.Errorf("CachedRead = %q, %v", got, err)
	}
	if err := v.ModifyBinary(v.GetFileByPath("old.md"), []byte("new"), nil); err != nil {
		t.Fatal(err)
	}
	copied, err := v.Copy(folder, "c/d")
	if err != nil || copied == nil || copied.Abstract().Path != "c/d" {
		t.Fatalf("Copy(a/b) = %v, %v", copied, err)
	}
	if _, err := v.Copy(pic, "copy.png"); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"old.md": "new", "a/b/n.md": "one two", "a/pic.png": "\x89\x00\xff",
		"c/d/n.md": "one two", "copy.png": "\x89\x00\xff",
	}
	if diff := cmp.Diff(want, snapshot(t, dir)); diff != "" {
		t.Errorf("vault (-want +got):\n%s", diff)
	}
}

func testWritesRefused(t *testing.T) {
	tests := []struct {
		name string
		call func(*vault.Vault) error
		want error
	}{
		{"folder that exists", func(v *vault.Vault) error { _, err := v.CreateFolder("a"); return err }, fs.ErrExist},
		{"hidden folder", func(v *vault.Vault) error { _, err := v.CreateFolder(".x"); return err }, fs.ErrInvalid},
		{"binary over a file", func(v *vault.Vault) error { _, err := v.CreateBinary("a/n.md", nil, nil); return err }, fs.ErrExist},
		{"through a symlink", func(v *vault.Vault) error { _, err := v.Create("link/x.md", "", nil); return err }, fs.ErrInvalid},
		{"copy over a file", func(v *vault.Vault) error { _, err := v.Copy(v.GetFileByPath("m.md"), "a/n.md"); return err }, fs.ErrExist},
		{"copy into itself", func(v *vault.Vault) error { _, err := v.Copy(v.GetFolderByPath("a"), "a/b/c"); return err }, fs.ErrInvalid},
		{"copy the root", func(v *vault.Vault) error { _, err := v.Copy(v.GetRoot(), "c"); return err }, fs.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, dir := openFiles(t, map[string]string{"a/n.md": "n", "m.md": "m"})
			if err := os.Symlink("a", filepath.Join(dir, "link")); err != nil {
				t.Fatal(err)
			}
			app := open(t, dir)
			if err := tt.call(app.Vault); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			entries, err := os.ReadDir(filepath.Join(dir, "a"))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 {
				t.Errorf("a holds %v, want only n.md", entries)
			}
		})
	}
}
