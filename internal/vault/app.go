package vault

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/O-Marsters-1997/obx/internal/links"
	"github.com/O-Marsters-1997/obx/internal/note"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type App struct {
	Vault         *Vault
	MetadataCache *MetadataCache
	FileManager   *FileManager

	index *index
}

func Open(dir string) (*App, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve vault path: %w", err)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("open vault: %w", err)
	}
	x := &index{root: root, name: filepath.Base(abs)}
	if err := x.scan(); err != nil {
		return nil, closeAfter(root, err)
	}
	return &App{
		Vault:         &Vault{x},
		MetadataCache: &MetadataCache{x},
		FileManager:   &FileManager{x},
		index:         x,
	}, nil
}

func (a *App) Close() error {
	return a.index.root.Close()
}

type index struct {
	root    *os.Root
	name    string
	files   map[string]*obsidian.TFile
	folders map[string]*obsidian.TFolder
	notes   map[string]*note.Note
	links   links.Resolver
}

func (x *index) scan() error {
	files := map[string]*obsidian.TFile{}
	folders := map[string]*obsidian.TFolder{"/": {Path: "/"}}
	notes := map[string]*note.Note{}
	err := fs.WalkDir(x.root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			folders[p] = &obsidian.TFolder{Path: p, Name: d.Name()}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files[p] = newFile(p)
		if !links.IsMarkdown(p) {
			return nil
		}
		data, err := x.root.ReadFile(p)
		if err != nil {
			return err
		}
		notes[p] = note.Parse(string(data))
		return nil
	})
	if err != nil {
		return fmt.Errorf("scan vault: %w", err)
	}
	x.files, x.folders, x.notes = files, folders, notes
	x.links = links.NewResolver(maps.Keys(files))
	return nil
}

func (x *index) notePaths() []string {
	return slices.Sorted(maps.Keys(x.notes))
}

func (x *index) filesAt(paths []string) []*obsidian.TFile {
	out := make([]*obsidian.TFile, 0, len(paths))
	for _, p := range paths {
		out = append(out, x.files[p])
	}
	return out
}

func newFile(p string) *obsidian.TFile {
	name := path.Base(p)
	ext := path.Ext(name)
	return &obsidian.TFile{
		Path:      p,
		Name:      name,
		Basename:  strings.TrimSuffix(name, ext),
		Extension: strings.TrimPrefix(ext, "."),
	}
}
