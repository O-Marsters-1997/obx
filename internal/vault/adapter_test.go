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

var adapterFiles = map[string]string{
	"a/One.md": "one", "a/sub/two.txt": "two", "b.md": "[[One]]", ".obsidian/app.json": "{}",
}

func openAdapter(t *testing.T, trash vault.SystemTrash) (obsidian.DataAdapter, *vault.App, string) {
	t.Helper()
	dir := writeFiles(t, adapterFiles)
	app := openWithTrash(t, dir, trash)
	return app.Vault.Adapter(), app, dir
}

func fileSystemAdapter(t *testing.T, a obsidian.DataAdapter) obsidian.FileSystemAdapter {
	t.Helper()
	f, ok := a.(obsidian.FileSystemAdapter)
	if !ok {
		t.Fatalf("%T is not a FileSystemAdapter", a)
	}
	return f
}

func TestAdapter(t *testing.T) {
	t.Run("reads by path", testAdapterReads)
	t.Run("changes by path", testAdapterChanges)
	t.Run("refuses", testAdapterRefuses)
}

func testAdapterReads(t *testing.T) {
	a, app, dir := openAdapter(t, &fakeTrash{})
	f := fileSystemAdapter(t, a)

	if got := a.GetName(); got != app.Vault.GetName() {
		t.Errorf("GetName = %q", got)
	}
	if got := f.GetBasePath(); got != dir {
		t.Errorf("GetBasePath = %q, want %q", got, dir)
	}
	if got, want := f.GetFullPath("a/One.md"), filepath.Join(dir, "a", "One.md"); got != want {
		t.Errorf("GetFullPath = %q, want %q", got, want)
	}
	if got, want := f.GetFilePath("b.md"), "file://"+filepath.ToSlash(dir)+"/b.md"; got != want {
		t.Errorf("GetFilePath = %q, want %q", got, want)
	}
	if got := f.GetFullPath("../x") + f.GetFilePath("../x"); got != "" {
		t.Errorf("paths outside the vault = %q, want empty", got)
	}
	if got, err := a.Read(".obsidian/app.json"); err != nil || got != "{}" {
		t.Errorf("Read = %q, %v", got, err)
	}
	if got, err := a.ReadBinary("a/One.md"); err != nil || string(got) != "one" {
		t.Errorf("ReadBinary = %q, %v", got, err)
	}

	lists := map[string]obsidian.ListedFiles{
		"/":         {Files: []string{"b.md"}, Folders: []string{".obsidian", "a"}},
		"a":         {Files: []string{"a/One.md"}, Folders: []string{"a/sub"}},
		".obsidian": {Files: []string{".obsidian/app.json"}},
	}
	for p, want := range lists {
		got, err := a.List(p)
		if diff := cmp.Diff(want, got); err != nil || diff != "" {
			t.Errorf("List(%q) err = %v (-want +got):\n%s", p, err, diff)
		}
	}

	for p, want := range map[string]string{"a": "folder", ".obsidian/app.json": "file", "no": "", "b.md/x": ""} {
		got, err := a.Stat(p)
		var kind string
		if got != nil {
			kind = got.Type
		}
		if err != nil || kind != want {
			t.Errorf("Stat(%q) type = %q, %v, want %q", p, kind, err, want)
		}
	}

	yes := true
	for _, tt := range []struct {
		path      string
		sensitive *bool
		want      bool
	}{
		{".obsidian/app.json", nil, true},
		{"a/One.md", &yes, true},
		{"a/one.md", &yes, false},
		{"/", &yes, true},
		{"no", nil, false},
	} {
		if got, err := a.Exists(tt.path, tt.sensitive); err != nil || got != tt.want {
			t.Errorf("Exists(%q) = %v, %v, want %v", tt.path, got, err, tt.want)
		}
	}

	local := filepath.Join(t.TempDir(), "x", "y")
	if err := vault.Mkdir(local); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(local); err != nil || !info.IsDir() {
		t.Errorf("Mkdir: %v, %v", info, err)
	}
	if got, err := vault.ReadLocalFile(filepath.Join(dir, "a", "One.md")); err != nil || string(got) != "one" {
		t.Errorf("ReadLocalFile = %q, %v", got, err)
	}
	if _, err := vault.ReadLocalFile(filepath.Join(local, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadLocalFile of nothing: %v", err)
	}
}

func testAdapterChanges(t *testing.T) {
	a, app, dir := openAdapter(t, &fakeTrash{dir: t.TempDir()})
	v := app.Vault
	one := v.GetFileByPath("a/One.md")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	must(a.Mkdir(".hidden/deep"))
	must(a.Write(".hidden/deep/n", "n", nil))
	must(a.WriteBinary("c.md", []byte("[[b]]"), nil))
	if diff := cmp.Diff(map[string]int{"b.md": 1}, app.MetadataCache.ResolvedLinks()["c.md"]); diff != "" {
		t.Errorf("links after write (-want +got):\n%s", diff)
	}
	must(a.Append("c.md", "!", nil))
	must(a.Append("new.md", "new", nil))
	must(a.AppendBinary(".obsidian/app.json", []byte("\n"), nil))
	if got, err := a.Process("b.md", func(s string) string { return s + "?" }, nil); err != nil || got != "[[One]]?" {
		t.Errorf("Process = %q, %v", got, err)
	}

	must(a.Rename("a/One.md", "a/sub/Uno.md"))
	if one.Path != "a/sub/Uno.md" || v.GetFileByPath(one.Path) != one {
		t.Errorf("renamed file = %q, not updated in place", one.Path)
	}
	must(a.Copy("a", ".hidden/a"))
	must(a.Copy(".hidden/deep/n", "d/n.md"))
	if v.GetFileByPath("d/n.md") == nil {
		t.Error("d/n.md is not indexed after Copy")
	}
	must(a.Remove("d/n.md"))
	must(a.Rmdir("d", false))
	must(a.Rmdir(".hidden/a", true))
	must(a.TrashLocal(".hidden"))
	must(a.TrashLocal("new.md"))
	if ok, err := a.TrashSystem("a"); !ok || err != nil {
		t.Errorf("TrashSystem = %v, %v", ok, err)
	}

	want := map[string]string{
		"b.md": "[[One]]?", "c.md": "[[b]]!", ".obsidian/app.json": "{}\n",
		".trash/.hidden/deep/n": "n", ".trash/new.md": "new",
	}
	if diff := cmp.Diff(want, snapshot(t, dir)); diff != "" {
		t.Errorf("vault (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"b.md", "c.md"}, paths(v.GetFiles())); diff != "" {
		t.Errorf("index (-want +got):\n%s", diff)
	}
}

func testAdapterRefuses(t *testing.T) {
	tests := []struct {
		name string
		call func(obsidian.DataAdapter) error
		want error
	}{
		{"read outside", func(a obsidian.DataAdapter) error { _, err := a.Read("../x"); return err }, fs.ErrInvalid},
		{"absolute path", func(a obsidian.DataAdapter) error { return a.Write("/etc/x", "", nil) }, fs.ErrInvalid},
		{"list outside", func(a obsidian.DataAdapter) error { _, err := a.List(".."); return err }, fs.ErrInvalid},
		{"exists outside", func(a obsidian.DataAdapter) error { _, err := a.Exists("../x", nil); return err }, fs.ErrInvalid},
		{"mkdir outside", func(a obsidian.DataAdapter) error { return a.Mkdir("../x") }, fs.ErrInvalid},
		{"rename outside", func(a obsidian.DataAdapter) error { return a.Rename("b.md", "../b.md") }, fs.ErrInvalid},
		{"copy outside", func(a obsidian.DataAdapter) error { return a.Copy("b.md", "a/../../b.md") }, fs.ErrInvalid},
		{"remove the root", func(a obsidian.DataAdapter) error { return a.Rmdir("/", true) }, fs.ErrInvalid},
		{"trash the root", func(a obsidian.DataAdapter) error { return a.TrashLocal("") }, fs.ErrInvalid},
		{"write over a link", func(a obsidian.DataAdapter) error { return a.Write("link.md", "x", nil) }, fs.ErrInvalid},
		{"remove a folder as a file", func(a obsidian.DataAdapter) error { return a.Remove("a") }, fs.ErrInvalid},
		{"rmdir a file", func(a obsidian.DataAdapter) error { return a.Rmdir("b.md", true) }, fs.ErrInvalid},
		{"rename over a file", func(a obsidian.DataAdapter) error { return a.Rename("b.md", "a/One.md") }, fs.ErrExist},
		{"copy over a file", func(a obsidian.DataAdapter) error { return a.Copy("b.md", "a/One.md") }, fs.ErrExist},
		{"copy into itself", func(a obsidian.DataAdapter) error { return a.Copy("a", "a/sub/a") }, fs.ErrInvalid},
		{"trash nothing", func(a obsidian.DataAdapter) error { _, err := a.TrashSystem("no"); return err }, fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, _, dir := openAdapter(t, &fakeTrash{})
			if err := os.Symlink("b.md", filepath.Join(dir, "link.md")); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, dir)
			if err := tt.call(a); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if diff := cmp.Diff(before, snapshot(t, dir)); diff != "" {
				t.Errorf("vault changed (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("a copy that a link would turn into itself", func(t *testing.T) {
		a, _, dir := openAdapter(t, &fakeTrash{})
		for link, target := range map[string]string{"from": "a", "into": "a/sub", "self": "."} {
			if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
				t.Fatal(err)
			}
		}
		for from, to := range map[string]string{"from": "a/sub/c", "a": "into/c", "self": "c"} {
			if err := a.Copy(from, to); !errors.Is(err, fs.ErrInvalid) {
				t.Errorf("Copy(%q, %q) = %v, want %v", from, to, err, fs.ErrInvalid)
			}
		}
	})

	t.Run("a differently cased name still updates the held file", func(t *testing.T) {
		a, app, _ := openAdapter(t, &fakeTrash{})
		if ok, err := a.Exists("a/one.md", nil); err != nil || !ok {
			t.Skip("the file system is case-sensitive")
		}
		one := app.Vault.GetFileByPath("a/One.md")
		if err := a.Rename("A/one.md", "a/Two.md"); err != nil {
			t.Fatal(err)
		}
		if one.Path != "a/Two.md" {
			t.Errorf("held file = %q, want a/Two.md", one.Path)
		}
	})

	t.Run("a second dotfile in the trash keeps its name", func(t *testing.T) {
		a, _, dir := openAdapter(t, &fakeTrash{})
		for _, content := range []string{"1", "2"} {
			if err := a.Write(".env", content, nil); err != nil {
				t.Fatal(err)
			}
			if err := a.TrashLocal(".env"); err != nil {
				t.Fatal(err)
			}
		}
		if got := snapshot(t, dir)[".trash/.env 1"]; got != "2" {
			t.Errorf(".trash/.env 1 = %q, want %q", got, "2")
		}
	})

	t.Run("a link that leaves the vault", func(t *testing.T) {
		a, _, dir := openAdapter(t, &fakeTrash{dir: t.TempDir()})
		outside := writeFiles(t, map[string]string{"secret": "s"})
		if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil {
			t.Fatal(err)
		}
		calls := map[string]func() error{
			"Read":        func() error { _, err := a.Read("out/secret"); return err },
			"Write":       func() error { return a.Write("out/x", "x", nil) },
			"Copy":        func() error { return a.Copy("out/secret", "in") },
			"Remove":      func() error { return a.Remove("out/secret") },
			"TrashSystem": func() error { _, err := a.TrashSystem("out/secret"); return err },
		}
		for name, call := range calls {
			if err := call(); err == nil {
				t.Errorf("%s through the link: no error", name)
			}
		}
		if diff := cmp.Diff(map[string]string{"secret": "s"}, snapshot(t, outside)); diff != "" {
			t.Errorf("outside (-want +got):\n%s", diff)
		}
	})
}
