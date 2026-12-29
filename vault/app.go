// Package vault implements the api interfaces on a plain folder of notes.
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

	"github.com/O-Marsters-1997/obx/api"
)

// App is an open vault, scanned into memory once and again after each write.
type App struct {
	Vault         *Vault
	MetadataCache *MetadataCache
	FileManager   *FileManager

	index *index
}

var _ api.Knowledge = (*App)(nil)

// Open scans the vault at dir. Hidden files, hidden folders and symlinks are ignored.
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

// Close releases the vault folder.
func (a *App) Close() error {
	return a.index.root.Close()
}

type index struct {
	root    *os.Root
	name    string
	files   map[string]*api.TFile
	folders map[string]*api.TFolder
	notes   map[string]*note
	links   resolver
}

func (x *index) scan() error {
	files := map[string]*api.TFile{}
	folders := map[string]*api.TFolder{"/": {Path: "/"}}
	notes := map[string]*note{}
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
			folders[p] = &api.TFolder{Path: p, Name: d.Name()}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files[p] = newFile(p)
		if !isMarkdown(p) {
			return nil
		}
		data, err := x.root.ReadFile(p)
		if err != nil {
			return err
		}
		notes[p] = parseNote(string(data))
		return nil
	})
	if err != nil {
		return fmt.Errorf("scan vault: %w", err)
	}
	x.files, x.folders, x.notes = files, folders, notes
	x.links = newResolver(maps.Keys(files))
	return nil
}

func (x *index) notePaths() []string {
	return slices.Sorted(maps.Keys(x.notes))
}

func (x *index) filesAt(paths []string) []*api.TFile {
	out := make([]*api.TFile, 0, len(paths))
	for _, p := range paths {
		out = append(out, x.files[p])
	}
	return out
}

func newFile(p string) *api.TFile {
	name := path.Base(p)
	ext := path.Ext(name)
	return &api.TFile{
		Path:      p,
		Name:      name,
		Basename:  strings.TrimSuffix(name, ext),
		Extension: strings.TrimPrefix(ext, "."),
	}
}

func isMarkdown(p string) bool {
	return strings.EqualFold(path.Ext(p), ".md")
}
