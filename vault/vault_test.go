package vault_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/api"
	"github.com/O-Marsters-1997/obx/vault"
)

const mockVault = "../testdata/vault"

func open(t *testing.T, dir string) *vault.App {
	t.Helper()
	app, err := vault.Open(dir)
	if err != nil {
		t.Fatalf("Open(%q): %v", dir, err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("Close: %v", err)
		}
	})
	return app
}

func openCopy(t *testing.T) (*vault.App, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(mockVault)); err != nil {
		t.Fatalf("copy vault: %v", err)
	}
	return open(t, dir), dir
}

func openFiles(t *testing.T, files map[string]string) (*vault.App, string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return open(t, dir), dir
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(filepath.Join(dir, p))
		out[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatalf("read vault: %v", err)
	}
	return out
}

func paths(files []*api.TFile) []string {
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func TestMockVaultReads(t *testing.T) {
	data, err := os.ReadFile("../testdata/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Files         int
		MarkdownFiles int `json:"markdown_files"`
		Queries       []struct {
			Filter, Tag string
			Want        []string
		}
		Backlinks   map[string][]string
		Broken      []api.BrokenLink
		ParseErrors []string `json:"parse_errors"`
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	app := open(t, mockVault)

	if got := len(app.Vault.GetFiles()); got != want.Files {
		t.Errorf("GetFiles() = %d files, want %d", got, want.Files)
	}
	if got := len(app.Vault.GetMarkdownFiles()); got != want.MarkdownFiles {
		t.Errorf("GetMarkdownFiles() = %d files, want %d", got, want.MarkdownFiles)
	}
	for _, tt := range want.Queries {
		t.Run("query "+tt.Filter+tt.Tag, func(t *testing.T) {
			var q api.Query
			if tt.Tag != "" {
				q.Tags = []string{tt.Tag}
			}
			if tt.Filter != "" {
				f, err := vault.ParseFilter(tt.Filter)
				if err != nil {
					t.Fatal(err)
				}
				q.Filters = []api.Filter{f}
			}
			if diff := cmp.Diff(tt.Want, paths(app.Query(q))); diff != "" {
				t.Errorf("Query (-want +got):\n%s", diff)
			}
		})
	}
	for target, sources := range want.Backlinks {
		t.Run("backlinks "+target, func(t *testing.T) {
			if diff := cmp.Diff(sources, paths(app.Backlinks(app.Vault.GetFileByPath(target)))); diff != "" {
				t.Errorf("Backlinks (-want +got):\n%s", diff)
			}
		})
	}
	if diff := cmp.Diff(want.Broken, app.Broken()); diff != "" {
		t.Errorf("Broken (-want +got):\n%s", diff)
	}
	var failed []string
	for _, e := range app.ParseErrors() {
		failed = append(failed, e.File)
	}
	if diff := cmp.Diff(want.ParseErrors, failed); diff != "" {
		t.Errorf("ParseErrors (-want +got):\n%s", diff)
	}
	if got := app.MetadataCache.GetCache("notes/Broken.md"); got != nil {
		t.Errorf("GetCache(notes/Broken.md) = %v, want nil", got)
	}
}

func TestMetadataCache_GetFirstLinkpathDest(t *testing.T) {
	app, _ := openFiles(t, map[string]string{
		"a/One.md": "", "a/Dup.md": "", "b/Dup.md": "", "b/pic.png": "", "v1.2.md": "",
	})
	tests := []struct{ name, link, source, want string }{
		{"unique name", "One", "b/Dup.md", "a/One.md"},
		{"ignores case", "one", "b/Dup.md", "a/One.md"},
		{"path from root", "a/Dup", "b/Dup.md", "a/Dup.md"},
		{"ambiguous", "Dup", "a/One.md", ""},
		{"relative", "../b/Dup.md", "a/One.md", "b/Dup.md"},
		{"attachment", "pic.png", "a/One.md", "b/pic.png"},
		{"dot in name", "v1.2", "a/One.md", "v1.2.md"},
		{"missing", "Nope", "a/One.md", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if f := app.MetadataCache.GetFirstLinkpathDest(tt.link, tt.source); f != nil {
				got = f.Path
			}
			if got != tt.want {
				t.Errorf("GetFirstLinkpathDest(%q, %q) = %q, want %q", tt.link, tt.source, got, tt.want)
			}
		})
	}
}

func TestMetadataCache_FileToLinktext(t *testing.T) {
	app := open(t, mockVault)
	keep := false
	tests := []struct {
		name, path string
		omit       *bool
		want       string
	}{
		{"unique", "projects/Alpha.md", nil, "Alpha"},
		{"not unique", "projects/Index.md", nil, "projects/Index"},
		{"keeps extension", "projects/Alpha.md", &keep, "Alpha.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := app.MetadataCache.FileToLinktext(app.Vault.GetFileByPath(tt.path), "", tt.omit)
			if got != tt.want {
				t.Errorf("FileToLinktext(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestMetadataCache_GetFileCache(t *testing.T) {
	t.Run("mock note", func(t *testing.T) {
		app := open(t, mockVault)
		got := app.MetadataCache.GetFileCache(app.Vault.GetFileByPath("projects/Alpha.md"))
		if len(got.Links) != 2 {
			t.Fatalf("got %d links, want 2", len(got.Links))
		}
		if diff := cmp.Diff(api.Loc{Line: 7, Col: 33, Offset: 128}, got.Links[1].Position.Start); diff != "" {
			t.Errorf("position of %s (-want +got):\n%s", got.Links[1].Original, diff)
		}
		if d := got.Links[0].DisplayText; d == nil || *d != "the beta" {
			t.Errorf("display text = %v, want the beta", d)
		}
		if len(got.FrontmatterLinks) != 1 || got.FrontmatterLinks[0].Key != "owner" {
			t.Errorf("frontmatter links = %v, want one under owner", got.FrontmatterLinks)
		}
		if len(got.Headings) != 1 || got.Headings[0].Heading != "Notes" || got.Headings[0].Level != 2 {
			t.Errorf("headings = %v, want Notes at level 2", got.Headings)
		}
		want := api.FrontMatterCache{
			"status": "active", "priority": 2, "done": false, "tags": []any{"work"}, "owner": "[[Zoe]]",
		}
		if diff := cmp.Diff(want, got.Frontmatter); diff != "" {
			t.Errorf("frontmatter (-want +got):\n%s", diff)
		}
	})
	t.Run("positions count UTF-16 units", func(t *testing.T) {
		app, _ := openFiles(t, map[string]string{"n.md": "é\n😀é [[x]]"})
		got := app.MetadataCache.GetCache("n.md").Links[0].Position.Start
		if diff := cmp.Diff(api.Loc{Line: 1, Col: 4, Offset: 6}, got); diff != "" {
			t.Errorf("position (-want +got):\n%s", diff)
		}
	})
	t.Run("links and tags in code are ignored", func(t *testing.T) {
		app, _ := openFiles(t, map[string]string{
			"n.md": "``[[a]] ` #a``\n\n~~~\n[[b]] #b\n~~~\n\n    [[c]] #c\n\n[x](https://e.com#d) #123 [[real]] #tag/sub\n",
		})
		got := app.MetadataCache.GetCache("n.md")
		if len(got.Links) != 1 || got.Links[0].Link != "real" {
			t.Errorf("links = %v, want only real", got.Links)
		}
		if len(got.Tags) != 1 || got.Tags[0].Tag != "#tag/sub" {
			t.Errorf("tags = %v, want only #tag/sub", got.Tags)
		}
	})
}

func TestFileManager_RenameFile(t *testing.T) {
	t.Run("mock vault", func(t *testing.T) {
		app, dir := openCopy(t)
		want := snapshot(t, dir)
		alpha := app.Vault.GetFileByPath("projects/Alpha.md")

		changes, err := app.PlanRename(alpha, "archive/Omega.md")
		if err != nil {
			t.Fatal(err)
		}
		wantChanges := []api.LinkChange{
			{File: "notes/Traps.md", Line: 3, Before: "[Alpha](projects/Alpha.md)", After: "[Alpha](archive/Omega.md)"},
			{File: "people/Zoe.md", Line: 3, Before: "[[projects/Alpha]]", After: "[[archive/Omega]]"},
			{File: "projects/Beta.md", Line: 11, Before: "[[Alpha]]", After: "[[Omega]]"},
		}
		if diff := cmp.Diff(wantChanges, changes); diff != "" {
			t.Errorf("PlanRename (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(want, snapshot(t, dir)); diff != "" {
			t.Fatalf("PlanRename wrote to the vault (-want +got):\n%s", diff)
		}

		if err := app.FileManager.RenameFile(alpha, "archive/Omega.md"); err != nil {
			t.Fatal(err)
		}
		want["archive/Omega.md"] = want["projects/Alpha.md"]
		delete(want, "projects/Alpha.md")
		want["notes/Traps.md"] = "# Traps\n\nA Markdown link to [Alpha](archive/Omega.md).\n\nInline code is not a link: `[[Beta]]`.\n\n```md\n[[Alpha]] and #notatag stay as they are\n```\n\n![[diagram.png]]\n"
		want["people/Zoe.md"] = "# Zoe\n\nOwns [[archive/Omega]]. Wrote up [[Missing note]] once.\n"
		want["projects/Beta.md"] = "---\nstatus: paused\npriority: 1\ntags:\n  - work\n---\n# Beta\n\n## Scope\n\nFeeds back into [[Omega]].\n"
		if diff := cmp.Diff(want, snapshot(t, dir)); diff != "" {
			t.Errorf("vault after rename (-want +got):\n%s", diff)
		}
	})

	tests := []struct {
		name, from, to string
		files, want    map[string]string
	}{
		{
			"keeps heading, alias, escaped pipe and embed", "A.md", "B.md",
			map[string]string{"A.md": "", "n.md": "[[A#h|x]] | [[A\\|y]] ![[A]] [t](A.md#h) [t](<A.md>)"},
			map[string]string{"B.md": "", "n.md": "[[B#h|x]] | [[B\\|y]] ![[B]] [t](B.md#h) [t](<B.md>)"},
		},
		{
			"escapes spaces in Markdown links", "A.md", "B (1).md",
			map[string]string{"A.md": "", "n.md": "[t](A.md)"},
			map[string]string{"B (1).md": "", "n.md": "[t](B%20%281%29.md)"},
		},
		{
			"quoted frontmatter link", "A.md", "It's.md",
			map[string]string{"A.md": "", "n.md": "---\né: x\nr: ['[[A]]', \"[[A]]\"]\n---\n"},
			map[string]string{"It's.md": "", "n.md": "---\né: x\nr: ['[[It''s]]', \"[[It's]]\"]\n---\n"},
		},
		{
			"name taken elsewhere falls back to the path", "a/A.md", "a/B.md",
			map[string]string{"a/A.md": "", "b/B.md": "", "n.md": "[[A]] [[B]]"},
			map[string]string{"a/B.md": "", "b/B.md": "", "n.md": "[[a/B]] [[b/B]]"},
		},
		{
			"moving a note fixes its own relative and self links", "a/A.md", "b/c/Z.md",
			map[string]string{"a/A.md": "[t](./B.md) [[A#h]]", "a/B.md": "[t](./A.md)"},
			map[string]string{"b/c/Z.md": "[t](../../a/B.md) [[Z#h]]", "a/B.md": "[t](../b/c/Z.md)"},
		},
		{
			"moving without renaming leaves short links alone", "A.md", "x/A.md",
			map[string]string{"A.md": "", "n.md": "[[A]]"},
			map[string]string{"x/A.md": "", "n.md": "[[A]]"},
		},
		{
			"links in notes with invalid frontmatter", "A.md", "B.md",
			map[string]string{"A.md": "", "n.md": "---\nx: [\n---\n[[A]]"},
			map[string]string{"B.md": "", "n.md": "---\nx: [\n---\n[[B]]"},
		},
		{
			"case only", "note.md", "Note.md",
			map[string]string{"note.md": "x"},
			map[string]string{"Note.md": "x"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, dir := openFiles(t, tt.files)
			if err := app.FileManager.RenameFile(app.Vault.GetFileByPath(tt.from), tt.to); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, snapshot(t, dir)); diff != "" {
				t.Errorf("vault (-want +got):\n%s", diff)
			}
		})
	}

	refused := []struct {
		name, to string
		want     error
	}{
		{"existing file", "projects/Beta.md", fs.ErrExist},
		{"outside the vault", "../Alpha.md", fs.ErrInvalid},
		{"hidden folder", ".trash/Alpha.md", fs.ErrInvalid},
		{"loses its extension", "Alpha.txt", fs.ErrInvalid},
	}
	for _, tt := range refused {
		t.Run("refuses "+tt.name, func(t *testing.T) {
			app, dir := openCopy(t)
			before := snapshot(t, dir)
			err := app.FileManager.RenameFile(app.Vault.GetFileByPath("projects/Alpha.md"), tt.to)
			if !errors.Is(err, tt.want) {
				t.Errorf("RenameFile(%q) = %v, want %v", tt.to, err, tt.want)
			}
			if diff := cmp.Diff(before, snapshot(t, dir)); diff != "" {
				t.Errorf("vault changed (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("refuses when a linking note changed on disk", func(t *testing.T) {
		app, dir := openCopy(t)
		if err := os.WriteFile(filepath.Join(dir, "people/Zoe.md"), []byte("edited elsewhere"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, dir)
		if err := app.FileManager.RenameFile(app.Vault.GetFileByPath("projects/Alpha.md"), "Omega.md"); err == nil {
			t.Error("RenameFile = nil, want an error")
		}
		if diff := cmp.Diff(before, snapshot(t, dir)); diff != "" {
			t.Errorf("vault changed (-want +got):\n%s", diff)
		}
	})

	t.Run("puts everything back when a write fails", func(t *testing.T) {
		app, dir := openFiles(t, map[string]string{
			"a/A.md": "[[A#self]]", "b/n.md": "[[A]]", "locked/n.md": "[[A]]",
		})
		before := snapshot(t, dir)
		locked := filepath.Join(dir, "locked")
		if err := os.Chmod(locked, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(locked, 0o755); err != nil {
				t.Error(err)
			}
		})
		if err := app.FileManager.RenameFile(app.Vault.GetFileByPath("a/A.md"), "a/B.md"); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("RenameFile = %v, want %v", err, fs.ErrPermission)
		}
		if diff := cmp.Diff(before, snapshot(t, dir)); diff != "" {
			t.Errorf("vault changed (-want +got):\n%s", diff)
		}
	})
}

func TestFileManager_ProcessFrontMatter(t *testing.T) {
	tests := []struct {
		name, in, want string
		edit           func(map[string]any)
	}{
		{
			"keeps comments, list style and order",
			"---\nstatus: active # why\ntags: [a,  b]\nx: 'q'\n---\nbody\n",
			"---\nstatus: paused # why\ntags: [a,  b]\nx: 'z'\n---\nbody\n",
			func(m map[string]any) { m["status"], m["x"] = "paused", "z" },
		},
		{
			"adds, removes and replaces blocks",
			"---\na: 1\n# about b\nb:\n  - x\n  - y\n\n# about c\nc: |\n  text\nd: 2\n---\n",
			"---\na: 1\n# about b\nb:\n    - z\n\n# about c\nd: 2\ne: true\n---\n",
			func(m map[string]any) { m["b"], m["e"] = []any{"z"}, true; delete(m, "c") },
		},
		{"no frontmatter", "body", "---\na: 1\n---\nbody", func(m map[string]any) { m["a"] = 1 }},
		{"no change", "---\na:   1\n---\n", "---\na:   1\n---\n", func(map[string]any) {}},
		{"empty value", "---\na:\nb: 1\n---\n", "---\na: x\nb: 1\n---\n", func(m map[string]any) { m["a"] = "x" }},
		{"CRLF", "---\r\na: 1\r\n---\r\n", "---\r\na: 2\r\nb: x\r\n---\r\n", func(m map[string]any) { m["a"], m["b"] = 2, "x" }},
		{"dates stay plain", "---\nd: 2026-01-02\n---\n", "---\nd: 2026-02-03\n---\n", func(m map[string]any) { m["d"] = "2026-02-03" }},
		{"quotes what YAML would misread", "---\na: b\n---\n", "---\na: \"true\"\n---\n", func(m map[string]any) { m["a"] = "true" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app, dir := openFiles(t, map[string]string{"n.md": tt.in})
			err := app.FileManager.ProcessFrontMatter(app.Vault.GetFileByPath("n.md"), func(fm any) {
				tt.edit(fm.(map[string]any))
			}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tt.want, snapshot(t, dir)["n.md"]); diff != "" {
				t.Errorf("note (-want +got):\n%s", diff)
			}
		})
	}
	t.Run("invalid frontmatter is left alone", func(t *testing.T) {
		app, dir := openCopy(t)
		before := snapshot(t, dir)
		err := app.FileManager.ProcessFrontMatter(app.Vault.GetFileByPath("notes/Broken.md"), func(any) {}, nil)
		if err == nil {
			t.Error("ProcessFrontMatter = nil, want an error")
		}
		if diff := cmp.Diff(before, snapshot(t, dir)); diff != "" {
			t.Errorf("vault changed (-want +got):\n%s", diff)
		}
	})
}

func TestVault_Reads(t *testing.T) {
	app, dir := openFiles(t, map[string]string{"a/One.md": "caf\u00e9", "pic.png": "\x89PNG\x00"})

	if got, want := app.Vault.GetName(), filepath.Base(dir); got != want {
		t.Errorf("GetName() = %q, want %q", got, want)
	}
	text, err := app.Vault.Read(app.Vault.GetFileByPath("a/One.md"))
	if err != nil || text != "caf\u00e9" {
		t.Errorf("Read(a/One.md) = %q, %v, want %q", text, err, "caf\u00e9")
	}
	data, err := app.Vault.ReadBinary(app.Vault.GetFileByPath("pic.png"))
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]byte("\x89PNG\x00"), data); diff != "" {
		t.Errorf("ReadBinary(pic.png) (-want +got):\n%s", diff)
	}
	if _, err := app.Vault.Read(&api.TFile{Path: "gone.md"}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read(gone.md) = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestVault_GetAbstractFileByPath(t *testing.T) {
	app, _ := openFiles(t, map[string]string{"a/One.md": ""})
	tests := []struct {
		name, path string
		want       api.TAbstractFile
	}{
		{"file", "a/One.md", &api.TFile{Path: "a/One.md", Name: "One.md", Basename: "One", Extension: "md"}},
		{"folder", "a", &api.TFolder{Path: "a", Name: "a"}},
		{"root", "/", &api.TFolder{Path: "/"}},
		{"missing", "b", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if diff := cmp.Diff(tt.want, app.Vault.GetAbstractFileByPath(tt.path)); diff != "" {
				t.Errorf("GetAbstractFileByPath(%q) (-want +got):\n%s", tt.path, diff)
			}
		})
	}
}

func TestVault_Writes(t *testing.T) {
	app, dir := openCopy(t)
	f, err := app.Vault.Create("notes/New.md", "[[Alpha]]", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := paths(app.Backlinks(app.Vault.GetFileByPath("projects/Alpha.md"))); len(got) != 4 {
		t.Errorf("Backlinks after Create = %v, want 4 notes", got)
	}
	if _, err := app.Vault.Create("notes/New.md", "", nil); !errors.Is(err, fs.ErrExist) {
		t.Errorf("Create on an existing file = %v, want %v", err, fs.ErrExist)
	}
	if err := app.Vault.Modify(f, "one", nil); err != nil {
		t.Fatal(err)
	}
	got, err := app.Vault.Process(f, func(s string) string { return s + " two" }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk := snapshot(t, dir)["notes/New.md"]; got != "one two" || onDisk != got {
		t.Errorf("Process = %q, on disk %q, want %q", got, onDisk, "one two")
	}
}

func FuzzOpen(f *testing.F) {
	for _, s := range []string{"---\na: '[[b]]'\n---\n[[c]]", "[a](b) `[[c]]`", "---\n? [x]\n: 1\n---\n", "![[a|b]](c)"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		app, dir := openFiles(t, map[string]string{"A.md": "", "n.md": s})
		if err := app.FileManager.RenameFile(app.Vault.GetFileByPath("A.md"), "B.md"); err != nil {
			return
		}
		if len(app.Broken()) == 0 {
			return
		}
		for _, l := range app.Broken() {
			if l.Link == "A" || l.Link == "A.md" {
				t.Errorf("link to A survived the rename in %q", snapshot(t, dir)["n.md"])
			}
		}
	})
}
