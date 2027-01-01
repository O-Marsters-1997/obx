package vault_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
	"github.com/O-Marsters-1997/obx/internal/vault"
)

func allPaths(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, _ fs.DirEntry, err error) error {
		if p != "." {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func makeUnreadable(t *testing.T, file string) {
	t.Helper()
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(file, 0o644); err != nil {
			t.Error(err)
		}
	})
}

func TestFailedChange(t *testing.T) {
	files := map[string]string{"a.md": "a", "b.png": "b", "c/d.png": "d", "locked/n.md": "[[a]]"}
	tests := []struct {
		name string
		act  func(app *vault.App) error
	}{
		{"create folder", func(app *vault.App) error {
			_, err := app.Vault.CreateFolder("new/" + strings.Repeat("x", 300))
			return err
		}},
		{"adapter mkdir", func(app *vault.App) error {
			return app.Vault.Adapter().Mkdir("new/" + strings.Repeat("x", 300))
		}},
		{"create new note", func(app *vault.App) error {
			name := "new/deep/" + strings.Repeat("x", 250)
			_, err := app.FileManager.CreateNewNote(&obsidian.NewNoteOptions{Name: &name})
			return err
		}},
		{"copy", func(app *vault.App) error {
			_, err := app.Vault.Copy(app.Vault.GetFileByPath("b.png"), "new/deep/b.png")
			return err
		}},
		{"copy a folder", func(app *vault.App) error {
			_, err := app.Vault.Copy(app.Vault.GetFolderByPath("c"), "new/deep/c")
			return err
		}},
		{"rename with link updates", func(app *vault.App) error {
			return app.FileManager.RenameFile(app.Vault.GetFileByPath("a.md"), "new/deep/z.md")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name+" leaves nothing behind", func(t *testing.T) {
			app, dir := openFiles(t, files)
			before := allPaths(t, dir)
			readOnly(t, filepath.Join(dir, "locked"))
			makeUnreadable(t, filepath.Join(dir, "b.png"))
			makeUnreadable(t, filepath.Join(dir, "c/d.png"))
			log := record(app)
			if err := tt.act(app); err == nil {
				t.Fatal("the change succeeded, want an error")
			}
			if diff := cmp.Diff(before, allPaths(t, dir)); diff != "" {
				t.Errorf("paths on disk (-want +got):\n%s", diff)
			}
			if len(*log) != 0 {
				t.Errorf("events = %q, want none", *log)
			}
		})
	}

	t.Run("refreshes the vault", func(t *testing.T) {
		app, dir := openFiles(t, files)
		if err := os.WriteFile(filepath.Join(dir, "locked/n.md"), []byte("[[a]] edited"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := app.FileManager.RenameFile(app.Vault.GetFileByPath("a.md"), "z.md"); err == nil {
			t.Fatal("RenameFile succeeded, want an error")
		}
		if err := app.FileManager.RenameFile(app.Vault.GetFileByPath("a.md"), "z.md"); err != nil {
			t.Errorf("second RenameFile = %v, want nil", err)
		}
		if diff := cmp.Diff("[[z]] edited", snapshot(t, dir)["locked/n.md"]); diff != "" {
			t.Errorf("linking note (-want +got):\n%s", diff)
		}
	})
}

func TestRefresh(t *testing.T) {
	stamp := time.UnixMilli(1_700_000_000_000)
	millis := stamp.UnixMilli()
	keepTime := &obsidian.DataWriteOptions{Mtime: &millis}
	writeStamped := func(t *testing.T, file, content string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	openStamped := func(t *testing.T) (*vault.App, string) {
		t.Helper()
		dir := writeFiles(t, map[string]string{"a.md": "", "d/b.md": ""})
		writeStamped(t, filepath.Join(dir, "a.md"), "#one")
		writeStamped(t, filepath.Join(dir, "d/b.md"), "#one")
		return open(t, dir), dir
	}
	createFolder := func(t *testing.T, app *vault.App) {
		t.Helper()
		if _, err := app.Vault.CreateFolder("e"); err != nil {
			t.Fatalf("CreateFolder: %v", err)
		}
	}

	t.Run("does not reread unchanged notes", func(t *testing.T) {
		app, dir := openStamped(t)
		makeUnreadable(t, filepath.Join(dir, "a.md"))
		createFolder(t, app)
		if diff := cmp.Diff(map[string]int{"one": 2}, app.Tags()); diff != "" {
			t.Errorf("tags (-want +got):\n%s", diff)
		}
	})

	rereads := []struct {
		name string
		edit func(t *testing.T, app *vault.App, dir string)
	}{
		{"obx writes it, keeping size and time", func(t *testing.T, app *vault.App, _ string) {
			if err := app.Vault.Modify(app.Vault.GetFileByPath("d/b.md"), "#two", keepTime); err != nil {
				t.Fatal(err)
			}
		}},
		{"obx writes it through a symlinked folder", func(t *testing.T, app *vault.App, dir string) {
			if err := os.Symlink("d", filepath.Join(dir, "link")); err != nil {
				t.Fatal(err)
			}
			if err := app.Vault.Adapter().Write("link/b.md", "#two", keepTime); err != nil {
				t.Fatal(err)
			}
		}},
		{"another program edits it", func(t *testing.T, app *vault.App, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "d/b.md"), []byte("#two"), 0o644); err != nil {
				t.Fatal(err)
			}
			createFolder(t, app)
		}},
		{"another program replaces it, keeping size and time", func(t *testing.T, app *vault.App, dir string) {
			replacement := filepath.Join(dir, ".replacement")
			writeStamped(t, replacement, "#two")
			if err := os.Rename(replacement, filepath.Join(dir, "d/b.md")); err != nil {
				t.Fatal(err)
			}
			createFolder(t, app)
		}},
	}
	for _, tt := range rereads {
		t.Run("rereads a note when "+tt.name, func(t *testing.T) {
			app, dir := openStamped(t)
			tt.edit(t, app, dir)
			if diff := cmp.Diff(map[string]int{"one": 1, "two": 1}, app.Tags()); diff != "" {
				t.Errorf("tags (-want +got):\n%s", diff)
			}
		})
	}
}
