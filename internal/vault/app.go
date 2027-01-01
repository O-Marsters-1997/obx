package vault

import (
	"cmp"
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

	index       *index
	settingsErr error
}

type Options struct {
	SystemTrash SystemTrash // nil uses the operating system's
}

func Open(dir string, options *Options) (*App, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve vault path: %w", err)
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("open vault: %w", err)
	}
	x := &index{root: root, name: filepath.Base(abs), system: osTrash{}, written: map[string]bool{}}
	if options != nil && options.SystemTrash != nil {
		x.system = options.SystemTrash
	}
	x.vault = &Vault{index: x}
	x.cache = &MetadataCache{index: x}
	if err := x.scan(); err != nil {
		return nil, closeAfter(root, err)
	}
	return &App{
		Vault:         x.vault,
		MetadataCache: x.cache,
		FileManager:   &FileManager{x},
		index:         x,
		settingsErr:   x.readSettings(),
	}, nil
}

func (a *App) SettingsError() error { return a.settingsErr }

func (a *App) Close() error {
	return a.index.root.Close()
}

type index struct {
	root     *os.Root
	name     string
	vault    *Vault
	files    map[string]*obsidian.TFile
	folders  map[string]*obsidian.TFolder
	notes    map[string]*note.Note
	readFrom map[*note.Note]fs.FileInfo
	links    links.Resolver
	system   SystemTrash
	settings Settings

	cache     *MetadataCache
	announced map[obsidian.TAbstractFile]state
	written   map[string]bool

	queue      []func()
	delivering bool
}

type entry struct {
	path string
	info fs.FileInfo
}

func (x *index) scan() error {
	var entries []entry
	notes := map[string]*note.Note{}
	readFrom := map[*note.Note]fs.FileInfo{}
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
		if !d.IsDir() && !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entries = append(entries, entry{p, info})
		if d.IsDir() || !links.IsMarkdown(p) {
			return nil
		}
		n := x.notes[p]
		if !sameContent(x.readFrom[n], info) {
			data, err := x.root.ReadFile(p)
			if err != nil {
				return err
			}
			n = note.Parse(string(data))
		}
		notes[p], readFrom[n] = n, info
		return nil
	})
	if err != nil {
		return fmt.Errorf("scan vault: %w", err)
	}
	x.load(entries)
	x.notes, x.readFrom = notes, readFrom
	x.links = links.NewResolver(maps.Keys(x.files))
	x.announce()
	return nil
}

func sameContent(before, now fs.FileInfo) bool {
	return before != nil && os.SameFile(before, now) &&
		before.Size() == now.Size() && before.ModTime().Equal(now.ModTime())
}

func (x *index) load(entries []entry) {
	root := cmp.Or(x.folders["/"], &obsidian.TFolder{})
	root.AbstractFile, root.Children = obsidian.AbstractFile{Vault: x.vault, Path: "/"}, nil
	files := map[string]*obsidian.TFile{}
	folders := map[string]*obsidian.TFolder{"/": root}
	for _, e := range entries {
		parent := root
		if dir := path.Dir(e.path); dir != "." {
			parent = folders[dir]
		}
		base := obsidian.AbstractFile{Vault: x.vault, Path: e.path, Name: e.info.Name(), Parent: parent}
		if e.info.IsDir() {
			f := cmp.Or(x.folders[e.path], &obsidian.TFolder{})
			f.AbstractFile, f.Children = base, nil
			folders[e.path] = f
			parent.Children = append(parent.Children, f)
			continue
		}
		f := cmp.Or(x.files[e.path], &obsidian.TFile{})
		f.AbstractFile = base
		setNameParts(f)
		f.Stat = obsidian.FileStats{
			Ctime: birthTime(filepath.Join(x.root.Name(), e.path), e.info).UnixMilli(),
			Mtime: e.info.ModTime().UnixMilli(),
			Size:  e.info.Size(),
		}
		files[e.path] = f
		parent.Children = append(parent.Children, f)
	}
	x.files, x.folders = files, folders
}

func setNameParts(f *obsidian.TFile) {
	f.Name = path.Base(f.Path)
	ext := path.Ext(f.Name)
	f.Basename, f.Extension = strings.TrimSuffix(f.Name, ext), strings.TrimPrefix(ext, ".")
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
