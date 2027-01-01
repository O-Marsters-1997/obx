package vault_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
	"github.com/O-Marsters-1997/obx/internal/vault"
)

func entryPaths[T obsidian.TAbstractFile](entries []T) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Abstract().Path)
	}
	return out
}

var tree = map[string]string{"a/b/Two.md": "two", "a/One.png": "1", "c.md": "", ".hidden/x.md": ""}

func TestRecurseChildren(t *testing.T) {
	app, _ := openFiles(t, tree)
	root := app.Vault.GetRoot()
	want := []string{"/", "a", "a/One.png", "a/b", "a/b/Two.md", "c.md"}

	t.Run("children and parents", func(t *testing.T) {
		var got []string
		vault.RecurseChildren(root, func(f obsidian.TAbstractFile) {
			a := f.Abstract()
			got = append(got, a.Path)
			if a.Vault != obsidian.Vault(app.Vault) {
				t.Errorf("%s: Vault is not the app's", a.Path)
			}
			if folder, ok := f.(*obsidian.TFolder); ok {
				for _, child := range folder.Children {
					if child.Abstract().Parent != folder {
						t.Errorf("%s: Parent is not %s", child.Abstract().Path, a.Path)
					}
				}
			}
		})
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("RecurseChildren (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(want, entryPaths(app.Vault.GetAllLoadedFiles())); diff != "" {
			t.Errorf("GetAllLoadedFiles (-want +got):\n%s", diff)
		}
		if !root.IsRoot() || root.Parent != nil {
			t.Errorf("root: IsRoot = %v, Parent = %v", root.IsRoot(), root.Parent)
		}
	})
}

func TestVault_GetAllFolders(t *testing.T) {
	app, _ := openFiles(t, tree)
	all := true
	tests := []struct {
		name        string
		includeRoot *bool
		want        []string
	}{
		{"without the root", nil, []string{"a", "a/b"}},
		{"with the root", &all, []string{"/", "a", "a/b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, entryPaths(app.Vault.GetAllFolders(tt.includeRoot))); diff != "" {
				t.Errorf("GetAllFolders (-want +got):\n%s", diff)
			}
		})
	}
}

func TestVault_GetFolderByPath(t *testing.T) {
	app, _ := openFiles(t, tree)
	tests := []struct {
		name, path, want string
	}{
		{"folder", "a/b", "b"},
		{"file", "c.md", ""},
		{"missing", "z", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if f := app.Vault.GetFolderByPath(tt.path); f != nil {
				got = f.Name
			}
			if got != tt.want {
				t.Errorf("GetFolderByPath(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestVault_GetFileByPath(t *testing.T) {
	before := time.Now().Add(-time.Minute).UnixMilli()
	app, dir := openFiles(t, tree)
	mtime := time.UnixMilli(1_700_000_000_000)
	if err := os.Chtimes(filepath.Join(dir, "c.md"), mtime, mtime); err != nil {
		t.Fatal(err)
	}
	png := app.Vault.GetFileByPath("a/One.png")
	if err := app.Vault.Modify(png, "123", nil); err != nil {
		t.Fatal(err)
	}

	t.Run("stat", func(t *testing.T) {
		got := app.Vault.GetFileByPath("a/b/Two.md").Stat
		now := time.Now().Add(time.Minute).UnixMilli()
		if got.Size != 3 || got.Ctime < before || got.Ctime > now || got.Mtime < before || got.Mtime > now {
			t.Errorf("Stat = %+v, want 3 bytes, made just now", got)
		}
		if png.Stat.Size != 3 {
			t.Errorf("held file's size after a rescan = %d, want 3", png.Stat.Size)
		}
		if got := app.Vault.GetFileByPath("c.md").Stat.Mtime; got != mtime.UnixMilli() {
			t.Errorf("Mtime = %d, want %d", got, mtime.UnixMilli())
		}
	})
}

func TestVault_Rename(t *testing.T) {
	files := map[string]string{
		"a/A.md":     "[[B]] [t](../n.md) [u](./sub/B.md)",
		"a/sub/B.md": "[[a/A]]",
		"a/pic.png":  "",
		"n.md":       "[[a/A]] [[B]] ![[a/pic.png]] [t](a/sub/B.md)",
	}
	tests := []struct {
		name   string
		rename func(*vault.App, obsidian.TAbstractFile, string) error
		want   map[string]string
	}{
		{
			"FileManager.RenameFile fixes links",
			func(app *vault.App, f obsidian.TAbstractFile, to string) error {
				return app.FileManager.RenameFile(f, to)
			},
			map[string]string{
				"x/y/A.md":     "[[B]] [t](../../n.md) [u](./sub/B.md)",
				"x/y/sub/B.md": "[[x/y/A]]",
				"x/y/pic.png":  "",
				"n.md":         "[[x/y/A]] [[B]] ![[x/y/pic.png]] [t](x/y/sub/B.md)",
			},
		},
		{
			"Vault.Rename leaves links alone",
			func(app *vault.App, f obsidian.TAbstractFile, to string) error { return app.Vault.Rename(f, to) },
			map[string]string{
				"x/y/A.md":     files["a/A.md"],
				"x/y/sub/B.md": files["a/sub/B.md"],
				"x/y/pic.png":  "",
				"n.md":         files["n.md"],
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, dir := openFiles(t, files)
			folder := app.Vault.GetFolderByPath("a")
			sub := app.Vault.GetFolderByPath("a/sub")
			note := app.Vault.GetFileByPath("a/sub/B.md")

			if err := tt.rename(app, folder, "x/y"); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, snapshot(t, dir)); diff != "" {
				t.Errorf("vault (-want +got):\n%s", diff)
			}
			if app.Vault.GetFolderByPath("x/y") != folder || app.Vault.GetFolderByPath("x/y/sub") != sub ||
				app.Vault.GetFileByPath("x/y/sub/B.md") != note {
				t.Fatal("held pointers were replaced")
			}
			if folder.Path != "x/y" || folder.Name != "y" || folder.Parent.Path != "x" {
				t.Errorf("folder = %q, %q in %q", folder.Path, folder.Name, folder.Parent.Path)
			}
			if note.Path != "x/y/sub/B.md" || note.Parent != sub {
				t.Errorf("note = %q in %q", note.Path, note.Parent.Path)
			}
			if app.Vault.GetFolderByPath("a") != nil {
				t.Error("GetFolderByPath(a) still finds the old folder")
			}
		})
	}

	spellings := []struct{ name, folder, to string }{
		{"into a folder spelled in another case", "b", "B/a.md"},
		{"into a folder spelled in another normal form", "caf\u00e9", "cafe\u0301/a.md"},
	}
	for _, tt := range spellings {
		t.Run(tt.name, func(t *testing.T) {
			app, _ := openFiles(t, map[string]string{"a.md": "", tt.folder + "/x.md": ""})
			f := app.Vault.GetFileByPath("a.md")
			if err := app.FileManager.RenameFile(f, tt.to); err != nil {
				t.Fatal(err)
			}
			if app.Vault.GetFileByPath(f.Path) != f {
				t.Errorf("held file at %q is not the vault's", f.Path)
			}
		})
	}

	t.Run("refuses a symlinked destination", func(t *testing.T) {
		app, dir := openFiles(t, map[string]string{"a/x.md": ""})
		if err := os.Symlink("a", filepath.Join(dir, "l")); err != nil {
			t.Fatal(err)
		}
		if err := app.Vault.Rename(app.Vault.GetFolderByPath("a"), "l/s/x"); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("Rename(a, l/s/x) = %v, want %v", err, fs.ErrInvalid)
		}
		if _, err := os.Stat(filepath.Join(dir, "a/s")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Stat(a/s) = %v, want nothing made", err)
		}
	})

	t.Run("stays usable when the rescan fails", func(t *testing.T) {
		app, dir := openFiles(t, map[string]string{"a/x.md": "", "locked.md": ""})
		locked := filepath.Join(dir, "locked.md")
		if err := os.WriteFile(locked, []byte("edited"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		err := app.Vault.Rename(app.Vault.GetFolderByPath("a"), "b")
		if !errors.Is(err, fs.ErrPermission) {
			t.Errorf("Rename(a, b) = %v, want %v", err, fs.ErrPermission)
		}
		want := []string{"b/x.md", "locked.md"}
		if diff := cmp.Diff(want, paths(app.Vault.GetMarkdownFiles())); diff != "" {
			t.Errorf("GetMarkdownFiles (-want +got):\n%s", diff)
		}
	})

	t.Run("a second rename after a failed rescan still fixes links", func(t *testing.T) {
		app, dir := openFiles(t, map[string]string{"a.md": "", "n.md": "[[a]]", "locked.md": ""})
		f := app.Vault.GetFileByPath("a.md")
		locked := filepath.Join(dir, "locked.md")
		if err := os.WriteFile(locked, []byte("edited"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		if err := app.FileManager.RenameFile(f, "b.md"); !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("RenameFile(b.md) = %v, want %v", err, fs.ErrPermission)
		}
		if err := os.Chmod(locked, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := app.FileManager.RenameFile(f, "c.md"); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"c.md": "", "n.md": "[[c]]", "locked.md": "edited"}
		if diff := cmp.Diff(want, snapshot(t, dir)); diff != "" {
			t.Errorf("vault (-want +got):\n%s", diff)
		}
	})

	t.Run("file keeps its pointer and takes its new name", func(t *testing.T) {
		app, _ := openFiles(t, map[string]string{"a.txt": ""})
		f := app.Vault.GetFileByPath("a.txt")
		if err := app.Vault.Rename(f, "d/b.md"); err != nil {
			t.Fatal(err)
		}
		if app.Vault.GetFileByPath("d/b.md") != f || f.Name != "b.md" || f.Basename != "b" || f.Extension != "md" {
			t.Errorf("file = %q, %q, %q, %q", f.Path, f.Name, f.Basename, f.Extension)
		}
	})

	refused := []struct {
		name, from, to string
		want           error
	}{
		{"into itself", "a", "a/sub/a", fs.ErrInvalid},
		{"onto a folder", "a", "d", fs.ErrExist},
		{"the root", "/", "r", fs.ErrInvalid},
		{"to a hidden name", "a", ".a", fs.ErrInvalid},
	}
	for _, tt := range refused {
		t.Run("refuses "+tt.name, func(t *testing.T) {
			app, dir := openFiles(t, map[string]string{"a/sub/B.md": "", "d/C.md": ""})
			before := snapshot(t, dir)
			err := app.Vault.Rename(app.Vault.GetAbstractFileByPath(tt.from), tt.to)
			if !errors.Is(err, tt.want) {
				t.Errorf("Rename(%q, %q) = %v, want %v", tt.from, tt.to, err, tt.want)
			}
			if diff := cmp.Diff(before, snapshot(t, dir)); diff != "" {
				t.Errorf("vault changed (-want +got):\n%s", diff)
			}
			if _, err := os.Stat(filepath.Join(dir, "a/sub/a")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("Stat(a/sub/a) = %v, want nothing made", err)
			}
		})
	}
}
