package vault

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/O-Marsters-1997/obx/internal/events"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type Vault struct {
	events.Emitter
	index *index
}

func (v *Vault) OnCreate(cb func(obsidian.TAbstractFile)) obsidian.EventRef {
	return v.onFile("create", cb)
}

func (v *Vault) OnModify(cb func(obsidian.TAbstractFile)) obsidian.EventRef {
	return v.onFile("modify", cb)
}

func (v *Vault) OnDelete(cb func(obsidian.TAbstractFile)) obsidian.EventRef {
	return v.onFile("delete", cb)
}

func (v *Vault) OnRename(cb func(file obsidian.TAbstractFile, oldPath string)) obsidian.EventRef {
	return v.On("rename", func(data ...any) { cb(data[0].(obsidian.TAbstractFile), data[1].(string)) })
}

func (v *Vault) onFile(name string, cb func(obsidian.TAbstractFile)) obsidian.EventRef {
	return v.On(name, func(data ...any) { cb(data[0].(obsidian.TAbstractFile)) })
}

func (v *Vault) GetName() string { return v.index.name }

func (v *Vault) Adapter() obsidian.DataAdapter { return &Adapter{v.index} }

func ReadLocalFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read local file: %w", err)
	}
	return data, nil
}

func Mkdir(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	return nil
}

func (v *Vault) GetFileByPath(path string) *obsidian.TFile { return v.index.files[path] }

func (v *Vault) GetAbstractFileByPath(path string) obsidian.TAbstractFile {
	if f, ok := v.index.files[path]; ok {
		return f
	}
	if f, ok := v.index.folders[path]; ok {
		return f
	}
	return nil
}

func (v *Vault) GetMarkdownFiles() []*obsidian.TFile {
	return v.index.filesAt(v.index.notePaths())
}

func (v *Vault) GetFiles() []*obsidian.TFile {
	return v.index.filesAt(slices.Sorted(maps.Keys(v.index.files)))
}

func (v *Vault) Read(file *obsidian.TFile) (string, error) {
	data, err := v.ReadBinary(file)
	return string(data), err
}

func (v *Vault) ReadBinary(file *obsidian.TFile) ([]byte, error) {
	data, err := v.index.root.ReadFile(file.Path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}
	return data, nil
}

func (v *Vault) CachedRead(file *obsidian.TFile) (string, error) { return v.Read(file) }

func (v *Vault) Create(path string, data string, options *obsidian.DataWriteOptions) (*obsidian.TFile, error) {
	path, err := v.index.checkNew(path)
	if err != nil {
		return nil, err
	}
	if err := v.index.write(path, data, options); err != nil {
		return nil, err
	}
	if err := v.index.scan(); err != nil {
		return nil, err
	}
	return v.index.files[path], nil
}

func (v *Vault) CreateBinary(path string, data []byte, options *obsidian.DataWriteOptions) (*obsidian.TFile, error) {
	return v.Create(path, string(data), options)
}

func (v *Vault) CreateFolder(path string) (*obsidian.TFolder, error) {
	path, err := v.index.checkNew(path)
	if err != nil {
		return nil, err
	}
	if err := v.index.root.MkdirAll(path, 0o755); err != nil {
		return nil, fmt.Errorf("create folder: %w", err)
	}
	if err := v.index.scan(); err != nil {
		return nil, err
	}
	return v.index.folders[path], nil
}

func (v *Vault) Copy(file obsidian.TAbstractFile, newPath string) (obsidian.TAbstractFile, error) {
	from, source, err := v.index.existing(file)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}
	to, err := v.index.checkNew(newPath)
	if err != nil {
		return nil, fmt.Errorf("copy %s: %w", from, err)
	}
	if err := v.index.copy(from, to, source); err != nil {
		return nil, err
	}
	return v.GetAbstractFileByPath(to), nil
}

func (x *index) copy(from, to string, source fs.FileInfo) error {
	for dir := path.Dir(to); ; dir = path.Dir(dir) {
		if info, err := x.root.Lstat(dir); err == nil && os.SameFile(source, info) {
			return fmt.Errorf("copy %s to %s: a folder cannot be copied inside itself: %w", from, to, fs.ErrInvalid)
		}
		if dir == "." {
			break
		}
	}
	if err := x.root.MkdirAll(path.Dir(to), 0o755); err != nil {
		return fmt.Errorf("copy %s: %w", from, err)
	}
	if err := x.copyTree(from, to); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			err = errors.Join(err, x.root.RemoveAll(to))
		}
		return errors.Join(fmt.Errorf("copy %s to %s: %w", from, to, err), x.scan())
	}
	return x.scan()
}

func (x *index) copyTree(from, to string) error {
	return fs.WalkDir(x.root.FS(), from, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() && !d.Type().IsRegular() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		target := to + strings.TrimPrefix(p, from)
		if d.IsDir() {
			return x.root.Mkdir(target, info.Mode().Perm()|0o700)
		}
		return x.copyFile(p, target, info.Mode().Perm())
	})
}

func (x *index) copyFile(from, to string, mode fs.FileMode) (err error) {
	src, err := x.root.Open(from)
	if err != nil {
		return err
	}
	defer func() { err = closeAfter(src, err) }()
	dst, err := x.root.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() { err = closeAfter(dst, err) }()
	_, err = io.Copy(dst, src)
	return err
}

func (x *index) existing(file obsidian.TAbstractFile) (string, fs.FileInfo, error) {
	p := file.Abstract().Path
	if p == "/" {
		return "", nil, fmt.Errorf("the vault root: %w", fs.ErrInvalid)
	}
	if x.files[p] == nil && x.folders[p] == nil {
		return "", nil, fmt.Errorf("%s is not in the vault: %w", p, fs.ErrNotExist)
	}
	info, err := x.root.Lstat(p)
	return p, info, err
}

func (x *index) checkNew(p string) (string, error) {
	if err := checkPath(p); err != nil {
		return "", err
	}
	if err := x.checkNoLinkAbove(p); err != nil {
		return "", err
	}
	p = path.Join(x.spelledOnDisk(path.Dir(p)), path.Base(p))
	if _, err := x.root.Lstat(p); err == nil {
		return "", fmt.Errorf("create %s: %w", p, fs.ErrExist)
	}
	return p, nil
}

func (x *index) checkNoLinkAbove(p string) error {
	for dir := path.Dir(p); dir != "."; dir = path.Dir(dir) {
		if info, err := x.root.Lstat(dir); err == nil && info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("create %s: %s is a symlink: %w", p, dir, fs.ErrInvalid)
		}
	}
	return nil
}

func (v *Vault) Append(file *obsidian.TFile, data string, options *obsidian.DataWriteOptions) error {
	_, err := v.Process(file, func(old string) string { return old + data }, options)
	return err
}

func (v *Vault) AppendBinary(file *obsidian.TFile, data []byte, options *obsidian.DataWriteOptions) error {
	return v.Append(file, string(data), options)
}

func (v *Vault) ModifyBinary(file *obsidian.TFile, data []byte, options *obsidian.DataWriteOptions) error {
	return v.Modify(file, string(data), options)
}

func (v *Vault) Modify(file *obsidian.TFile, data string, options *obsidian.DataWriteOptions) error {
	_, err := v.Process(file, func(string) string { return data }, options)
	return err
}

func (v *Vault) Process(file *obsidian.TFile, fn func(string) string, options *obsidian.DataWriteOptions) (string, error) {
	return v.index.edit(file.Path, func(raw string) (string, error) { return fn(raw), nil }, options)
}

func (x *index) edit(p string, fn func(string) (string, error), options *obsidian.DataWriteOptions) (string, error) {
	data, err := x.root.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}
	next, err := fn(string(data))
	if err != nil {
		return "", fmt.Errorf("edit %s: %w", p, err)
	}
	if next == string(data) && options == nil {
		return next, nil
	}
	if err := x.write(p, next, options); err != nil {
		return "", err
	}
	return next, x.scan()
}

func (x *index) write(p, data string, options *obsidian.DataWriteOptions) (err error) {
	mode := fs.FileMode(0o644)
	var created time.Time
	if info, err := x.root.Stat(p); err == nil {
		mode = info.Mode().Perm()
		created = birthTime(filepath.Join(x.root.Name(), p), info)
	}
	tmp := path.Join(path.Dir(p), fmt.Sprintf(".obx-%d-%s", os.Getpid(), path.Base(p)))
	f, err := x.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("write %s: %w", p, err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(fmt.Errorf("write %s: %w", p, err), x.root.Remove(tmp))
		}
	}()
	if _, err := f.WriteString(data); err != nil {
		return closeAfter(f, err)
	}
	if err := f.Chmod(mode); err != nil {
		return closeAfter(f, err)
	}
	if err := f.Sync(); err != nil {
		return closeAfter(f, err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	mtime := time.Now()
	if options != nil && options.Mtime != nil {
		mtime = time.UnixMilli(*options.Mtime)
	}
	if !created.IsZero() {
		if err := x.root.Chtimes(tmp, created, created); err != nil {
			return err
		}
	}
	if err := x.root.Chtimes(tmp, mtime, mtime); err != nil {
		return err
	}
	if err := x.root.Rename(tmp, p); err != nil {
		return err
	}
	x.written[p] = true
	return nil
}

func closeAfter(c interface{ Close() error }, err error) error {
	return errors.Join(err, c.Close())
}

func checkPath(p string) error {
	if !fs.ValidPath(p) || p == "." {
		return fmt.Errorf("path %q must be relative to the vault root: %w", p, fs.ErrInvalid)
	}
	for part := range strings.SplitSeq(p, "/") {
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("path %q is hidden from the vault: %w", p, fs.ErrInvalid)
		}
	}
	return nil
}
