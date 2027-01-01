package vault_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/events"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
	"github.com/O-Marsters-1997/obx/internal/vault"
)

func record(app *vault.App) *[]string {
	log := &[]string{}
	add := func(s string) { *log = append(*log, s) }
	app.Vault.OnCreate(func(f obsidian.TAbstractFile) { add("create " + f.Abstract().Path) })
	app.Vault.OnModify(func(f obsidian.TAbstractFile) { add("modify " + f.Abstract().Path) })
	app.Vault.OnDelete(func(f obsidian.TAbstractFile) { add("delete " + f.Abstract().Path) })
	app.Vault.OnRename(func(f obsidian.TAbstractFile, old string) { add("rename " + old + " " + f.Abstract().Path) })
	app.MetadataCache.OnChanged(func(f *obsidian.TFile, data string, cache *obsidian.CachedMetadata) {
		if cache == nil || cache != app.MetadataCache.GetFileCache(f) {
			add("stale cache")
		}
		add("changed " + f.Path + " " + data)
	})
	app.MetadataCache.OnDeleted(func(f *obsidian.TFile, previous *obsidian.CachedMetadata) {
		if previous != nil {
			add("deleted " + f.Path + " with cache")
			return
		}
		add("deleted " + f.Path)
	})
	app.MetadataCache.OnResolve(func(f *obsidian.TFile) { add("resolve " + f.Path) })
	app.MetadataCache.OnResolved(func() { add("resolved") })
	return log
}

func readOnly(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Error(err)
		}
	})
}

func TestEvents(t *testing.T) {
	files := map[string]string{"a/One.md": "one", "b.md": "[[One]]", "c.png": "png"}
	tests := []struct {
		name string
		act  func(app *vault.App) error
		want []string
	}{
		{"create", func(app *vault.App) error {
			_, err := app.Vault.Create("a/Two.md", "two", nil)
			return err
		}, []string{"create a/Two.md", "changed a/Two.md two", "resolve a/Two.md", "resolved"}},
		{"create folder", func(app *vault.App) error {
			_, err := app.Vault.CreateFolder("d")
			return err
		}, []string{"create d"}},
		{"copy", func(app *vault.App) error {
			_, err := app.Vault.Copy(app.Vault.GetFileByPath("c.png"), "d.png")
			return err
		}, []string{"create d.png", "resolved"}},
		{"modify", func(app *vault.App) error {
			return app.Vault.Modify(app.Vault.GetFileByPath("b.md"), "[[two]]", nil)
		}, []string{"modify b.md", "changed b.md [[two]]", "resolve b.md", "resolved"}},
		{"modify an attachment", func(app *vault.App) error {
			return app.Vault.Modify(app.Vault.GetFileByPath("c.png"), "gnp", nil)
		}, []string{"modify c.png", "resolved"}},
		{"unchanged content", func(app *vault.App) error {
			return app.Vault.Modify(app.Vault.GetFileByPath("b.md"), "[[One]]", nil)
		}, []string{}},
		{"rename with link updates", func(app *vault.App) error {
			return app.FileManager.RenameFile(app.Vault.GetFileByPath("a/One.md"), "a/Uno.md")
		}, []string{
			"rename a/One.md a/Uno.md", "modify b.md", "changed b.md [[Uno]]", "resolve b.md", "resolved",
		}},
		{"rename folder", func(app *vault.App) error {
			return app.Vault.Rename(app.Vault.GetFolderByPath("a"), "z")
		}, []string{"rename a z", "rename a/One.md z/One.md", "resolved"}},
		{"delete folder", func(app *vault.App) error {
			force := true
			return app.Vault.Delete(app.Vault.GetFolderByPath("a"), &force)
		}, []string{"delete a/One.md", "delete a", "deleted a/One.md with cache", "resolved"}},
		{"trash", func(app *vault.App) error {
			return app.Vault.Trash(app.Vault.GetFileByPath("c.png"), false)
		}, []string{"delete c.png", "deleted c.png", "resolved"}},
		{"adapter write", func(app *vault.App) error {
			return app.Vault.Adapter().Write("b.md", "new", nil)
		}, []string{"modify b.md", "changed b.md new", "resolve b.md", "resolved"}},
		{"adapter rename", func(app *vault.App) error {
			return app.Vault.Adapter().Rename("c.png", "d.png")
		}, []string{"rename c.png d.png", "resolved"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, _ := openFiles(t, files)
			log := record(app)
			if err := tt.act(app); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, *log); diff != "" {
				t.Errorf("events (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("unloading a component ends its subscriptions", func(t *testing.T) {
		app, _ := openFiles(t, files)
		calls := 0
		c := events.NewComponent(events.Hooks{})
		c.Load()
		c.RegisterEvent(app.Vault.OnCreate(func(obsidian.TAbstractFile) { calls++ }))
		c.RegisterEvent(app.MetadataCache.OnResolved(func() { calls++ }))
		c.Unload()
		if _, err := app.Vault.Create("x.md", "", nil); err != nil {
			t.Fatal(err)
		}
		if calls != 0 {
			t.Errorf("calls = %d after Unload, want 0", calls)
		}
	})
	t.Run("a subscriber may change the vault", func(t *testing.T) {
		app, _ := openFiles(t, files)
		app.Vault.OnCreate(func(f obsidian.TAbstractFile) {
			if err := app.Vault.Delete(f, nil); err != nil {
				t.Error(err)
			}
		})
		log := record(app)
		if _, err := app.Vault.Create("x.md", "x", nil); err != nil {
			t.Fatal(err)
		}
		want := []string{
			"create x.md", "stale cache", "changed x.md x", "resolve x.md", "resolved",
			"delete x.md", "deleted x.md with cache", "resolved",
		}
		if diff := cmp.Diff(want, *log); diff != "" {
			t.Errorf("events (-want +got):\n%s", diff)
		}
	})
	t.Run("a subscriber may turn a new note into another file", func(t *testing.T) {
		app, _ := openFiles(t, files)
		app.Vault.OnCreate(func(f obsidian.TAbstractFile) {
			if err := app.Vault.Rename(f, "x.txt"); err != nil {
				t.Error(err)
			}
		})
		changed := 0
		app.MetadataCache.OnChanged(func(*obsidian.TFile, string, *obsidian.CachedMetadata) { changed++ })
		if _, err := app.Vault.Create("x.md", "x", nil); err != nil {
			t.Fatal(err)
		}
		if changed != 1 {
			t.Errorf("changed = %d, want 1", changed)
		}
	})
	t.Run("a panicking subscriber does not hold back later events", func(t *testing.T) {
		app, _ := openFiles(t, files)
		log := record(app)
		app.Vault.OnCreate(func(obsidian.TAbstractFile) { panic("boom") })
		func() {
			defer func() {
				if r := recover(); r != "boom" {
					t.Errorf("recover() = %v, want boom", r)
				}
			}()
			_, err := app.Vault.Create("x.png", "x", nil)
			t.Errorf("Create returned %v, want a panic", err)
		}()
		want := []string{"create x.png", "resolved"}
		if diff := cmp.Diff(want, *log); diff != "" {
			t.Errorf("events (-want +got):\n%s", diff)
		}
	})
	t.Run("a failed rename announces nothing, then or later", func(t *testing.T) {
		app, dir := openFiles(t, map[string]string{"a.md": "a", "b.md": "[[a]]", "z/c.md": "[[a]]"})
		readOnly(t, filepath.Join(dir, "z"))
		log := record(app)
		if err := app.FileManager.RenameFile(app.Vault.GetFileByPath("a.md"), "d.md"); err == nil {
			t.Fatal("RenameFile succeeded, want an error")
		}
		if _, err := app.Vault.CreateFolder("e"); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff([]string{"create e"}, *log); diff != "" {
			t.Errorf("events (-want +got):\n%s", diff)
		}
	})
	t.Run("a partial delete announces what went", func(t *testing.T) {
		app, dir := openFiles(t, map[string]string{"d/a.png": "a", "d/sub/b.png": "b"})
		readOnly(t, filepath.Join(dir, "d", "sub"))
		log := record(app)
		force := true
		if err := app.Vault.Delete(app.Vault.GetFolderByPath("d"), &force); err == nil {
			t.Fatal("Delete succeeded, want an error")
		}
		want := []string{"delete d/a.png", "deleted d/a.png", "resolved"}
		if diff := cmp.Diff(want, *log); diff != "" {
			t.Errorf("events (-want +got):\n%s", diff)
		}
	})
}
