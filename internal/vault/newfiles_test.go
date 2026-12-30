package vault_test

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
	"github.com/O-Marsters-1997/obx/internal/vault"
)

func openSettings(t *testing.T, settings string, paths ...string) (*vault.App, string) {
	t.Helper()
	files := map[string]string{appJSON: settings}
	for _, p := range paths {
		files[p] = "x"
	}
	return openFiles(t, files)
}

func TestFileManager_GetNewFileParent(t *testing.T) {
	t.Parallel()
	const inFolder = `{"newFileLocation": "folder", "newFileFolderPath": "Inbox/New"}`
	tests := []struct {
		name, settings, source, want string
	}{
		{"default is the root", `{}`, "a/One.md", "/"},
		{"current", `{"newFileLocation": "current"}`, "a/One.md", "a"},
		{"current with no active file", `{"newFileLocation": "current"}`, "", "/"},
		{"named folder that does not exist yet", inFolder, "a/One.md", "Inbox/New"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app, _ := openSettings(t, tt.settings, "a/One.md")
			got := app.FileManager.GetNewFileParent(tt.source, nil)
			if got.Path != tt.want {
				t.Errorf("GetNewFileParent(%q) = %q, want %q", tt.source, got.Path, tt.want)
			}
		})
	}
}

func TestFileManager_CreateNewNote(t *testing.T) {
	t.Parallel()
	ptr := func(s string) *string { return &s }
	const current = `{"newFileLocation": "current"}`
	tests := []struct {
		name, settings string
		options        *obsidian.NewNoteOptions
		want           string
	}{
		{"defaults", `{}`, nil, "Untitled.md"},
		{
			"named folder is made", `{"newFileLocation": "folder", "newFileFolderPath": "/Inbox/"}`,
			nil, "Inbox/Untitled.md",
		},
		{"beside the source", current, &obsidian.NewNoteOptions{SourcePath: ptr("a/One.md")}, "a/Untitled.md"},
		{"taken name", `{}`, &obsidian.NewNoteOptions{Name: ptr("Taken")}, "Taken 1.md"},
		{"dot in a note name", `{}`, &obsidian.NewNoteOptions{Name: ptr("Release 1.2")}, "Release 1.2.md"},
		{"another extension", `{}`, &obsidian.NewNoteOptions{Name: ptr("Board.canvas")}, "Board.canvas"},
		{"path as the name", `{}`, &obsidian.NewNoteOptions{Name: ptr("b/c/Deep")}, "b/c/Deep.md"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app, dir := openSettings(t, tt.settings, "a/One.md", "Taken.md")
			got, err := app.FileManager.CreateNewNote(tt.options)
			if err != nil {
				t.Fatalf("CreateNewNote: %v", err)
			}
			if got.Path != tt.want {
				t.Errorf("CreateNewNote() = %q, want %q", got.Path, tt.want)
			}
			if content, ok := snapshot(t, dir)[tt.want]; !ok || content != "" {
				t.Errorf("%s = %q, exists %v, want an empty file", tt.want, content, ok)
			}
		})
	}

	t.Run("parent replaces the setting", func(t *testing.T) {
		t.Parallel()
		app, _ := openSettings(t, `{}`, "a/One.md")
		got, err := app.FileManager.CreateNewNote(&obsidian.NewNoteOptions{Parent: app.Vault.GetFolderByPath("a")})
		if err != nil {
			t.Fatalf("CreateNewNote: %v", err)
		}
		if got.Path != "a/Untitled.md" {
			t.Errorf("CreateNewNote() = %q, want a/Untitled.md", got.Path)
		}
	})

	t.Run("outside the vault", func(t *testing.T) {
		t.Parallel()
		app, _ := openSettings(t, `{}`)
		_, err := app.FileManager.CreateNewNote(&obsidian.NewNoteOptions{Name: ptr("../Out")})
		if !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("CreateNewNote() error = %v, want fs.ErrInvalid", err)
		}
	})
}

func TestFileManager_GetAvailablePathForAttachment(t *testing.T) {
	t.Parallel()
	source := "a/One.md"
	tests := []struct {
		name, settings, filename, want, folder string
	}{
		{"default is the root", `{}`, "new.png", "new.png", "/"},
		{"named folder", `{"attachmentFolderPath": "assets/img"}`, "new.png", "assets/img/new.png", "assets/img"},
		{"beside the note", `{"attachmentFolderPath": "./"}`, "new.png", "a/new.png", "a"},
		{"below the note", `{"attachmentFolderPath": "./files"}`, "new.png", "a/files/new.png", "a/files"},
		{"taken name", `{}`, "pic.png", "pic 2.png", "/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app, _ := openSettings(t, tt.settings, source, "pic.png", "pic 1.png")
			got, err := app.FileManager.GetAvailablePathForAttachment(tt.filename, &source)
			if err != nil {
				t.Fatalf("GetAvailablePathForAttachment(%q): %v", tt.filename, err)
			}
			if got != tt.want {
				t.Errorf("GetAvailablePathForAttachment(%q) = %q, want %q", tt.filename, got, tt.want)
			}
			if app.Vault.GetFolderByPath(tt.folder) == nil {
				t.Errorf("folder %q is not in the vault", tt.folder)
			}
			if app.Vault.GetFileByPath(got) != nil {
				t.Errorf("%q is already a file", got)
			}
		})
	}

	t.Run("not a file name", func(t *testing.T) {
		t.Parallel()
		app, _ := openSettings(t, `{"attachmentFolderPath": "assets/img"}`)
		for _, name := range []string{"../x.png", "a/x.png", "..", ".", "", "/"} {
			_, err := app.FileManager.GetAvailablePathForAttachment(name, nil)
			if !errors.Is(err, fs.ErrInvalid) {
				t.Errorf("GetAvailablePathForAttachment(%q) error = %v, want fs.ErrInvalid", name, err)
			}
		}
	})
}

func TestFileManager_GenerateMarkdownLink(t *testing.T) {
	t.Parallel()
	const (
		target = "projects/My Note.md"
		source = "people/Zoe.md"
	)
	tests := []struct {
		name, settings, subpath, alias, want string
	}{
		{"shortest", `{}`, "", "", "[[My Note]]"},
		{"subpath and alias", `{}`, "#A heading", "shown", "[[My Note#A heading|shown]]"},
		{"relative", `{"newLinkFormat": "relative"}`, "", "", "[[../projects/My Note]]"},
		{"absolute", `{"newLinkFormat": "absolute"}`, "#^id", "", "[[projects/My Note#^id]]"},
		{"markdown", `{"useMarkdownLinks": true}`, "", "", "[My Note](My%20Note.md)"},
		{
			"markdown relative", `{"useMarkdownLinks": true, "newLinkFormat": "relative"}`,
			"#A heading", "shown", "[shown](../projects/My%20Note.md#A%20heading)",
		},
		{
			"markdown absolute", `{"useMarkdownLinks": true, "newLinkFormat": "absolute"}`,
			"#One#Two", "", "[My Note](projects/My%20Note.md#One#Two)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app, _ := openSettings(t, tt.settings, target, source)
			file := app.Vault.GetFileByPath(target)
			got := app.FileManager.GenerateMarkdownLink(file, source, &tt.subpath, &tt.alias)
			if got != tt.want {
				t.Errorf("GenerateMarkdownLink() = %q, want %q", got, tt.want)
			}
			if err := app.Vault.Modify(app.Vault.GetFileByPath(source), got, nil); err != nil {
				t.Fatal(err)
			}
			want := map[string]int{target: 1}
			if diff := cmp.Diff(want, app.MetadataCache.ResolvedLinks()[source]); diff != "" {
				t.Errorf("%s does not lead to the file (-want +got):\n%s", got, diff)
			}
		})
	}
}
