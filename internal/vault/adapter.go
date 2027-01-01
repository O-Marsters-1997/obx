package vault

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type Adapter struct{ index *index }

func (a *Adapter) GetName() string { return a.index.name }

func (a *Adapter) GetBasePath() string { return a.index.root.Name() }

func (a *Adapter) GetFullPath(normalizedPath string) string {
	p, err := adapterPath(normalizedPath)
	if err != nil {
		return ""
	}
	return filepath.Join(a.GetBasePath(), p)
}

func (a *Adapter) GetFilePath(normalizedPath string) string {
	full := a.GetFullPath(normalizedPath)
	if full == "" {
		return ""
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(full)}).String()
}

func (a *Adapter) Exists(normalizedPath string, sensitive *bool) (bool, error) {
	stat, err := a.Stat(normalizedPath)
	if err != nil || stat == nil || sensitive == nil || !*sensitive {
		return stat != nil, err
	}
	p, err := adapterPath(normalizedPath)
	if err != nil || p == "." {
		return err == nil, err
	}
	dir := "."
	for part := range strings.SplitSeq(p, "/") {
		entries, err := fs.ReadDir(a.index.root.FS(), dir)
		if err != nil {
			return false, fmt.Errorf("exists %s: %w", p, err)
		}
		if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == part }) {
			return false, nil
		}
		dir = path.Join(dir, part)
	}
	return true, nil
}

func (a *Adapter) Stat(normalizedPath string) (*obsidian.Stat, error) {
	p, err := adapterPath(normalizedPath)
	if err != nil {
		return nil, fmt.Errorf("stat: %w", err)
	}
	info, err := a.index.root.Stat(p)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", p, err)
	}
	kind := "file"
	if info.IsDir() {
		kind = "folder"
	}
	return &obsidian.Stat{
		Type:  kind,
		Ctime: birthTime(filepath.Join(a.GetBasePath(), p), info).UnixMilli(),
		Mtime: info.ModTime().UnixMilli(),
		Size:  info.Size(),
	}, nil
}

func (a *Adapter) List(normalizedPath string) (obsidian.ListedFiles, error) {
	var out obsidian.ListedFiles
	p, err := adapterPath(normalizedPath)
	if err != nil {
		return out, fmt.Errorf("list: %w", err)
	}
	entries, err := fs.ReadDir(a.index.root.FS(), p)
	if err != nil {
		return out, fmt.Errorf("list %s: %w", p, err)
	}
	for _, e := range entries {
		name, isDir := path.Join(p, e.Name()), e.IsDir()
		if e.Type()&fs.ModeSymlink != 0 {
			info, err := a.index.root.Stat(name)
			if err != nil {
				continue
			}
			isDir = info.IsDir()
		}
		if isDir {
			out.Folders = append(out.Folders, name)
		} else {
			out.Files = append(out.Files, name)
		}
	}
	return out, nil
}

func (a *Adapter) Read(normalizedPath string) (string, error) {
	data, err := a.ReadBinary(normalizedPath)
	return string(data), err
}

func (a *Adapter) ReadBinary(normalizedPath string) ([]byte, error) {
	p, err := adapterPath(normalizedPath)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	data, err := a.index.root.ReadFile(p)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	return data, nil
}

func (a *Adapter) Write(normalizedPath string, data string, options *obsidian.DataWriteOptions) error {
	p, err := a.writable(normalizedPath)
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return a.index.change(func(c *change) error { return c.write(p, data, options) })
}

func (a *Adapter) WriteBinary(normalizedPath string, data []byte, options *obsidian.DataWriteOptions) error {
	return a.Write(normalizedPath, string(data), options)
}

func (a *Adapter) Append(normalizedPath string, data string, options *obsidian.DataWriteOptions) error {
	p, err := a.writable(normalizedPath)
	if err != nil {
		return fmt.Errorf("append: %w", err)
	}
	if _, err := a.index.root.Lstat(p); errors.Is(err, fs.ErrNotExist) {
		return a.Write(p, data, options)
	}
	_, err = a.Process(p, func(old string) string { return old + data }, options)
	return err
}

func (a *Adapter) AppendBinary(normalizedPath string, data []byte, options *obsidian.DataWriteOptions) error {
	return a.Append(normalizedPath, string(data), options)
}

func (a *Adapter) Process(
	normalizedPath string, fn func(string) string, options *obsidian.DataWriteOptions,
) (string, error) {
	p, err := a.writable(normalizedPath)
	if err != nil {
		return "", fmt.Errorf("process: %w", err)
	}
	return a.index.edit(p, func(raw string) (string, error) { return fn(raw), nil }, options)
}

func (a *Adapter) Mkdir(normalizedPath string) error {
	p, err := childPath(normalizedPath)
	if err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	if err := a.index.change(func(c *change) error { return c.makeFolder(p) }); err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	return nil
}

func (a *Adapter) TrashSystem(normalizedPath string) (bool, error) {
	p, _, err := a.lstat(normalizedPath)
	if err != nil {
		return false, fmt.Errorf("trash: %w", err)
	}
	return a.index.systemTrash(p)
}

func (a *Adapter) TrashLocal(normalizedPath string) error {
	p, info, err := a.lstat(normalizedPath)
	if err != nil {
		return fmt.Errorf("trash: %w", err)
	}
	return a.index.moveToLocalTrash(p, info.IsDir())
}

func (a *Adapter) Rmdir(normalizedPath string, recursive bool) error {
	p, info, err := a.lstat(normalizedPath)
	if err != nil {
		return fmt.Errorf("remove folder: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("remove folder %s: not a folder: %w", p, fs.ErrInvalid)
	}
	remove := a.index.root.Remove
	if recursive {
		remove = a.index.root.RemoveAll
	}
	if err := a.index.change(func(*change) error { return remove(p) }); err != nil {
		return fmt.Errorf("remove folder %s: %w", p, err)
	}
	return nil
}

func (a *Adapter) Remove(normalizedPath string) error {
	p, info, err := a.lstat(normalizedPath)
	if err != nil {
		return fmt.Errorf("remove file: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("remove file %s: is a folder: %w", p, fs.ErrInvalid)
	}
	if err := a.index.change(func(*change) error { return a.index.root.Remove(p) }); err != nil {
		return fmt.Errorf("remove file %s: %w", p, err)
	}
	return nil
}

func (a *Adapter) Rename(normalizedPath string, normalizedNewPath string) error {
	from, source, err := a.lstat(normalizedPath)
	if err != nil {
		return fmt.Errorf("rename: %w", err)
	}
	to, err := childPath(normalizedNewPath)
	if err != nil {
		return fmt.Errorf("rename %s: %w", from, err)
	}
	from = a.index.entrySpelledOnDisk(from, source)
	to = path.Join(a.index.spelledOnDisk(path.Dir(to)), path.Base(to))
	if dest, err := a.index.root.Lstat(to); err == nil && (from == to || !os.SameFile(source, dest)) {
		return fmt.Errorf("rename %s to %s: %w", from, to, fs.ErrExist)
	}
	err = a.index.change(func(c *change) error {
		if err := a.index.root.Rename(from, to); err != nil {
			return err
		}
		if checkPath(to) == nil {
			c.renamed = &renamePlan{from: from, to: to}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("rename %s to %s: %w", from, to, err)
	}
	return nil
}

func (a *Adapter) Copy(normalizedPath string, normalizedNewPath string) error {
	from, err := childPath(normalizedPath)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	source, err := a.index.root.Stat(from)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	to, err := childPath(normalizedNewPath)
	if err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	if err := a.index.checkNoLinkAbove(to); err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	if _, err := a.index.root.Lstat(to); err == nil {
		return fmt.Errorf("copy %s to %s: %w", from, to, fs.ErrExist)
	}
	return a.index.copy(from, to, source)
}

func (a *Adapter) lstat(normalizedPath string) (string, fs.FileInfo, error) {
	p, err := childPath(normalizedPath)
	if err != nil {
		return "", nil, err
	}
	info, err := a.index.root.Lstat(p)
	return p, info, err
}

func (a *Adapter) writable(normalizedPath string) (string, error) {
	p, err := childPath(normalizedPath)
	if err != nil {
		return "", err
	}
	if info, err := a.index.root.Lstat(p); err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return "", fmt.Errorf("atomic write would replace the symlink %s: %w", p, fs.ErrInvalid)
	}
	return p, nil
}

func (x *index) entrySpelledOnDisk(p string, info fs.FileInfo) string {
	dir, name := x.spelledOnDisk(path.Dir(p)), path.Base(p)
	entries, err := fs.ReadDir(x.root.FS(), dir)
	if err != nil || slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name }) {
		return path.Join(dir, name)
	}
	for _, e := range entries {
		other, err := e.Info()
		if err == nil && strings.EqualFold(e.Name(), name) && os.SameFile(info, other) {
			return path.Join(dir, e.Name())
		}
	}
	return path.Join(dir, name)
}

func adapterPath(p string) (string, error) {
	if p == "" || p == "/" {
		return ".", nil
	}
	if !fs.ValidPath(p) {
		return "", fmt.Errorf("path %q must be relative to the vault root: %w", p, fs.ErrInvalid)
	}
	return p, nil
}

func childPath(p string) (string, error) {
	p, err := adapterPath(p)
	if err == nil && p == "." {
		err = fmt.Errorf("the vault root: %w", fs.ErrInvalid)
	}
	return p, err
}
