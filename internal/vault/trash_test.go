package vault_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
	"github.com/O-Marsters-1997/obx/internal/vault"
)

type fakeTrash struct{ dir string }

func (f *fakeTrash) Trash(absolutePath string) (bool, error) {
	if f.dir == "" {
		return false, nil
	}
	return true, os.Rename(absolutePath, filepath.Join(f.dir, filepath.Base(absolutePath)))
}

type failingTrash struct{ err error }

func (f failingTrash) Trash(string) (bool, error) { return false, f.err }

var trashable = map[string]string{
	"a/One.md": "one", "a/.keep": "k", "b.md": "b", ".trash/b.md": "older", ".trash/a/x": "x",
}

func openTrash(t *testing.T, trash vault.SystemTrash) (*vault.App, string) {
	t.Helper()
	dir := writeFiles(t, trashable)
	return openWithTrash(t, dir, trash), dir
}

func TestVault_Trash(t *testing.T) {
	trashedFile := map[string]string{
		"a/One.md": "one", "a/.keep": "k", ".trash/b.md": "older", ".trash/a/x": "x", ".trash/b 1.md": "b",
	}
	tests := []struct {
		name, path string
		system     bool
		want       map[string]string
	}{
		{"local file takes a free name", "b.md", false, trashedFile},
		{"refused by the system", "b.md", true, trashedFile},
		{"folder", "a", false, map[string]string{
			"b.md": "b", ".trash/b.md": "older", ".trash/a/x": "x", ".trash/a 1/One.md": "one", ".trash/a 1/.keep": "k",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, dir := openTrash(t, &fakeTrash{})
			if err := app.Vault.Trash(app.Vault.GetAbstractFileByPath(tt.path), tt.system); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, snapshot(t, dir)); diff != "" {
				t.Errorf("vault (-want +got):\n%s", diff)
			}
			if got := app.Vault.GetAbstractFileByPath(tt.path); got != nil {
				t.Errorf("GetAbstractFileByPath(%q) = %v after Trash", tt.path, got)
			}
		})
	}

	t.Run("system trash takes it", func(t *testing.T) {
		bin := t.TempDir()
		app, _ := openTrash(t, &fakeTrash{dir: bin})
		if err := app.Vault.Trash(app.Vault.GetAbstractFileByPath("a"), true); err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(map[string]string{"a/One.md": "one", "a/.keep": "k"}, snapshot(t, bin)); diff != "" {
			t.Errorf("trash (-want +got):\n%s", diff)
		}
		if app.Vault.GetFileByPath("a/One.md") != nil {
			t.Error("a/One.md is still indexed")
		}
	})

	t.Run("refuses the root and a path outside the vault", func(t *testing.T) {
		app, dir := openTrash(t, &fakeTrash{dir: t.TempDir()})
		before := snapshot(t, dir)
		outside := &obsidian.TFile{AbstractFile: obsidian.AbstractFile{Path: "../x.md"}}
		for _, tt := range []struct {
			file obsidian.TAbstractFile
			want error
		}{{app.Vault.GetRoot(), fs.ErrInvalid}, {outside, fs.ErrNotExist}} {
			if err := app.Vault.Trash(tt.file, true); !errors.Is(err, tt.want) {
				t.Errorf("Trash(%s) = %v, want %v", tt.file.Abstract().Path, err, tt.want)
			}
		}
		if diff := cmp.Diff(before, snapshot(t, dir)); diff != "" {
			t.Errorf("vault changed (-want +got):\n%s", diff)
		}
	})
}

func TestFileManager_TrashFile(t *testing.T) {
	broken := errors.New("broken")
	tests := []struct {
		name    string
		trash   vault.SystemTrash
		want    bool
		wantErr error
		stays   bool
	}{
		{"taken", &fakeTrash{dir: t.TempDir()}, true, nil, false},
		{"refused", &fakeTrash{}, false, nil, true},
		{"failed", failingTrash{broken}, false, broken, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, dir := openTrash(t, tt.trash)
			got, err := app.FileManager.TrashFile(app.Vault.GetFileByPath("b.md"))
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Errorf("TrashFile = %v, %v, want %v, %v", got, err, tt.want, tt.wantErr)
			}
			files := snapshot(t, dir)
			if _, stays := files["b.md"]; stays != tt.stays {
				t.Errorf("b.md on disk = %v, want %v", stays, tt.stays)
			}
			if files[".trash/b.md"] != "older" || len(files) > len(trashable) {
				t.Errorf("local trash was used: %v", files)
			}
		})
	}
}

func TestVault_Delete(t *testing.T) {
	force := true
	tests := []struct {
		name, path string
		force      *bool
		want       map[string]string
		wantErr    error
	}{
		{"file", "b.md", nil, map[string]string{"a/One.md": "one", "a/.keep": "k", ".trash/b.md": "older", ".trash/a/x": "x"}, nil},
		{"folder with hidden children", "a", nil, trashable, fs.ErrInvalid},
		{"forced", "a", &force, map[string]string{"b.md": "b", ".trash/b.md": "older", ".trash/a/x": "x"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, dir := openTrash(t, &fakeTrash{})
			err := app.Vault.Delete(app.Vault.GetAbstractFileByPath(tt.path), tt.force)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Delete(%q) = %v, want %v", tt.path, err, tt.wantErr)
			}
			if diff := cmp.Diff(tt.want, snapshot(t, dir)); diff != "" {
				t.Errorf("vault (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("folder without hidden children", func(t *testing.T) {
		app, dir := openFiles(t, map[string]string{"a/b/c.md": "", "d.md": "d"})
		if err := app.Vault.Delete(app.Vault.GetFolderByPath("a"), nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "a")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Stat(a) = %v, want %v", err, fs.ErrNotExist)
		}
		if app.Vault.GetFolderByPath("a/b") != nil {
			t.Error("a/b is still indexed")
		}
	})
}
